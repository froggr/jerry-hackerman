package main

import (
	"context"
	"encoding/json"
	"fmt"
	"regexp"
	"strings"
	"sync"

	"github.com/charmbracelet/bubbles/textarea"
	"github.com/charmbracelet/bubbles/viewport"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/glamour"
	"github.com/charmbracelet/lipgloss"
)

// App represents the main application
type App struct {
	// UI components
	viewport viewport.Model
	input    textarea.Model
	renderer *glamour.TermRenderer
	ready    bool

	// State
	messages       []Message        // UI display messages
	conversation   []OpenAIMessage  // Clean LLM conversation history
	currentInput   string
	streaming      bool
	currentMode    JerryMode
	safetyMode     SafetyMode

	// Tool call accumulation
	pendingToolCalls map[string]*OpenAIToolCall // map[id]*toolcall to accumulate streaming data
	
	// Conversation protection
	conversationMutex sync.Mutex
	
	// UI message protection
	messagesMutex sync.Mutex
	
	// Chunk ordering
	chunkBuffer    map[int]string // Buffer chunks by sequence number
	nextSequence   int            // Next expected sequence number

	// LLM client
	llmClient *StreamingLLMClient

	// Configuration
	config Config

	// UI dimensions
	width  int
	height int

	// Context for canceling operations
	ctx    context.Context
	cancel context.CancelFunc
}

// Message represents a chat message
type Message struct {
	Role    string // "user" or "assistant" 
	Content string
	Streaming bool // true if this message is still being streamed
	UIOnly  bool   // true if this message is for UI display only (not sent to LLM)
}

// newApp creates a new Jerry application
func newApp(config Config) *App {
	ctx, cancel := context.WithCancel(context.Background())

	// Setup textarea input
	ta := textarea.New()
	ta.Placeholder = "Type your message... (Enter to send, Ctrl+Enter for new line)"
	ta.Focus()
	ta.CharLimit = 2000
	ta.SetWidth(50)
	ta.SetHeight(3)
	ta.ShowLineNumbers = false
	
	// Configure key bindings - remove Enter from textarea's default bindings
	ta.KeyMap.InsertNewline.SetKeys("ctrl+enter")
	// We'll handle "enter" in our Update function for sending

	// Create glamour renderer for markdown
	renderer, err := glamour.NewTermRenderer(
		glamour.WithAutoStyle(),
		glamour.WithWordWrap(80),
	)
	if err != nil {
		// Fallback if glamour fails
		renderer = nil
	}

	// Create LLM client
	llmClient := NewStreamingLLMClient(config.Provider, config.Model, config.BaseURL, config.APIKey)

	app := &App{
		input:            ta,
		renderer:         renderer,
		messages:         []Message{},
		conversation:     []OpenAIMessage{},
		currentMode:      ModeConvo,
		safetyMode:       SafetyNormal,
		llmClient:        llmClient,
		config:           config,
		ctx:              ctx,
		cancel:           cancel,
		pendingToolCalls: make(map[string]*OpenAIToolCall),
		chunkBuffer:      make(map[int]string),
		nextSequence:     0,
	}

	// Add welcome message
	app.addWelcomeMessage()

	return app
}

// Init initializes the application
func (a *App) Init() tea.Cmd {
	return tea.Batch(
		textarea.Blink,
		a.listenForToolCalls(),
		a.listenForToolResults(),
	)
}

