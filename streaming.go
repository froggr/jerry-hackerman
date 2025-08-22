package main

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"

	tea "github.com/charmbracelet/bubbletea"
)

// Streaming message types
type StreamChunkMsg struct {
	Content    string
	Error      error
	Done       bool
	Sequence   int            // Add sequence number for ordering
	IsToolCall bool           // Indicates if this chunk contains a tool call
	ToolCall   *OpenAIToolCall // Tool call data if IsToolCall is true
}

type ToolCallMsg struct {
	ToolCall   *OpenAIToolCall
	ToolCallID string
	BatchSize  int  // Total number of tool calls in this batch
	BatchIndex int  // Index of this tool call in the batch (0-based)
}

type ToolResultMsg struct {
	ToolCall   *OpenAIToolCall
	ToolCallID string
	Result     string
}

type StreamCompleteMsg struct {
	Error error
}

type ContinueWithToolResultsMsg struct {
	// Signal to continue conversation after tool results
}

// Global channels for communication
var streamChan = make(chan StreamChunkMsg, 100)
var toolCallChan = make(chan ToolCallMsg, 10)
var toolResultChan = make(chan ToolResultMsg, 10)
var continueWithToolsChan = make(chan ContinueWithToolResultsMsg, 1)

// StreamingLLMClient handles streaming responses from LLM providers
type StreamingLLMClient struct {
	Provider APIProvider
	Model    string
	BaseURL  string
	APIKey   string
}

// NewStreamingLLMClient creates a new streaming LLM client
func NewStreamingLLMClient(provider APIProvider, model, baseURL, apiKey string) *StreamingLLMClient {
	return &StreamingLLMClient{
		Provider: provider,
		Model:    model,
		BaseURL:  baseURL,
		APIKey:   apiKey,
	}
}

// StreamResponse starts streaming a response from the LLM
func (c *StreamingLLMClient) StreamResponse(systemPrompt string, messages []OpenAIMessage, mode JerryMode) tea.Cmd {
	return func() tea.Msg {
		// Start streaming in background goroutine
		go c.streamInBackground(systemPrompt, messages, mode)
		
		// Return a nil message - the actual streaming will be handled by listenForStreamChunks
		return nil
	}
}

// streamInBackground handles the actual streaming in a separate goroutine
func (c *StreamingLLMClient) streamInBackground(systemPrompt string, messages []OpenAIMessage, mode JerryMode) {
	defer func() {
		// Send completion message
		streamChan <- StreamChunkMsg{Done: true}
	}()

	// Prepare messages with system prompt
	allMessages := []OpenAIMessage{}
	if systemPrompt != "" {
		allMessages = append(allMessages, OpenAIMessage{
			Role:    "system",
			Content: systemPrompt,
		})
	}
	allMessages = append(allMessages, messages...)

	// Create tool call accumulator for this request
	toolCallAccumulator := make(map[string]*OpenAIToolCall)

	switch c.Provider {
	case ProviderOpenAI:
		c.streamOpenAI(allMessages, mode, toolCallAccumulator)
	case ProviderOllama:
		c.streamOllama(allMessages, mode, toolCallAccumulator)
	default:
		streamChan <- StreamChunkMsg{
			Error: fmt.Errorf("unsupported provider: %s", c.Provider),
			Done:  true,
		}
	}
}

