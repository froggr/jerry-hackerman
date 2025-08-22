package main

import (
	"encoding/json"
	"fmt"

	tea "github.com/charmbracelet/bubbletea"
)

// handleStreamChunk handles incoming stream chunks
func (a *App) handleStreamChunk(msg StreamChunkMsg) {
	// Handle tool calls separately
	if msg.IsToolCall {
		// Accumulate tool call data
		if msg.ToolCall != nil {
			toolCallID := msg.ToolCall.ID
			if toolCallID == "" && msg.ToolCall.Index != nil {
				toolCallID = fmt.Sprintf("call_%d", *msg.ToolCall.Index)
			}
			
			if existing, ok := a.pendingToolCalls[toolCallID]; ok {
				// Append to existing arguments
				existing.Function.Arguments += msg.ToolCall.Function.Arguments
			} else {
				// New tool call
				a.pendingToolCalls[toolCallID] = msg.ToolCall
			}
		}
		
		// Check if we have complete tool calls to execute
		for id, toolCall := range a.pendingToolCalls {
			if toolCall.Function.Arguments != "" && isValidJSON(toolCall.Function.Arguments) {
				// Execute the tool call
				go func(tc *OpenAIToolCall, tcID string) {
					toolCallChan <- ToolCallMsg{
						ToolCall:   tc,
						ToolCallID: tcID,
					}
				}(toolCall, id)
				
				// Remove from pending
				delete(a.pendingToolCalls, id)
			}
		}
		return
	}

	// Handle regular content chunks with sequence ordering
	if msg.Sequence >= 0 {
		// Store chunk in buffer
		a.chunkBuffer[msg.Sequence] = msg.Content
		
		// Process any buffered chunks in order
		for {
			content, exists := a.chunkBuffer[a.nextSequence]
			if !exists {
				break
			}
			delete(a.chunkBuffer, a.nextSequence)
			a.nextSequence++
			
			// Update or create assistant message
			a.messagesMutex.Lock()
			found := false
			for i := len(a.messages) - 1; i >= 0; i-- {
				if a.messages[i].Role == "assistant" && a.messages[i].Streaming {
					a.messages[i].Content += content
					found = true
					break
				}
			}
			if !found {
				a.messages = append(a.messages, Message{
					Role:      "assistant",
					Content:   content,
					Streaming: true,
				})
			}
			a.messagesMutex.Unlock()
			a.updateViewportContent()
		}
	}
}

// handleToolCall handles tool call requests
func (a *App) handleToolCall(msg ToolCallMsg) {
	// If this is the first tool call in a batch, initialize batch tracking
	if msg.BatchIndex == 0 {
		a.currentToolBatch = []ToolCallMsg{msg}
		a.toolBatchResults = make(map[string]ToolResultMsg)
		a.toolBatchExpected = msg.BatchSize
		
		// Add a UI message to show tool calls are starting
		a.messagesMutex.Lock()
		a.messages = append(a.messages, Message{
			Role:    "system",
			Content: fmt.Sprintf("🔧 Executing %d tool call(s)...", msg.BatchSize),
			UIOnly:  true,
		})
		a.messagesMutex.Unlock()
		a.updateViewportContent()
	} else {
		// Add to current batch
		a.currentToolBatch = append(a.currentToolBatch, msg)
	}
	
	// When we have all tool calls in the batch, add them to conversation
	if len(a.currentToolBatch) == a.toolBatchExpected {
		// Build the complete tool calls array
		var toolCalls []OpenAIToolCall
		for _, tc := range a.currentToolBatch {
			toolCalls = append(toolCalls, *tc.ToolCall)
		}
		
		// Add assistant message with all tool calls
		a.addToConversation(OpenAIMessage{
			Role:      "assistant",
			ToolCalls: toolCalls,
		})
	}

	// Execute the tool (with app context for permissions)
	executor := NewToolExecutor()
	result := executor.ExecuteToolWithApp(ToolCall{
		Name: msg.ToolCall.Function.Name,
		Args: msg.ToolCall.Function.Arguments,
	}, a)

	// Send result back through channel
	toolResultChan <- ToolResultMsg{
		ToolCall:   msg.ToolCall,
		ToolCallID: msg.ToolCallID,
		Result:     result,
	}
}

// sendToLLM sends a message to the LLM
func (a *App) sendToLLM(message string) tea.Cmd {
	// Get system prompt based on mode
	systemPrompt := a.getSystemPrompt()
	
	// Get conversation history
	history := a.getConversationHistory()
	
	// Use the StreamResponse method which takes mode as parameter
	return a.llmClient.StreamResponse(systemPrompt, history, a.currentMode)
}

// listenForToolCalls returns a command to listen for tool calls
func (a *App) listenForToolCalls() tea.Cmd {
	return func() tea.Msg {
		// Block and wait for tool calls
		toolCall := <-toolCallChan
		return toolCall
	}
}

// listenForToolResults returns a command to listen for tool results
func (a *App) listenForToolResults() tea.Cmd {
	return func() tea.Msg {
		// Block and wait for tool results
		result := <-toolResultChan
		return result
	}
}

// listenForStreamChunks returns a command to listen for stream chunks
func (a *App) listenForStreamChunks() tea.Cmd {
	return func() tea.Msg {
		chunk := <-streamChan
		if chunk.Done {
			return StreamCompleteMsg{Error: chunk.Error}
		}
		return chunk
	}
}

// isValidJSON checks if a string is valid JSON
func isValidJSON(s string) bool {
	var js json.RawMessage
	return json.Unmarshal([]byte(s), &js) == nil
}

// listenForContinueWithTools listens for signal to continue after tool results
func (a *App) listenForContinueWithTools() tea.Cmd {
	return func() tea.Msg {
		return <-continueWithToolsChan
	}
}

// sendToLLMAfterTools sends conversation back to LLM after tool results
func (a *App) sendToLLMAfterTools() tea.Cmd {
	// Get system prompt based on mode
	systemPrompt := a.getSystemPrompt()
	
	// Get conversation history (which now includes the tool results)
	history := a.getConversationHistory()
	
	// Use the StreamResponse method which returns a tea.Cmd
	return a.llmClient.StreamResponse(systemPrompt, history, a.currentMode)
}