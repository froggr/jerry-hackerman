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
			// User message styling - HACKERMAN cyan
			userContent := msg.Content
			if a.width > 0 && len(userContent) > a.width-6 {
				userContent = a.wrapText(userContent, a.width-6)
			}
			styled := lipgloss.NewStyle().
				Foreground(lipgloss.Color("#00FFFF")).
				Bold(true).
				PaddingLeft(1).
				Render("► " + userContent)
			content = append(content, styled)
		} else if msg.Role == "system" {
			// System/Tool message styling - HACKERMAN gold
			systemContent := msg.Content
			if a.width > 0 && len(systemContent) > a.width-6 {
				systemContent = a.wrapText(systemContent, a.width-6)
			}
			styled := lipgloss.NewStyle().
				Foreground(lipgloss.Color("#FFD700")).
				PaddingLeft(1).
				Render(systemContent)
			content = append(content, styled)
		} else {
			// Assistant message styling - HACKERMAN matrix green with markdown
			prefix := "🤖 JERRY: "
			if msg.Streaming {
				prefix = "🤖 JERRY: " + "▌" // Show cursor when streaming
			}
			
			var messageContent string
			if !msg.Streaming && msg.Content != "thinking..." && !msg.UIOnly {
				// Use markdown rendering for completed assistant messages
				messageContent = a.renderMarkdown(msg.Content)
			} else {
				// For streaming or UI-only messages, preserve line breaks
				messageContent = a.preserveLineBreaks(msg.Content)
				if a.width > 0 && len(messageContent) > a.width-6 {
					messageContent = a.wrapText(messageContent, a.width-6)
				}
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

// renderStatusBar renders the HACKERMAN status bar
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
			return lipgloss.Color("#00FF41")
		}()).
		Foreground(lipgloss.Color("#000000")).
		Padding(0, 1).
		Bold(true)

	// Build status items
	statusItems := []string{
		modeStyle.Render(fmt.Sprintf("MODE: %s", strings.ToUpper(string(a.currentMode)))),
		safetyStyle.Render(func() string {
			if a.safetyMode == SafetyYolo {
				return "🔥 YOLO"
			}
			return "🛡 SAFE"
		}()),
	}
	
	// Add streaming indicator
	if a.streaming {
		streamStyle := lipgloss.NewStyle().
			Background(lipgloss.Color("#FFA500")).
			Foreground(lipgloss.Color("#000000")).
			Padding(0, 1).
			Bold(true)
		statusItems = append(statusItems, streamStyle.Render("⚡ STREAMING"))
	}

	// Add config info based on mode
	if a.currentMode == ModeHacker {
		toolStyle := lipgloss.NewStyle().
			Background(lipgloss.Color("#00FF41")).
			Foreground(lipgloss.Color("#000000")).
			Padding(0, 1)
		statusItems = append(statusItems, toolStyle.Render("🔧 ALL TOOLS"))
	} else {
		toolStyle := lipgloss.NewStyle().
			Background(lipgloss.Color("#333333")).
			Foreground(lipgloss.Color("#FFFFFF")).
			Padding(0, 1)
		statusItems = append(statusItems, toolStyle.Render("📖 READ-ONLY"))
	}

	// Create full-width status bar
	statusContent := lipgloss.JoinHorizontal(lipgloss.Left, statusItems...)
	return lipgloss.NewStyle().
		Background(lipgloss.Color("#111111")).
		Width(a.width).
		Align(lipgloss.Left).
		Render(statusContent)
}