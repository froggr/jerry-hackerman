package main

import (
	"context"
	"sync"

	"github.com/charmbracelet/bubbles/textarea"
	"github.com/charmbracelet/bubbles/viewport"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/glamour"
	"github.com/charmbracelet/lipgloss"
)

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

	// Context for canceling operations
	ctx    context.Context
	cancel context.CancelFunc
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
	}

	// Add HACKERMAN welcome message
	app.addWelcomeMessage()
	
	return app
}

// Init initializes the app
func (a *App) Init() tea.Cmd {
	return tea.Batch(
		textarea.Blink,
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
		viewportHeight := a.height - 4 // Leave space for input and status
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
		// Handle special keys first
		switch msg.String() {
		case "ctrl+c":
			a.cancel()
			return a, tea.Quit
			
		case "esc":
			// Cancel slash menu if showing, otherwise quit
			if a.showSlashMenu {
				a.showSlashMenu = false
				a.slashMenuFilter = ""
				a.slashMenuIndex = 0
				return a, nil
			}
			a.cancel()
			return a, tea.Quit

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
		a.handleStreamChunk(msg)
		// Continue listening for more chunks unless it's done
		if !msg.Done {
			cmds = append(cmds, a.listenForStreamChunks())
		}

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

	default:
		// Update viewport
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
	
	// Clean input only if needed before render
	a.cleanInputIfNeeded()

	// Simple layout
	chatArea := a.viewport.View()
	inputArea := lipgloss.NewStyle().
		Border(lipgloss.RoundedBorder()).
		BorderForeground(lipgloss.Color("#00FF41")).
		Padding(0, 1).
		Render(a.input.View())

	// HACKERMAN status bar
	statusBar := a.renderStatusBar()

	// Add slash menu if showing
	if a.showSlashMenu {
		slashMenu := a.renderSlashMenu()
		return lipgloss.JoinVertical(lipgloss.Left, chatArea, inputArea, slashMenu, statusBar)
	}

	return lipgloss.JoinVertical(lipgloss.Left, chatArea, inputArea, statusBar)
}