package main

import (
	"context"
	"fmt"
	"sync"

	"github.com/charmbracelet/bubbles/spinner"
	"github.com/charmbracelet/bubbles/textarea"
	"github.com/charmbracelet/bubbles/viewport"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/glamour"
	"github.com/charmbracelet/lipgloss"
)

// PermissionRequestMsg is sent when a tool needs permission
type PermissionRequestMsg struct {
	ToolName    string
	Description string
	Details     string
}

// HACKERMAN app structure
type App struct {
	// UI components
	viewport viewport.Model
	input    textarea.Model
	renderer *glamour.TermRenderer
	ready    bool

	// State
	messages       []Message        // UI display messages
	conversation   []OpenAIMessage  // Clean LLM conversation history
	streaming      bool
	currentMode    JerryMode
	safetyMode     SafetyMode

	// Tool call accumulation
	pendingToolCalls map[string]*OpenAIToolCall // map[id]*toolcall to accumulate streaming data
	
	// Tool batch tracking
	currentToolBatch   []ToolCallMsg            // Current batch of tool calls being processed
	toolBatchResults   map[string]ToolResultMsg // Results for current batch
	toolBatchExpected  int                      // Number of results expected in current batch
	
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

	// UI dimensions (responsive)
	width  int
	height int
	
	// Slash command menu
	showSlashMenu    bool
	slashMenuItems   []SlashCommand
	slashMenuIndex   int
	slashMenuFilter  string

	// Spinner for thinking animation
	spinner spinner.Model

	// Context for canceling operations
	ctx    context.Context
	cancel context.CancelFunc
	
	// Permission system
	pendingPermission *PermissionRequest
	permissionChan    chan bool
}

// newApp creates a new HACKERMAN app
func newApp(config Config) *App {
	ctx, cancel := context.WithCancel(context.Background())
	
	// Create textarea with better settings
	ta := textarea.New()
	ta.Placeholder = "Enter message... (/ for commands)"
	ta.CharLimit = 4000
	ta.SetWidth(80)
	ta.SetHeight(3)
	ta.FocusedStyle.CursorLine = lipgloss.NewStyle()
	ta.ShowLineNumbers = false
	
	// Configure key bindings - Ctrl+Enter for multiline, Enter for send
	ta.KeyMap.InsertNewline.SetKeys("ctrl+enter")
	
	// Focus the textarea so user can type
	ta.Focus()

	// Create glamour renderer with fixed settings to avoid terminal queries
	renderer, err := glamour.NewTermRenderer(
		glamour.WithStylePath("dark"),
		glamour.WithWordWrap(80),
	)
	if err != nil {
		renderer = nil // Fallback gracefully
	}

	// Create LLM client
	llmClient := NewStreamingLLMClient(config.Provider, config.Model, config.BaseURL, config.APIKey)

	// Create custom hackerman spinner - using the "points" spinner for matrix feel
	s := spinner.New()
	s.Spinner = spinner.Points
	s.Style = lipgloss.NewStyle().Foreground(lipgloss.Color("#00FF41"))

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
		pendingToolCalls:   make(map[string]*OpenAIToolCall),
		currentToolBatch:   []ToolCallMsg{},
		toolBatchResults:   make(map[string]ToolResultMsg),
		toolBatchExpected:  0,
		chunkBuffer:        make(map[int]string),
		nextSequence:       0,
		slashMenuItems:   getSlashCommands(),
		showSlashMenu:    false,
		slashMenuIndex:   0,
		slashMenuFilter:  "",
		spinner:          s,
		permissionChan:   make(chan bool),
	}

	// Add HACKERMAN welcome message
	app.addWelcomeMessage()
	
	return app
}

// Init initializes the app
func (a *App) Init() tea.Cmd {
	return tea.Batch(
		textarea.Blink,
		a.spinner.Tick,
		a.listenForStreamChunks(),
		a.listenForToolCalls(),
		a.listenForToolResults(),
		a.listenForContinueWithTools(),
	)
}