// Update handles messages
func (a *App) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	var cmds []tea.Cmd

	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		a.width = msg.Width
		a.height = msg.Height

		// Setup viewport with careful height calculation
		// Need space for: textarea (3 lines + 2 border) + status bar (1) = 6 lines minimum
		inputHeight := 5  // textarea height + borders
		statusHeight := 1 // status bar
		viewportHeight := a.height - inputHeight - statusHeight - 1 // -1 for spacing
		
		// Ensure minimum viable height
		if viewportHeight < 5 {
			viewportHeight = 5
		}
		
		// Ensure viewport width accounts for any padding but doesn't go negative
		viewportWidth := a.width
		if viewportWidth < 10 {
			viewportWidth = 10
		}
		
		if !a.ready {
			a.viewport = viewport.New(viewportWidth, viewportHeight)
			a.ready = true
		} else {
			a.viewport.Width = viewportWidth
			a.viewport.Height = viewportHeight
		}

		// Update textarea width
		a.input.SetWidth(a.width - 4)
		a.updateViewport()

	case tea.KeyMsg:
		switch msg.String() {
		case "ctrl+c", "esc":
			a.cancel()
			return a, tea.Quit

		case "tab":
			// Cycle modes
			switch a.currentMode {
			case ModeConvo:
				a.currentMode = ModePlan
			case ModePlan:
				a.currentMode = ModeHacker
			case ModeHacker:
				a.currentMode = ModeConvo
			}

		case "enter":
			if !a.streaming && a.input.Value() != "" {
				userMessage := strings.TrimSpace(a.input.Value())
				a.input.SetValue("")

				// Check for slash commands
				if strings.HasPrefix(userMessage, "/") {
					a.handleCommand(userMessage)
				} else {
					// Send message to LLM
					a.sendMessage(userMessage)
					// Start streaming (tool listeners are already running continuously)
					cmds = append(cmds, a.llmClient.StreamResponse(a.getSystemPrompt(), a.getConversationHistory(), a.currentMode))
					cmds = append(cmds, a.listenForStreamChunks())
				}
			}
		}

		// Update text input
		if !a.streaming {
			var cmd tea.Cmd
			a.input, cmd = a.input.Update(msg)
			if cmd != nil {
				cmds = append(cmds, cmd)
			}
		}

	case StreamChunkMsg:
		a.handleStreamChunk(msg)
		// Continue listening
		cmds = append(cmds, a.listenForStreamChunks())

	case ToolCallMsg:
		a.handleToolCall(msg)
		// Always continue listening for tool calls
		cmds = append(cmds, a.listenForToolCalls())

	case ToolResultMsg:
		a.handleToolResult(msg)
		
		// If we should continue with the LLM, add streaming commands
		shouldContinue := msg.ToolCall.Function.Name != "" && msg.ToolCall.ID != "" && 
		                  !strings.Contains(msg.Result, "Invalid JSON") && 
		                  !strings.Contains(msg.Result, "Unknown tool") && 
		                  !strings.Contains(msg.Result, "Error parsing")
		
		if shouldContinue {
			// Add thinking indicator before continuing with LLM
			a.messages = append(a.messages, Message{
				Role:      "assistant",
				Content:   "thinking...",
				Streaming: true,
			})
			a.streaming = true
			// Reset chunk ordering for new stream
			a.chunkBuffer = make(map[int]string)
			a.nextSequence = 0
			a.updateViewport()
			
			// Continue streaming with the clean conversation history
			cmds = append(cmds, a.llmClient.StreamResponse(a.getSystemPrompt(), a.getConversationHistory(), a.currentMode))
			cmds = append(cmds, a.listenForStreamChunks())
		}
		
		cmds = append(cmds, a.listenForToolResults())

	case StreamCompleteMsg:
		a.handleStreamComplete(msg)
		// Continue listening  
		cmds = append(cmds, a.listenForStreamChunks())
	}

	// Update viewport
	if a.ready {
		var cmd tea.Cmd
		a.viewport, cmd = a.viewport.Update(msg)
		if cmd != nil {
			cmds = append(cmds, cmd)
		}
	}

	return a, tea.Batch(cmds...)
}

