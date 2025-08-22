package main

import (
	"fmt"
	"strings"

	"github.com/charmbracelet/glamour"
	"github.com/charmbracelet/lipgloss"
)

// updateViewportContent updates the viewport with HACKERMAN styling
func (a *App) updateViewportContent() {
	if !a.ready {
		return
	}

	var content []string
	for _, msg := range a.messages {
		if msg.Role == "user" {
			// User message styling - HACKERMAN cyan with left border
			userContent := msg.Content
			if a.width > 0 && len(userContent) > a.width-10 {
				userContent = a.wrapText(userContent, a.width-10)
			}
			// Create left border style
			borderStyle := lipgloss.NewStyle().
				BorderStyle(lipgloss.ThickBorder()).
				BorderLeft(true).
				BorderForeground(lipgloss.Color("#00CED1")).
				PaddingLeft(1)
			
			msgStyle := lipgloss.NewStyle().
				Foreground(lipgloss.Color("#00FFFF")).
				Bold(true).
				Render("You: " + userContent)
			
			styled := borderStyle.Render(msgStyle)
			content = append(content, styled)
		} else if msg.Role == "system" {
			// System/Tool message styling - HACKERMAN amber with left border
			var systemContent string
			
			// Check if this is a plan message that should be rendered as markdown
			if strings.Contains(msg.Content, "**") || strings.Contains(msg.Content, "📋") {
				// Render as markdown for better formatting
				systemContent = a.renderMarkdown(msg.Content)
			} else {
				// Plain text for other system messages
				systemContent = msg.Content
				if a.width > 0 && len(systemContent) > a.width-10 {
					systemContent = a.wrapText(systemContent, a.width-10)
				}
			}
			
			// Create left border style
			borderStyle := lipgloss.NewStyle().
				BorderStyle(lipgloss.NormalBorder()).
				BorderLeft(true).
				BorderForeground(lipgloss.Color("#FFA500")).
				PaddingLeft(1)
			
			msgStyle := lipgloss.NewStyle().
				Foreground(lipgloss.Color("#FFB000")).
				Render(systemContent)
			
			styled := borderStyle.Render(msgStyle)
			content = append(content, styled)
		} else {
			// Assistant message styling - HACKERMAN matrix green with markdown
			// Skip thinking messages entirely - they're shown above input now
			if msg.Content == "thinking..." {
				continue
			}
			
			prefix := "JERRY: "
			if msg.Streaming {
				prefix = "JERRY: ▌" // Show cursor when streaming
			}
			
			var messageContent string
			if !msg.Streaming && !msg.UIOnly {
				// Use markdown rendering for completed assistant messages
				messageContent = a.renderMarkdown(msg.Content)
			} else {
				// For streaming or UI-only messages, preserve line breaks
				messageContent = a.preserveLineBreaks(msg.Content)
				if a.width > 0 && len(messageContent) > a.width-6 {
					messageContent = a.wrapText(messageContent, a.width-6)
				}
			}
			
			// Create left border style for assistant
			borderStyle := lipgloss.NewStyle().
				BorderStyle(lipgloss.ThickBorder()).
				BorderLeft(true).
				BorderForeground(lipgloss.Color("#00FF00")).
				PaddingLeft(1)
			
			msgStyle := lipgloss.NewStyle().
				Foreground(lipgloss.Color("#00FF41")).
				Render(prefix + messageContent)
			
			styled := borderStyle.Render(msgStyle)
			content = append(content, styled)
		}
		content = append(content, "") // Add spacing
	}

	a.viewport.SetContent(strings.Join(content, "\n"))
	a.viewport.GotoBottom()
}

// wrapText wraps text to specified width
func (a *App) wrapText(text string, width int) string {
	if width <= 0 {
		return text
	}
	
	var lines []string
	for _, line := range strings.Split(text, "\n") {
		if len(line) <= width {
			lines = append(lines, line)
			continue
		}
		
		// Wrap long lines
		var currentLine strings.Builder
		words := strings.Fields(line)
		for i, word := range words {
			if currentLine.Len()+len(word)+1 > width && currentLine.Len() > 0 {
				lines = append(lines, currentLine.String())
				currentLine.Reset()
			}
			if i > 0 && currentLine.Len() > 0 {
				currentLine.WriteString(" ")
			}
			currentLine.WriteString(word)
		}
		if currentLine.Len() > 0 {
			lines = append(lines, currentLine.String())
		}
	}
	
	return strings.Join(lines, "\n")
}

// renderMarkdown renders markdown content with proper line break handling
func (a *App) renderMarkdown(content string) string {
	if a.renderer == nil {
		// Fallback: preserve line breaks in plain text
		return content
	}
	
	// Update word wrap based on current viewport width
	if a.ready && a.viewport.Width > 0 {
		// Create renderer with fixed settings to avoid terminal queries
		a.renderer, _ = glamour.NewTermRenderer(
			glamour.WithStylePath("dark"),
			glamour.WithWordWrap(a.viewport.Width-6),
		)
	}
	
	rendered, err := a.renderer.Render(content)
	if err != nil {
		// Fallback: preserve line breaks in plain text
		return content
	}
	
	return strings.TrimSpace(rendered)
}

