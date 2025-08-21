package main

import (
	"strings"
)

// checkInputForANSI checks if the input contains ANSI sequences
func (a *App) checkInputForANSI() bool {
	value := a.input.Value()
	// Only check for actual escape sequences, not normal text
	return strings.Contains(value, "\x1b") || 
	       strings.Contains(value, "]11;rgb") ||
	       strings.Contains(value, "\x1b[") ||
	       strings.Contains(value, "\x1b]")
}

// cleanInputIfNeeded performs minimal cleaning only when ANSI is detected
func (a *App) cleanInputIfNeeded() {
	if !a.checkInputForANSI() {
		return // No cleaning needed
	}
	
	// Only clean if we detect ANSI pollution
	currentValue := a.input.Value()
	cleaned := a.removeANSISequences(currentValue)
	
	if cleaned != currentValue {
		// Save cursor position if possible
		a.input.SetValue(cleaned)
	}
}

// removeANSISequences removes only ANSI escape sequences, preserving normal text
func (a *App) removeANSISequences(content string) string {
	// Remove OSC sequences (like ]11;rgb:0000\)
	content = strings.ReplaceAll(content, "]11;rgb:0000\\", "")
	content = strings.ReplaceAll(content, "]11;rgb", "")
	
	// Remove ESC sequences
	for strings.Contains(content, "\x1b[") {
		start := strings.Index(content, "\x1b[")
		if start == -1 {
			break
		}
		end := start + 2
		for end < len(content) && !isANSITerminator(content[end]) {
			end++
		}
		if end < len(content) {
			end++ // Include the terminator
		}
		content = content[:start] + content[end:]
	}
	
	// Remove OSC sequences with \x1b]
	for strings.Contains(content, "\x1b]") {
		start := strings.Index(content, "\x1b]")
		if start == -1 {
			break
		}
		end := start + 2
		for end < len(content) && content[end] != '\x07' && content[end] != '\\' {
			end++
		}
		if end < len(content) {
			end++ // Include the terminator
		}
		content = content[:start] + content[end:]
	}
	
	// Remove any remaining control characters except newlines and tabs
	var result strings.Builder
	for _, r := range content {
		if r == '\n' || r == '\t' || r >= 32 {
			result.WriteRune(r)
		}
	}
	
	return result.String()
}

// isANSITerminator checks if a byte is an ANSI sequence terminator
func isANSITerminator(b byte) bool {
	return (b >= 'A' && b <= 'Z') || (b >= 'a' && b <= 'z')
}

// processUserInput handles user input submission
func (a *App) processUserInput() (string, bool) {
	if a.streaming || a.input.Value() == "" {
		return "", false
	}
	
	userMessage := strings.TrimSpace(a.input.Value())
	a.input.SetValue("")
	
	// Add user message to UI
	a.messagesMutex.Lock()
	a.messages = append(a.messages, Message{
		Role:    "user", 
		Content: userMessage,
	})
	a.messagesMutex.Unlock()
	
	// Check for slash commands
	if strings.HasPrefix(userMessage, "/") {
		a.handleCommand(userMessage)
		return "", false
	}
	
	// Add to conversation history
	a.addToConversation(OpenAIMessage{
		Role:    "user",
		Content: userMessage,
	})
	
	// Add "thinking..." message
	a.messagesMutex.Lock()
	a.messages = append(a.messages, Message{
		Role:      "assistant",
		Content:   "thinking...",
		Streaming: true,
	})
	a.messagesMutex.Unlock()
	
	a.streaming = true
	// Reset chunk ordering for new stream
	a.chunkBuffer = make(map[int]string)
	a.nextSequence = 0
	a.updateViewportContent()
	
	return userMessage, true
}