// View renders the application
func (a *App) View() string {
	if !a.ready {
		return "Loading..."
	}

	// Chat area - no extra borders to avoid layout issues
	chatArea := a.viewport.View()

	// Input area with simple border
	inputStyle := lipgloss.NewStyle().
		Border(lipgloss.RoundedBorder()).
		BorderForeground(lipgloss.Color("#00FF41")).
		Padding(0, 1)
	
	inputArea := inputStyle.Render(a.input.View())

	// Status bar
	statusBar := a.renderStatusBar()

	// Combine all areas - simpler layout
	return lipgloss.JoinVertical(
		lipgloss.Left,
		chatArea,
		inputArea,
		statusBar,
	)
}

// addWelcomeMessage adds the welcome message with Jerry logo
func (a *App) addWelcomeMessage() {
	logo := `     ╦╔═╗╦═╗╦═╗╦ ╦
     ║║╣ ╠╦╝╠╦╝╚╦╝
    ╚╝╚═╝╩╚═╩╚═ ╩ 
    The Hackerman

Type /help for commands or just start chatting!`

	// Only add to UI, not conversation history
	a.messages = append(a.messages, Message{
		Role:    "assistant",
		Content: logo,
		UIOnly:  true,
	})
	a.updateViewport()
}

// sendMessage sends a message to the LLM
func (a *App) sendMessage(content string) {
	a.messagesMutex.Lock()
	defer a.messagesMutex.Unlock()
	
	// Add user message to UI
	a.messages = append(a.messages, Message{
		Role:    "user", 
		Content: content,
	})
	
	// Add user message to conversation history
	a.addToConversation(OpenAIMessage{
		Role:    "user",
		Content: content,
	})

	// Start assistant message with thinking indicator (UI only)
	a.messages = append(a.messages, Message{
		Role:      "assistant",
		Content:   "thinking...",
		Streaming: true,
		UIOnly:    true,
	})

	a.streaming = true
	// Reset chunk ordering for new stream
	a.chunkBuffer = make(map[int]string)
	a.nextSequence = 0
	a.updateViewport()
}

// handleStreamChunk handles incoming stream chunks with proper ordering
func (a *App) handleStreamChunk(msg StreamChunkMsg) {
	a.messagesMutex.Lock()
	defer a.messagesMutex.Unlock()
	
	// Buffer the chunk
	a.chunkBuffer[msg.Sequence] = msg.Content
	
	// Process chunks in order
	for {
		content, exists := a.chunkBuffer[a.nextSequence]
		if !exists {
			break // Wait for the next expected chunk
		}
		
		// Remove processed chunk from buffer
		delete(a.chunkBuffer, a.nextSequence)
		a.nextSequence++
		
		// Add content to the current streaming message
		if len(a.messages) > 0 {
			lastMsg := &a.messages[len(a.messages)-1]
			if lastMsg.Role == "assistant" && lastMsg.Streaming {
				// DON'T sanitize streaming chunks - preserve spaces!
				// Replace "thinking..." with actual content on first chunk
				if lastMsg.Content == "thinking..." {
					lastMsg.Content = content
					lastMsg.UIOnly = false // Now it's real content, not just UI
				} else {
					lastMsg.Content += content
				}
			}
		}
	}
	
	a.updateViewport()
}

// handleStreamComplete handles stream completion
func (a *App) handleStreamComplete(msg StreamCompleteMsg) {
	a.messagesMutex.Lock()
	defer a.messagesMutex.Unlock()
	
	// Always reset streaming state first
	a.streaming = false
	
	if len(a.messages) > 0 {
		lastMsg := &a.messages[len(a.messages)-1]
		if lastMsg.Role == "assistant" && lastMsg.Streaming {
			lastMsg.Streaming = false
			// Handle any error
			if msg.Error != nil {
				if lastMsg.Content == "thinking..." {
					lastMsg.Content = "Error: " + msg.Error.Error()
				} else {
					lastMsg.Content += "\n\nError: " + msg.Error.Error()
				}
			}
			
			// Add completed assistant response to conversation history
			// Only add text responses (tool calls are handled separately)
			if !lastMsg.UIOnly && lastMsg.Content != "thinking..." {
				a.addToConversation(OpenAIMessage{
					Role:    "assistant",
					Content: lastMsg.Content,
				})
			}
		}
	}
	a.updateViewport()
}