// Update handles messages
func (a *App) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	var cmds []tea.Cmd

	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		a.width = msg.Width
		a.height = msg.Height

		// Responsive height calculation
		viewportHeight := a.height - 7 // Leave more space for input, borders and status
		if viewportHeight < 3 {
			viewportHeight = 3 // Minimum usable height
		}

		// Responsive width calculation
		viewportWidth := a.width
		if viewportWidth < 20 {
			viewportWidth = 20 // Minimum usable width
		}

		if !a.ready {
			a.viewport = viewport.New(viewportWidth, viewportHeight)
			a.ready = true
		} else {
			a.viewport.Width = viewportWidth
			a.viewport.Height = viewportHeight
		}

		// Responsive input width
		inputWidth := a.width - 4
		if inputWidth < 10 {
			inputWidth = 10 // Minimum input width
		}
		a.input.SetWidth(inputWidth)
		
		// Clean input only if ANSI sequences are detected
		a.cleanInputIfNeeded()
		
		a.updateViewportContent()

	case tea.KeyMsg:
		// Handle permission prompts first
		if a.pendingPermission != nil {
			switch msg.String() {
			case "y", "Y":
				// Approve permission
				a.permissionChan <- true
				a.messagesMutex.Lock()
				a.messages = append(a.messages, Message{
					Role:    "system",
					Content: fmt.Sprintf("✅ Permission granted for: %s", a.pendingPermission.ToolName),
					UIOnly:  true,
				})
				a.messagesMutex.Unlock()
				a.pendingPermission = nil
				a.updateViewportContent()
				return a, nil
			case "n", "N":
				// Deny permission
				a.permissionChan <- false
				a.messagesMutex.Lock()
				a.messages = append(a.messages, Message{
					Role:    "system",
					Content: fmt.Sprintf("❌ Permission denied for: %s", a.pendingPermission.ToolName),
					UIOnly:  true,
				})
				a.messagesMutex.Unlock()
				a.pendingPermission = nil
				a.updateViewportContent()
				return a, nil
			}
			// Ignore other keys during permission prompt
			return a, nil
		}
		
		// Handle special keys
		switch msg.String() {
		case "ctrl+c":
			a.cancel()
			return a, tea.Quit
			
		case "esc":
			// Cancel slash menu if showing
			if a.showSlashMenu {
				a.showSlashMenu = false
				a.slashMenuFilter = ""
				a.slashMenuIndex = 0
				return a, nil
			}
			
			// Cancel current streaming/request
			if a.streaming {
				a.cancel()
				a.streaming = false
				
				// Remove last user message from conversation and put it back in input
				a.conversationMutex.Lock()
				if len(a.conversation) > 0 && a.conversation[len(a.conversation)-1].Role == "user" {
					lastMsg := a.conversation[len(a.conversation)-1]
					a.conversation = a.conversation[:len(a.conversation)-1]
					a.input.SetValue(lastMsg.Content)
				}
				a.conversationMutex.Unlock()
				
				// Add cancel message to UI
				a.messagesMutex.Lock()
				a.messages = append(a.messages, Message{
					Role:    "system",
					Content: "🚫 Request cancelled. Message restored to input.",
					UIOnly:  true,
				})
				a.messagesMutex.Unlock()
				
				a.updateViewportContent()
				return a, nil
			}
			
			// If not streaming, do nothing (don't quit)
			return a, nil

		case "tab":
			// Auto-complete slash command if menu is shown
			if a.showSlashMenu {
				filtered := a.getFilteredSlashCommands()
				if len(filtered) > 0 && a.slashMenuIndex < len(filtered) {
					cmd := filtered[a.slashMenuIndex]
					a.input.SetValue(cmd.Usage)
					a.showSlashMenu = false
				}
				return a, nil
			}
			
			// HACKERMAN mode cycling
			switch a.currentMode {
			case ModeConvo:
				a.currentMode = ModePlan
			case ModePlan:
				a.currentMode = ModeHacker
			case ModeHacker:
				a.currentMode = ModeConvo
			}
			return a, nil

		case "enter":
			userMessage, shouldSend := a.processUserInput()
			if shouldSend {
				// Start LLM response
				return a, a.sendToLLM(userMessage)
			}
			return a, nil

		case "up", "down":
			// Handle slash menu navigation
			if a.showSlashMenu {
				filtered := a.getFilteredSlashCommands()
				if len(filtered) > 0 {
					if msg.String() == "down" {
						a.slashMenuIndex = (a.slashMenuIndex + 1) % len(filtered)
					} else {
						a.slashMenuIndex = (a.slashMenuIndex - 1 + len(filtered)) % len(filtered)
					}
				}
				return a, nil
			}
			// Fall through to update input for arrow keys when menu not showing
		}

		// Always update input for all key events (including regular typing)
		var inputCmd tea.Cmd
		a.input, inputCmd = a.input.Update(msg)
		if inputCmd != nil {
			cmds = append(cmds, inputCmd)
		}
		
		// Clean input only if ANSI sequences are detected
		a.cleanInputIfNeeded()
		
		// Check if user is typing a slash command
		a.updateSlashMenu()

	case StreamChunkMsg:
		if msg.Done {
			// Stream is complete
			if msg.IsToolCall {
				// This is a completion with tool calls pending
				// Mark streaming as false but don't clear the assistant message
				a.streaming = false
			} else {
				// Normal completion, convert to StreamCompleteMsg
				return a.Update(StreamCompleteMsg{Error: msg.Error})
			}
		} else {
			// Handle the chunk normally
			a.handleStreamChunk(msg)
		}
		// Continue listening for more chunks
		cmds = append(cmds, a.listenForStreamChunks())

	case StreamCompleteMsg:
		a.handleStreamComplete(msg)
		// Continue listening for future streams
		cmds = append(cmds, a.listenForStreamChunks())

	case ToolCallMsg:
		a.handleToolCall(msg)
		// Continue listening for more tool calls
		cmds = append(cmds, a.listenForToolCalls())

	case ToolResultMsg:
		a.handleToolResult(msg)
		// Continue listening for more tool results
		cmds = append(cmds, a.listenForToolResults())

	case ContinueWithToolResultsMsg:
		// Continue the conversation after tool results
		cmd := a.sendToLLMAfterTools()
		if cmd != nil {
			cmds = append(cmds, cmd)
		}
		// Continue listening
		cmds = append(cmds, a.listenForContinueWithTools())
	
	case PermissionRequestMsg:
		// Display permission prompt
		a.pendingPermission = &PermissionRequest{
			ToolName:    msg.ToolName,
			Description: msg.Description,
			Details:     msg.Details,
		}
		
		// Add permission prompt to messages
		a.messagesMutex.Lock()
		promptContent := fmt.Sprintf(`🔒 PERMISSION REQUEST
Tool: %s
Action: %s

%s

Press [Y] to approve or [N] to deny`, msg.ToolName, msg.Description, msg.Details)
		
		a.messages = append(a.messages, Message{
			Role:    "system",
			Content: promptContent,
			UIOnly:  true,
		})
		a.messagesMutex.Unlock()
		a.updateViewportContent()
		return a, nil

	case spinner.TickMsg:
		// Update spinner
		var cmd tea.Cmd
		a.spinner, cmd = a.spinner.Update(msg)
		
		// Force a re-render if we're streaming to update the thinking indicator
		if a.streaming {
			// This will refresh the spinner animation in the thinking area
			// No need to update viewport content since spinner is shown above input
		}
		
		// IMPORTANT: Return the command to continue ticking
		return a, cmd

	default:
		// Update viewport
		var cmd tea.Cmd
		a.viewport, cmd = a.viewport.Update(msg)
		if cmd != nil {
			cmds = append(cmds, cmd)
		}
		
		// Update spinner
		var spinnerCmd tea.Cmd
		a.spinner, spinnerCmd = a.spinner.Update(msg)
		if spinnerCmd != nil {
			cmds = append(cmds, spinnerCmd)
		}
	}

	return a, tea.Batch(cmds...)
}