// streamOpenAI handles streaming from OpenAI-compatible APIs
func (c *StreamingLLMClient) streamOpenAI(messages []OpenAIMessage, mode JerryMode, toolCallAccumulator map[string]*OpenAIToolCall) {
	sequenceCounter := 0
	request := OpenAIRequest{
		Model:       c.Model,
		Messages:    messages,
		Stream:      true,
		Temperature: 0.7,
		MaxTokens:   2000,
	}

	// Add tools based on current mode
	request.Tools = getToolsForMode(mode)
	request.ToolChoice = "auto"

	jsonData, err := json.Marshal(request)
	if err != nil {
		streamChan <- StreamChunkMsg{Error: err, Done: true}
		return
	}

	req, err := http.NewRequestWithContext(context.Background(), "POST", c.BaseURL+"/v1/chat/completions", bytes.NewBuffer(jsonData))
	if err != nil {
		streamChan <- StreamChunkMsg{Error: err, Done: true}
		return
	}

	req.Header.Set("Content-Type", "application/json")
	if c.APIKey != "" {
		req.Header.Set("Authorization", "Bearer "+c.APIKey)
	}

	client := &http.Client{}
	resp, err := client.Do(req)
	if err != nil {
		streamChan <- StreamChunkMsg{
			Error: fmt.Errorf("HTTP request failed: %v", err),
			Done:  true,
		}
		return
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		streamChan <- StreamChunkMsg{
			Error: fmt.Errorf("HTTP %d: %s", resp.StatusCode, resp.Status),
			Done:  true,
		}
		return
	}

	// Read streaming response
	scanner := bufio.NewScanner(resp.Body)
	for scanner.Scan() {
		line := scanner.Text()
		
		if strings.HasPrefix(line, "data: ") {
			data := strings.TrimPrefix(line, "data: ")
			
			if data == "[DONE]" {
				break
			}

			var response OpenAIResponse
			if err := json.Unmarshal([]byte(data), &response); err != nil {
				continue // Skip malformed JSON
			}

			if len(response.Choices) > 0 {
				choice := response.Choices[0]
				delta := choice.Delta
				
				
				// Handle content
				if delta.Content != "" {
					streamChan <- StreamChunkMsg{
						Content:  delta.Content,
						Done:     false,
						Sequence: sequenceCounter,
					}
					sequenceCounter++
				}
				
				// Handle tool calls - accumulate chunks using proper key strategy
				if len(delta.ToolCalls) > 0 {
					for _, deltaToolCall := range delta.ToolCalls {
						// Create a key for accumulation - ALWAYS use index if available for consistency
						var key string
						if deltaToolCall.Index != nil {
							key = fmt.Sprintf("index_%d", *deltaToolCall.Index)
						} else if deltaToolCall.ID != "" {
							key = deltaToolCall.ID
						} else {
							// Fallback for models that don't provide either
							key = "temp_" + deltaToolCall.Function.Name
						}
						
						
						// Create or update tool call
						if toolCallAccumulator[key] == nil {
							// New tool call
							actualID := deltaToolCall.ID
							if actualID == "" {
								actualID = key // Use key as ID if none provided
							}
							toolCallAccumulator[key] = &OpenAIToolCall{
								ID:    actualID,
								Type:  deltaToolCall.Type,
								Index: deltaToolCall.Index,
								Function: OpenAIFunctionCall{
									Name:      deltaToolCall.Function.Name,
									Arguments: deltaToolCall.Function.Arguments,
								},
							}
						} else {
							// Accumulate data to existing tool call
							existing := toolCallAccumulator[key]
							if deltaToolCall.Function.Name != "" {
								existing.Function.Name = deltaToolCall.Function.Name
							}
							if deltaToolCall.Function.Arguments != "" {
								existing.Function.Arguments += deltaToolCall.Function.Arguments
							}
						}
					}
				}
				
				// Check if tool calls are complete (handle both "tool_calls" and "stop")
				if choice.FinishReason != nil && (*choice.FinishReason == "tool_calls" || *choice.FinishReason == "stop") {
					// Only execute if we have accumulated tool calls
					if len(toolCallAccumulator) > 0 {
						// First, collect all valid tool calls
						var toolCalls []OpenAIToolCall
						var invalidTools []string
						for _, toolCall := range toolCallAccumulator {
							// Validate tool call has both name AND arguments
							if toolCall.Function.Name != "" {
								if toolCall.Function.Arguments == "" || !isValidJSON(toolCall.Function.Arguments) {
									// Track invalid tool calls for error reporting
									invalidTools = append(invalidTools, fmt.Sprintf("%s (empty/invalid args)", toolCall.Function.Name))
								} else {
									toolCalls = append(toolCalls, *toolCall)
								}
							}
						}
						
						// Report invalid tools if any
						if len(invalidTools) > 0 {
							streamChan <- StreamChunkMsg{
								Content: fmt.Sprintf("\n⚠️ Warning: Skipped invalid tool calls: %s\n", strings.Join(invalidTools, ", ")),
								Done: false,
							}
						}
						
						// Only proceed if we have valid tool calls
						if len(toolCalls) > 0 {
							// Send a special message indicating stream is done with tool calls
							streamChan <- StreamChunkMsg{
								Done: true,
								IsToolCall: true,
							}
							
							// THEN send each tool call with batch information
							batchSize := len(toolCalls)
							for i, toolCall := range toolCalls {
								toolCallChan <- ToolCallMsg{
									ToolCall:   &toolCall,
									ToolCallID: toolCall.ID,
									BatchSize:  batchSize,
									BatchIndex: i,
								}
							}
						} else {
							// No valid tool calls, just complete the stream
							streamChan <- StreamChunkMsg{
								Done: true,
								IsToolCall: false,
							}
						}
						
						// Clear the accumulator for this request
						toolCallAccumulator = make(map[string]*OpenAIToolCall)
						
						// Return early since we've handled the completion
						return
					}
				}
			}
		}
	}

	if err := scanner.Err(); err != nil {
		streamChan <- StreamChunkMsg{Error: err, Done: true}
		return
	}

	// Tool calls are now executed when finish_reason is "tool_calls"
	// No need to execute them here again
}

// streamOllama handles streaming from Ollama
func (c *StreamingLLMClient) streamOllama(messages []OpenAIMessage, mode JerryMode, toolCallAccumulator map[string]*OpenAIToolCall) {
	request := OllamaRequest{
		Model:    c.Model,
		Messages: messages,
		Stream:   true,
		Tools:    getToolsForMode(mode),
	}

	jsonData, err := json.Marshal(request)
	if err != nil {
		streamChan <- StreamChunkMsg{Error: err, Done: true}
		return
	}

	req, err := http.NewRequestWithContext(context.Background(), "POST", c.BaseURL+"/api/chat", bytes.NewBuffer(jsonData))
	if err != nil {
		streamChan <- StreamChunkMsg{Error: err, Done: true}
		return
	}

	req.Header.Set("Content-Type", "application/json")

	client := &http.Client{}
	resp, err := client.Do(req)
	if err != nil {
		streamChan <- StreamChunkMsg{Error: err, Done: true}
		return
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		streamChan <- StreamChunkMsg{
			Error: fmt.Errorf("HTTP %d: %s", resp.StatusCode, resp.Status),
			Done:  true,
		}
		return
	}

	// Read streaming response
	scanner := bufio.NewScanner(resp.Body)
	for scanner.Scan() {
		line := scanner.Text()
		
		var response OllamaResponse
		if err := json.Unmarshal([]byte(line), &response); err != nil {
			continue // Skip malformed JSON
		}

		if response.Message.Content != "" {
			streamChan <- StreamChunkMsg{
				Content: response.Message.Content,
				Done:    false,
			}
		}
	}

	if err := scanner.Err(); err != nil {
		streamChan <- StreamChunkMsg{Error: err, Done: true}
	}
}