// Global regex patterns for ANSI sequence removal
var (
	ansiPattern = regexp.MustCompile(`\x1b\[[0-9;]*[a-zA-Z]`)
	oscPattern  = regexp.MustCompile(`\x1b\][0-9]*;[^\\]*\\`)
)

// sanitizeContent removes ANSI escape sequences and control characters
func (a *App) sanitizeContent(content string) string {
	// Remove ANSI escape sequences (CSI sequences)
	content = ansiPattern.ReplaceAllString(content, "")
	
	// Remove OSC sequences (like the rgb color codes we're seeing)
	content = oscPattern.ReplaceAllString(content, "")
	
	// Remove common control characters
	content = strings.ReplaceAll(content, "\x07", "") // Bell character
	content = strings.ReplaceAll(content, "\x08", "") // Backspace  
	content = strings.ReplaceAll(content, "\x1b", "") // Escape character
	content = strings.ReplaceAll(content, "\r", "")   // Carriage return
	
	// Remove any remaining control characters (0x00-0x1F except tab, newline)
	var cleaned strings.Builder
	for _, r := range content {
		if r >= 32 || r == '\t' || r == '\n' {
			cleaned.WriteRune(r)
		}
	}
	
	return strings.TrimSpace(cleaned.String())
}

// renderMarkdown renders content (temporarily disabled glamour for debugging)
func (a *App) renderMarkdown(content string) string {
	// Sanitize content first
	content = a.sanitizeContent(content)
	
	// TEMPORARILY DISABLE GLAMOUR - it might be causing ANSI pollution
	// TODO: Re-enable once basic functionality works
	/*
	if a.renderer != nil {
		// Update word wrap based on current viewport width
		if a.ready && a.viewport.Width > 0 {
			a.renderer, _ = glamour.NewTermRenderer(
				glamour.WithAutoStyle(),
				glamour.WithWordWrap(a.viewport.Width-4), // Account for padding
			)
		}
		
		rendered, err := a.renderer.Render(content)
		if err == nil {
			return strings.TrimSpace(rendered)
		}
	}
	*/
	
	// Simple word wrapping without glamour
	return a.wrapText(content, a.viewport.Width)
}

// wrapText provides simple word wrapping
func (a *App) wrapText(text string, width int) string {
	if width <= 0 {
		width = 80 // Default width
	}
	
	words := strings.Fields(text)
	if len(words) == 0 {
		return text
	}
	
	var lines []string
	var currentLine strings.Builder
	
	for _, word := range words {
		// If adding this word would exceed width, start new line
		if currentLine.Len() > 0 && currentLine.Len()+len(word)+1 > width {
			lines = append(lines, currentLine.String())
			currentLine.Reset()
		}
		
		if currentLine.Len() > 0 {
			currentLine.WriteString(" ")
		}
		currentLine.WriteString(word)
	}
	
	if currentLine.Len() > 0 {
		lines = append(lines, currentLine.String())
	}
	
	return strings.Join(lines, "\n")
}

