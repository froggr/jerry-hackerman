package main

import (
	"encoding/json"
	"fmt"
	"regexp"
	"strings"
)

// Message represents a chat message
type Message struct {
	Role      string // "user" or "assistant"
	Content   string
	Streaming bool // true if this message is still being streamed
	UIOnly    bool // true if this message is for UI display only (not sent to LLM)
}

// addWelcomeMessage adds the HACKERMAN welcome message
func (a *App) addWelcomeMessage() {
	welcomeMsg := `
    ╦╔═╗╦═╗╦═╗╦ ╦
    ║║╣ ╠╦╝╠╦╝╚╦╝
  ╚═╝╚═╝╩╚═╩╚══╩
   The Hackerman

Type /help for commands or just start chatting!`

	// Only add to UI, not conversation history
	a.messages = append(a.messages, Message{
		Role:    "assistant",
		Content: welcomeMsg,
		UIOnly:  true,
	})

	a.updateViewportContent()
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

// handleToolResult handles tool execution results
func (a *App) handleToolResult(msg ToolResultMsg) {
	// Store the result in our batch tracker
	a.toolBatchResults[msg.ToolCallID] = msg

	// Add tool result to conversation
	a.addToConversation(OpenAIMessage{
		Role:       "tool",
		Content:    msg.Result,
		ToolCallID: msg.ToolCallID,
	})

	// Set streaming flag when first tool result arrives
	if len(a.toolBatchResults) == 1 {
		a.streaming = true
	}

	// Display tool result in UI (simplified, no file contents)
	resultDisplay := a.formatToolResultForUI(msg)
	a.messagesMutex.Lock()
	// Add tool result to messages
	a.messages = append(a.messages, Message{
		Role:    "system",
		Content: resultDisplay,
		UIOnly:  true,
	})
	a.messagesMutex.Unlock()
	a.updateViewportContent()

	// Check if we have all results for the current batch
	if len(a.toolBatchResults) == a.toolBatchExpected {
		// All tools have completed! Now send everything back to the LLM

		// Clear the batch tracking for next time
		a.currentToolBatch = []ToolCallMsg{}
		a.toolBatchResults = make(map[string]ToolResultMsg)
		a.toolBatchExpected = 0

		// Send a message to continue with tool results
		continueWithToolsChan <- ContinueWithToolResultsMsg{}
	}
}

// handleStreamComplete handles stream completion
func (a *App) handleStreamComplete(msg StreamCompleteMsg) {
	a.streaming = false

	// Reset chunk buffer for next stream
	a.chunkBuffer = make(map[int]string)
	a.nextSequence = 0

	if msg.Error != nil {
		a.messagesMutex.Lock()
		a.messages = append(a.messages, Message{
			Role:    "system",
			Content: fmt.Sprintf("❌ Error: %v", msg.Error),
			UIOnly:  true,
		})
		a.messagesMutex.Unlock()
	} else {
		// Mark the last assistant message as complete
		a.messagesMutex.Lock()
		for i := len(a.messages) - 1; i >= 0; i-- {
			if a.messages[i].Role == "assistant" && a.messages[i].Streaming {
				a.messages[i].Streaming = false
				// Also add to conversation history if not UI-only
				if !a.messages[i].UIOnly {
					lastMsg := a.messages[i]
					a.conversationMutex.Lock()
					// Check if we already have this message (to avoid duplicates)
					found := false
					for j := len(a.conversation) - 1; j >= 0 && j >= len(a.conversation)-3; j-- {
						if a.conversation[j].Role == "assistant" && a.conversation[j].Content == lastMsg.Content {
							found = true
							break
						}
					}
					if !found && lastMsg.Content != "" {
						// Note: addToConversation handles its own locking
						a.conversationMutex.Unlock()
						a.addToConversation(OpenAIMessage{
							Role:    "assistant",
							Content: lastMsg.Content,
						})
					} else {
						a.conversationMutex.Unlock()
					}
				}
				break
			}
		}
		a.messagesMutex.Unlock()
	}
	a.updateViewportContent()
}

// formatToolResultForUI formats tool results for display without showing file contents
func (a *App) formatToolResultForUI(msg ToolResultMsg) string {
	toolName := msg.ToolCall.Function.Name
	args := msg.ToolCall.Function.Arguments

	switch toolName {
	case "read_file":
		// Parse the arguments to get file details
		var fileArgs struct {
			Path      string `json:"path"`
			StartLine int    `json:"start_line"`
			EndLine   int    `json:"end_line"`
			MaxChars  int    `json:"max_chars"`
			Full      bool   `json:"full"`
		}
		json.Unmarshal([]byte(args), &fileArgs)

		// Extract metadata from the result
		var fileInfo string

		// Look for file size and line count in the result header
		sizePattern := regexp.MustCompile(`File size: ([0-9,]+ bytes)`)
		linesPattern := regexp.MustCompile(`(\d+) lines`)
		rangePattern := regexp.MustCompile(`lines (\d+)-(\d+)`)

		sizeMatch := sizePattern.FindStringSubmatch(msg.Result)
		linesMatch := linesPattern.FindStringSubmatch(msg.Result)
		rangeMatch := rangePattern.FindStringSubmatch(msg.Result)

		if fileArgs.Full {
			fileInfo = fmt.Sprintf("📄 Read file: %s\n   Mode: Full file", fileArgs.Path)
		} else if rangeMatch != nil {
			fileInfo = fmt.Sprintf("📄 Read file: %s\n   Range: lines %s-%s",
				fileArgs.Path, rangeMatch[1], rangeMatch[2])
		} else if fileArgs.StartLine > 0 || fileArgs.EndLine > 0 {
			fileInfo = fmt.Sprintf("📄 Read file: %s\n   Range: lines %d-%d",
				fileArgs.Path, fileArgs.StartLine, fileArgs.EndLine)
		} else {
			fileInfo = fmt.Sprintf("📄 Read file: %s", fileArgs.Path)
		}

		if sizeMatch != nil {
			fileInfo += fmt.Sprintf("\n   Size: %s", sizeMatch[1])
		}
		if linesMatch != nil {
			fileInfo += fmt.Sprintf(" (%s lines)", linesMatch[1])
		}

		return fmt.Sprintf("🔧 Tool: %s\n%s", toolName, fileInfo)

	case "write_file":
		var writeArgs struct {
			Path    string `json:"path"`
			Content string `json:"content"`
		}
		json.Unmarshal([]byte(args), &writeArgs)

		lines := strings.Count(writeArgs.Content, "\n") + 1
		bytes := len(writeArgs.Content)

		return fmt.Sprintf("🔧 Tool: %s\n📝 Wrote file: %s\n   Size: %d bytes (%d lines)",
			toolName, writeArgs.Path, bytes, lines)

	case "list_directory":
		var dirArgs struct {
			Path string `json:"path"`
		}
		json.Unmarshal([]byte(args), &dirArgs)

		path := dirArgs.Path
		if path == "" || path == "." {
			path = "current directory"
		}

		// Count items in result
		itemCount := strings.Count(msg.Result, "\n") + 1
		if strings.Contains(msg.Result, "... and") {
			itemCount = 30 // Max shown
		}

		return fmt.Sprintf("🔧 Tool: %s\n📁 Listed: %s\n   Items: %d entries shown",
			toolName, path, itemCount)

	case "execute_command":
		var cmdArgs struct {
			Command string `json:"command"`
		}
		json.Unmarshal([]byte(args), &cmdArgs)

		// Check if output was truncated
		truncated := strings.Contains(msg.Result, "[truncated]")
		status := "✓ Executed"
		if strings.Contains(msg.Result, "Command failed") {
			status = "✗ Failed"
		}

		info := fmt.Sprintf("🔧 Tool: %s\n💻 Command: %s\n   Status: %s",
			toolName, cmdArgs.Command, status)

		if truncated {
			info += " (output truncated)"
		}

		return info

	case "manage_plan":
		var planArgs struct {
			Action string `json:"action"`
			Title  string `json:"title"`
			ID     string `json:"id"`
		}
		json.Unmarshal([]byte(args), &planArgs)
		
		// Format the plan output nicely
		var display string
		switch planArgs.Action {
		case "add":
			display = fmt.Sprintf("📋 **Plan Update**\n✅ Added task: *%s*", planArgs.Title)
		case "update":
			display = fmt.Sprintf("📋 **Plan Update**\n📝 Updated task: *%s*", planArgs.ID)
		case "complete":
			display = fmt.Sprintf("📋 **Plan Update**\n✅ Completed task: *%s*", planArgs.ID)
		case "list", "summary":
			// Parse the result and format as nice markdown
			if strings.Contains(msg.Result, "No tasks") {
				display = "📋 **Current Plan**\n\n*No tasks in the plan yet*"
			} else {
				// Convert the plain text result to markdown
				lines := strings.Split(msg.Result, "\n")
				var mdLines []string
				mdLines = append(mdLines, "📋 **Current Plan**\n")
				
				for _, line := range lines {
					if strings.TrimSpace(line) == "" {
						continue
					}
					// Convert task lines to markdown bullets
					if strings.Contains(line, "task_") {
						// Parse task format: "task_1: Title (status: in_progress, priority: 1)"
						line = strings.ReplaceAll(line, "task_", "**Task ")
						line = strings.ReplaceAll(line, ":", ":**")
						line = strings.ReplaceAll(line, "(status:", "*(")
						line = strings.ReplaceAll(line, "priority:", "Priority")
						line = "- " + line + "*"
					} else if strings.HasPrefix(line, "  -") {
						// Subtasks
						line = "  " + line
					}
					mdLines = append(mdLines, line)
				}
				display = strings.Join(mdLines, "\n")
			}
		default:
			display = fmt.Sprintf("📋 **Plan Update**\n%s", msg.Result)
		}
		return display

	case "find_files":
		var findArgs struct {
			Pattern string `json:"pattern"`
			Path    string `json:"path"`
		}
		json.Unmarshal([]byte(args), &findArgs)

		path := findArgs.Path
		if path == "" || path == "." {
			path = "current directory"
		}

		// Count matches
		matchCount := strings.Count(msg.Result, "\n") + 1
		if strings.Contains(msg.Result, "No files found") {
			matchCount = 0
		}

		return fmt.Sprintf("🔧 Tool: %s\n🔍 Pattern: %s\n   Path: %s\n   Matches: %d files",
			toolName, findArgs.Pattern, path, matchCount)

	default:
		// Generic format for unknown tools
		return fmt.Sprintf("🔧 Tool: %s\n   Args: %s", toolName, args)
	}
}