// View renders the application
func (a *App) View() string {
	if !a.ready {
		return "Loading..."
	}
	
	// Clean input only if needed before render
	a.cleanInputIfNeeded()

	// Simple layout
	chatArea := a.viewport.View()
	
	// Show thinking animation above input if streaming
	var thinkingArea string
	if a.streaming {
		thinkingStyle := lipgloss.NewStyle().
			Foreground(lipgloss.Color("#00FF41")).
			Bold(true).
			PaddingLeft(2)
		thinkingArea = thinkingStyle.Render(a.spinner.View() + " JERRY is thinking...")
	}
	
	inputArea := lipgloss.NewStyle().
		Border(lipgloss.RoundedBorder()).
		BorderForeground(lipgloss.Color("#404040")).
		Padding(0, 1).
		Render(a.input.View())

	// HACKERMAN status bar
	statusBar := a.renderStatusBar()

	// Build layout based on what's visible
	var components []string
	components = append(components, chatArea)
	
	if thinkingArea != "" {
		components = append(components, thinkingArea)
	}
	
	components = append(components, inputArea)
	
	// Add slash menu if showing
	if a.showSlashMenu {
		slashMenu := a.renderSlashMenu()
		components = append(components, slashMenu)
	}
	
	components = append(components, statusBar)

	return lipgloss.JoinVertical(lipgloss.Left, components...)
}