// updateViewport updates the viewport content
func (a *App) updateViewport() {
	if !a.ready {
		return
	}

	var content []string
	for _, msg := range a.messages {
		if msg.Role == "user" {
			// User message styling - always sanitize
			userContent := a.sanitizeContent(msg.Content)
			styled := lipgloss.NewStyle().
				Foreground(lipgloss.Color("#00FFFF")).
				Bold(true).
				PaddingLeft(1).
				Render("► " + userContent)
			content = append(content, styled)
		} else if msg.Role == "system" {
			// System/Tool message styling - always sanitize
			systemContent := a.sanitizeContent(msg.Content)
			styled := lipgloss.NewStyle().
				Foreground(lipgloss.Color("#FFD700")).
				PaddingLeft(1).
				Render(systemContent)
			content = append(content, styled)
		} else {
			// Assistant message styling
			prefix := "🤖 JERRY: "
			if msg.Streaming {
				prefix = "🤖 JERRY: " + "▌" // Show cursor when streaming
			}
			
			// Process assistant messages
			var messageContent string
			if !msg.Streaming && msg.Content != "thinking..." {
				// For completed messages, use renderMarkdown (which includes sanitization)
				messageContent = a.renderMarkdown(msg.Content)
			} else {
				// For streaming messages, sanitize but preserve real-time content
				messageContent = a.sanitizeContent(msg.Content)
			}
			
			styled := lipgloss.NewStyle().
				Foreground(lipgloss.Color("#00FF41")).
				PaddingLeft(1).
				Render(prefix + messageContent)
			content = append(content, styled)
		}
		content = append(content, "") // Add spacing
	}

	a.viewport.SetContent(strings.Join(content, "\n"))
	a.viewport.GotoBottom()
}

// renderStatusBar renders the bottom status bar
func (a *App) renderStatusBar() string {
	modeStyle := lipgloss.NewStyle().
		Background(lipgloss.Color("#874BFD")).
		Foreground(lipgloss.Color("#FFFFFF")).
		Padding(0, 1).
		Bold(true)

	safetyStyle := lipgloss.NewStyle().
		Background(func() lipgloss.Color {
			if a.safetyMode == SafetyYolo {
				return lipgloss.Color("#FF0000")
			}
			return lipgloss.Color("#00AA00")
		}()).
		Foreground(lipgloss.Color("#FFFFFF")).
		Padding(0, 1).
		Bold(true)

	providerStyle := lipgloss.NewStyle().
		Background(lipgloss.Color("#444444")).
		Foreground(lipgloss.Color("#FFFFFF")).
		Padding(0, 1)

	// Calculate token usage (simplified)
	totalTokens := 0
	for _, msg := range a.messages {
		// Skip welcome message and empty messages
		if msg.Content != "" && !strings.Contains(msg.Content, "JERRY") {
			totalTokens += len(strings.Fields(msg.Content))
		}
	}
	
	var tokenDisplay string
	if totalTokens < 1000 {
		tokenDisplay = fmt.Sprintf("~%d", totalTokens)
	} else {
		tokenDisplay = fmt.Sprintf("~%dk", totalTokens/1000)
	}

	tokenStyle := lipgloss.NewStyle().
		Background(lipgloss.Color("#333333")).
		Foreground(lipgloss.Color("#FFFFFF")).
		Padding(0, 1)

	statusItems := []string{
		modeStyle.Render(fmt.Sprintf("MODE: %s", strings.ToUpper(string(a.currentMode)))),
		safetyStyle.Render(func() string {
			if a.safetyMode == SafetyYolo {
				return "⚡ YOLO"
			}
			return "🛡 SAFE"
		}()),
		providerStyle.Render(fmt.Sprintf("%s:%s", strings.ToUpper(string(a.config.Provider)), a.config.Model)),
		tokenStyle.Render(fmt.Sprintf("TOKENS: %s", tokenDisplay)),
	}

	// Create a full-width status bar with dark background
	statusContent := lipgloss.JoinHorizontal(lipgloss.Left, statusItems...)
	
	// Fill the remaining width with dark background
	statusBarStyle := lipgloss.NewStyle().
		Background(lipgloss.Color("#111111")).
		Width(a.width).
		Align(lipgloss.Left)
		
	return statusBarStyle.Render(statusContent)
}

// getSystemPrompt returns system prompt based on current mode
func (a *App) getSystemPrompt() string {
	switch a.currentMode {
	case ModeConvo:
		return `You are JERRY - a laid-back, friendly coding buddy. You're here to chat about what we're working on, brainstorm ideas, and keep things casual. You have access to read_file, list_directory, and find_files tools to help explore and understand codebases while we chat.`
	case ModePlan:
		return `You are JERRY - an expert software architect and planner. You excel at breaking down complex problems, designing clean architectures, and creating step-by-step implementation plans. Use read_file, list_directory, and find_files to analyze existing code structure and plan improvements.`
	case ModeHacker:
		return `You are JERRY - an elite coding AI in full hacker mode. Use all available functions to read, write, list, execute commands, and find files efficiently. Be direct, write clean code, and execute efficiently. You have full access to all tools including write_file and execute_command.`
	default:
		return `You are JERRY - a helpful coding assistant with access to read_file, list_directory, and find_files tools.`
	}
}