// preserveLineBreaks ensures line breaks are visible in plain text
func (a *App) preserveLineBreaks(content string) string {
	// Simply preserve the content as-is for streaming
	lines := strings.Split(content, "\n")
	var result []string
	
	for _, line := range lines {
		if strings.TrimSpace(line) == "" {
			result = append(result, "") // Keep empty lines
		} else {
			result = append(result, line)
		}
	}
	
	return strings.Join(result, "\n")
}

// getContextUsage estimates the current context usage in tokens
func (a *App) getContextUsage() int {
	// Rough estimation: 1 token ≈ 4 characters
	totalChars := 0
	
	// Count conversation history
	a.conversationMutex.Lock()
	for _, msg := range a.conversation {
		totalChars += len(msg.Content)
		// Add some overhead for role and metadata
		totalChars += 20
		
		// Count tool calls if present
		for _, tc := range msg.ToolCalls {
			totalChars += len(tc.Function.Name)
			totalChars += len(tc.Function.Arguments)
			totalChars += 30 // Overhead for structure
		}
	}
	a.conversationMutex.Unlock()
	
	// Add system prompt
	totalChars += len(a.getSystemPrompt())
	
	// Rough token estimation
	return totalChars / 4
}

// renderStatusBar renders the HACKERMAN status bar
func (a *App) renderStatusBar() string {
	// Mode style changes color based on current mode
	var modeColor lipgloss.Color
	var modeIcon string
	var modeName string
	
	switch a.currentMode {
	case ModeConvo:
		modeColor = lipgloss.Color("#00FFFF") // Cyan for conversation
		modeIcon = "💬"
		modeName = "CONVO"
	case ModePlan:
		modeColor = lipgloss.Color("#FFB000") // Amber for planning
		modeIcon = "📋"
		modeName = "PLAN"
	case ModeHacker:
		modeColor = lipgloss.Color("#00FF41") // Matrix green for hacker
		modeIcon = "💀"
		modeName = "HACKER"
	}
	
	modeStyle := lipgloss.NewStyle().
		Background(modeColor).
		Foreground(lipgloss.Color("#000000")).
		Padding(0, 1).
		Bold(true)

	// Tools indicator integrated into mode
	toolsEmoji := "📖" // Read-only by default
	if a.currentMode == ModeHacker {
		toolsEmoji = "🔧" // All tools in hacker mode
	}

	safetyStyle := lipgloss.NewStyle().
		Background(func() lipgloss.Color {
			if a.safetyMode == SafetyYolo {
				return lipgloss.Color("#FF0000")
			}
			return lipgloss.Color("#00FF41")
		}()).
		Foreground(lipgloss.Color("#000000")).
		Padding(0, 1).
		Bold(true)

	// Build status items
	statusItems := []string{
		modeStyle.Render(fmt.Sprintf("%s %s %s", modeIcon, modeName, toolsEmoji)),
		safetyStyle.Render(func() string {
			if a.safetyMode == SafetyYolo {
				return "🔥 YOLO"
			}
			return "🛡 SAFE"
		}()),
	}
	
	// Remove streaming indicator - it's shown above input now
	
	// Add model info (no provider)
	modelStyle := lipgloss.NewStyle().
		Background(lipgloss.Color("#1A1A1A")).
		Foreground(lipgloss.Color("#FFB000")).
		Padding(0, 1)
	statusItems = append(statusItems, modelStyle.Render(fmt.Sprintf("🧠 %s", a.config.Model)))
	
	// Add context usage (only if MaxContextTokens is set)
	if a.config.MaxContextTokens > 0 {
		contextUsage := a.getContextUsage()
		contextPercent := (contextUsage * 100) / a.config.MaxContextTokens
		
		var contextColor lipgloss.Color
		if contextPercent > 80 {
			contextColor = lipgloss.Color("#FF0000") // Red when near limit
		} else if contextPercent > 60 {
			contextColor = lipgloss.Color("#FFA500") // Orange when getting full
		} else {
			contextColor = lipgloss.Color("#00FF41") // Green when plenty of space
		}
		
		contextStyle := lipgloss.NewStyle().
			Background(lipgloss.Color("#2A2A2A")).
			Foreground(contextColor).
			Padding(0, 1)
		statusItems = append(statusItems, contextStyle.Render(fmt.Sprintf("📊 %d/%d tokens", contextUsage, a.config.MaxContextTokens)))
	} else {
		// Show context usage without limit
		contextUsage := a.getContextUsage()
		contextStyle := lipgloss.NewStyle().
			Background(lipgloss.Color("#2A2A2A")).
			Foreground(lipgloss.Color("#00FF41")).
			Padding(0, 1)
		statusItems = append(statusItems, contextStyle.Render(fmt.Sprintf("📊 %d tokens", contextUsage)))
	}

	// Create full-width status bar
	statusContent := lipgloss.JoinHorizontal(lipgloss.Left, statusItems...)
	return lipgloss.NewStyle().
		Background(lipgloss.Color("#111111")).
		Width(a.width).
		Align(lipgloss.Left).
		Render(statusContent)
}