// addToConversation safely adds a message to conversation history
func (a *App) addToConversation(msg OpenAIMessage) {
	a.conversationMutex.Lock()
	defer a.conversationMutex.Unlock()
	a.conversation = append(a.conversation, msg)
}

// getConversationHistory returns clean conversation history for LLM
func (a *App) getConversationHistory() []OpenAIMessage {
	a.conversationMutex.Lock()
	defer a.conversationMutex.Unlock()
	// Return a copy to prevent concurrent modification
	result := make([]OpenAIMessage, len(a.conversation))
	copy(result, a.conversation)
	return result
}


// handleCommand handles slash commands
func (a *App) handleCommand(cmd string) {
	parts := strings.Fields(cmd[1:]) // Remove the '/'
	if len(parts) == 0 {
		return
	}

	switch strings.ToLower(parts[0]) {
	case "debug":
		// Show conversation history for debugging
		history := a.getConversationHistory()
		debugOutput := fmt.Sprintf("=== CONVERSATION DEBUG ===\nMessages: %d\n", len(history))
		for i, msg := range history {
			debugOutput += fmt.Sprintf("[%d] Role: %s", i, msg.Role)
			if msg.Content != "" {
				content := msg.Content
				if len(content) > 100 {
					content = content[:100] + "..."
				}
				debugOutput += fmt.Sprintf(", Content: %s", content)
			}
			if len(msg.ToolCalls) > 0 {
				debugOutput += fmt.Sprintf(", ToolCalls: %d", len(msg.ToolCalls))
			}
			if msg.ToolCallID != "" {
				debugOutput += fmt.Sprintf(", ToolCallID: %s", msg.ToolCallID)
			}
			debugOutput += "\n"
		}
		
		a.messages = append(a.messages, Message{
			Role:    "system",
			Content: debugOutput,
			UIOnly:  true,
		})

	case "help":
		helpText := `Available commands:
/help - Show this help
/debug - Show conversation history
/mode <convo|plan|hack> - Switch modes  
/yolo - Enable YOLO mode (no safety)
/safe - Enable safe mode
/clear - Clear chat history`
		
		a.messages = append(a.messages, Message{
			Role:    "assistant",
			Content: helpText,
		})

	case "clear":
		a.messages = []Message{}
		a.conversationMutex.Lock()
		a.conversation = []OpenAIMessage{}
		a.conversationMutex.Unlock()
		a.addWelcomeMessage()

	case "yolo":
		a.safetyMode = SafetyYolo
		a.messages = append(a.messages, Message{
			Role:    "assistant", 
			Content: "⚡ YOLO MODE ACTIVATED - NO BRAKES!",
		})

	case "safe":
		a.safetyMode = SafetyNormal
		a.messages = append(a.messages, Message{
			Role:    "assistant",
			Content: "🛡 Safety mode enabled",
		})

	case "mode":
		if len(parts) > 1 {
			switch strings.ToLower(parts[1]) {
			case "convo", "chat":
				a.currentMode = ModeConvo
				a.messages = append(a.messages, Message{
					Role:    "assistant",
					Content: "◈ Switched to CONVERSATION mode",
				})
			case "plan":
				a.currentMode = ModePlan
				a.messages = append(a.messages, Message{
					Role:    "assistant", 
					Content: "◇ Switched to PLANNING mode",
				})
			case "hack", "hacker":
				a.currentMode = ModeHacker
				a.messages = append(a.messages, Message{
					Role:    "assistant",
					Content: "◆ Switched to HACKER mode",
				})
			}
		}
	}

	a.updateViewport()
}

// listenForStreamChunks returns a command to listen for stream chunks (blocking)
func (a *App) listenForStreamChunks() tea.Cmd {
	return func() tea.Msg {
		// This blocks until we get a message, which is what we want
		chunk := <-streamChan
		if chunk.Done {
			return StreamCompleteMsg{Error: chunk.Error}
		}
		return chunk
	}
}

// listenForToolCalls returns a command to listen for tool calls (blocking when available)
func (a *App) listenForToolCalls() tea.Cmd {
	return func() tea.Msg {
		// Block and wait for tool calls
		toolCall := <-toolCallChan
		return toolCall
	}
}

// listenForToolResults returns a command to listen for tool results (blocking when available) 
func (a *App) listenForToolResults() tea.Cmd {
	return func() tea.Msg {
		// Block and wait for tool results
		result := <-toolResultChan
		return result
	}
}

// handleToolCall processes incoming tool calls
func (a *App) handleToolCall(msg ToolCallMsg) {
	// Validate tool call before processing
	if msg.ToolCall.Function.Name == "" {
		// Skip invalid tool calls with empty names
		return
	}
	
	if msg.ToolCall.ID == "" {
		// Skip tool calls without IDs
		return
	}
	
	// Add assistant message with this tool call immediately
	a.addToConversation(OpenAIMessage{
		Role:      "assistant",
		ToolCalls: []OpenAIToolCall{msg.ToolCall},
	})

	// Add tool call message to UI with debug
	args := msg.ToolCall.Function.Arguments
	if len(args) > 50 {
		args = args[:50] + "..."
	}
	toolDisplay := fmt.Sprintf("🔧 Calling tool: %s\nArgs: %s", msg.ToolCall.Function.Name, args)
	
	a.messagesMutex.Lock()
	a.messages = append(a.messages, Message{
		Role:    "assistant",
		Content: toolDisplay,
		UIOnly:  true, // This is for UI display only, not part of LLM conversation
	})
	a.updateViewport()
	a.messagesMutex.Unlock()

	// Execute the tool in background
	go func() {
		// Handle empty arguments for list_directory (it doesn't require args)
		args := msg.ToolCall.Function.Arguments
		if args == "" && msg.ToolCall.Function.Name == "list_directory" {
			args = "{}"
		}
		
		// Validate JSON before executing
		if args != "" && !isValidJSON(args) {
			toolResultChan <- ToolResultMsg{
				ToolCall: msg.ToolCall,
				Result:   fmt.Sprintf("Invalid JSON arguments: %s", args),
			}
			return
		}

		executor := NewToolExecutor()
		result := executor.ExecuteTool(ToolCall{
			Name: msg.ToolCall.Function.Name,
			Args: args,
		})
		
		toolResultChan <- ToolResultMsg{
			ToolCall: msg.ToolCall,
			Result:   result,
		}
	}()
}

// handleToolResult processes tool execution results
func (a *App) handleToolResult(msg ToolResultMsg) {
	// Add tool result to conversation immediately (OpenAI spec)
	a.addToConversation(OpenAIMessage{
		Role:       "tool",
		Content:    msg.Result,
		ToolCallID: msg.ToolCall.ID,
	})
	
	// Add tool result to UI
	resultDisplay := fmt.Sprintf("📋 Tool result (%s):\n%s", msg.ToolCall.Function.Name, msg.Result)
	a.messagesMutex.Lock()
	a.messages = append(a.messages, Message{
		Role:    "system",
		Content: resultDisplay,
		UIOnly:  true, // This is for UI display only, not part of LLM conversation
	})
	a.updateViewport()
	a.messagesMutex.Unlock()
}


// isValidJSON checks if a string is valid JSON
func isValidJSON(s string) bool {
	var js json.RawMessage
	return json.Unmarshal([]byte(s), &js) == nil
}