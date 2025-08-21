package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"time"
)

type APIProvider string

const (
	ProviderOllama APIProvider = "ollama"
	ProviderOpenAI APIProvider = "openai"
)

type Config struct {
	Provider         APIProvider `json:"provider"`
	Model           string      `json:"model"`
	BaseURL         string      `json:"base_url"`
	APIKey          string      `json:"api_key"`
	MaxContextTokens int        `json:"max_context_tokens"`
}

type JerryMode string

const (
	ModeConvo    JerryMode = "convo"
	ModePlan     JerryMode = "plan"
	ModeHacker   JerryMode = "hacker"
	ModeApproval JerryMode = "approval"
)

type SafetyMode string

const (
	SafetyNormal SafetyMode = "normal"
	SafetyYolo   SafetyMode = "yolo"
)

type TodoItem struct {
	ID      int       `json:"id"`
	Text    string    `json:"text"`
	Done    bool      `json:"done"`
	Created time.Time `json:"created"`
}

type ToolCall struct {
	Name string `json:"name"`
	Args string `json:"args"`
}

type PendingAction struct {
	Type    string
	Tool    ToolCall
	Content string
	Path    string
	Diff    string
}

type TokenUsage struct {
	Input  int
	Output int
	Total  int
}

// OpenAI/Ollama API types
type OllamaRequest struct {
	Model    string          `json:"model"`
	Messages []OpenAIMessage `json:"messages,omitempty"`
	Tools    []OpenAITool    `json:"tools,omitempty"`
	Stream   bool            `json:"stream"`
}

type OllamaResponse struct {
	Message  OpenAIMessage `json:"message,omitempty"`
	Response string        `json:"response,omitempty"`
}

type OpenAIMessage struct {
	Role         string           `json:"role"`
	Content      string           `json:"content,omitempty"`
	ToolCalls    []OpenAIToolCall `json:"tool_calls,omitempty"`
	ToolCallID   string           `json:"tool_call_id,omitempty"`
}

type OpenAIToolCall struct {
	ID       string             `json:"id"`
	Type     string             `json:"type"`
	Function OpenAIFunctionCall `json:"function"`
	Index    *int               `json:"index,omitempty"` // For GLM models
}

type OpenAIFunctionCall struct {
	Name      string `json:"name"`
	Arguments string `json:"arguments"`
}

type OpenAITool struct {
	Type     string            `json:"type"`
	Function OpenAIFunctionDef `json:"function"`
}

type OpenAIFunctionDef struct {
	Name        string                 `json:"name"`
	Description string                 `json:"description"`
	Parameters  map[string]interface{} `json:"parameters"`
}

type OpenAIRequest struct {
	Model       string          `json:"model"`
	Messages    []OpenAIMessage `json:"messages"`
	Tools       []OpenAITool    `json:"tools,omitempty"`
	ToolChoice  string          `json:"tool_choice,omitempty"`
	MaxTokens   int             `json:"max_tokens,omitempty"`
	Temperature float64         `json:"temperature"`
	Stream      bool            `json:"stream,omitempty"`
}

type OpenAIResponse struct {
	Choices []struct {
		Message      OpenAIMessage `json:"message"`
		Delta        struct {
			Content   string           `json:"content,omitempty"`
			ToolCalls []OpenAIToolCall `json:"tool_calls,omitempty"`
		} `json:"delta,omitempty"`
		FinishReason *string `json:"finish_reason,omitempty"`
	} `json:"choices"`
	Usage struct {
		PromptTokens     int `json:"prompt_tokens"`
		CompletionTokens int `json:"completion_tokens"`
		TotalTokens      int `json:"total_tokens"`
	} `json:"usage"`
}

// Message type for tool execution
type ToolExecutionMsg struct {
	ToolName string
	Args     string
	Result   string
}

// Config management functions
func loadConfig() Config {
	homeDir, err := os.UserHomeDir()
	if err != nil {
		return getDefaultConfig()
	}

	configPath := filepath.Join(homeDir, ".jerry.json")
	data, err := os.ReadFile(configPath)
	if err != nil {
		return getDefaultConfig()
	}

	var config Config
	if err := json.Unmarshal(data, &config); err != nil {
		return getDefaultConfig()
	}

	return config
}

func saveConfig(config Config) error {
	homeDir, err := os.UserHomeDir()
	if err != nil {
		return err
	}

	configPath := filepath.Join(homeDir, ".jerry.json")
	data, err := json.MarshalIndent(config, "", "  ")
	if err != nil {
		return err
	}

	return os.WriteFile(configPath, data, 0600)
}

func getDefaultConfig() Config {
	return Config{
		Provider:         ProviderOllama,
		Model:           "llama3.2",
		BaseURL:         "http://localhost:11434",
		APIKey:          "",
		MaxContextTokens: 8000,
	}
}

func getAvailableTools() []OpenAITool {
	return getAllTools()
}

func getToolsForMode(mode JerryMode) []OpenAITool {
	switch mode {
	case ModeConvo:
		return getSafeTools()
	case ModePlan:
		return getSafeTools()
	case ModeHacker:
		return getAllTools()
	default:
		return getSafeTools()
	}
}

func getSafeTools() []OpenAITool {
	return []OpenAITool{
		{
			Type: "function",
			Function: OpenAIFunctionDef{
				Name:        "read_file",
				Description: "Read file contents with advanced options for line ranges, character limits, or full content",
				Parameters: map[string]interface{}{
					"type": "object",
					"properties": map[string]interface{}{
						"path": map[string]interface{}{
							"type":        "string",
							"description": "The file path to read",
						},
						"start_line": map[string]interface{}{
							"type":        "number",
							"description": "Starting line number (1-based, optional)",
						},
						"end_line": map[string]interface{}{
							"type":        "number", 
							"description": "Ending line number (1-based, optional)",
						},
						"max_chars": map[string]interface{}{
							"type":        "number",
							"description": "Maximum characters to return (optional, smart defaults apply)",
						},
						"full": map[string]interface{}{
							"type":        "boolean",
							"description": "Read entire file regardless of size (optional, default false)",
						},
					},
					"required": []string{"path"},
				},
			},
		},
		{
			Type: "function",
			Function: OpenAIFunctionDef{
				Name:        "list_directory",
				Description: "List files and directories in a path",
				Parameters: map[string]interface{}{
					"type": "object",
					"properties": map[string]interface{}{
						"path": map[string]interface{}{
							"type":        "string",
							"description": "The directory path to list",
						},
					},
					"required": []string{},
				},
			},
		},
		{
			Type: "function",
			Function: OpenAIFunctionDef{
				Name:        "find_files",
				Description: "Find files matching a pattern",
				Parameters: map[string]interface{}{
					"type": "object",
					"properties": map[string]interface{}{
						"pattern": map[string]interface{}{
							"type":        "string",
							"description": "The pattern to search for",
						},
						"path": map[string]interface{}{
							"type":        "string",
							"description": "The directory to search in",
						},
					},
					"required": []string{"pattern"},
				},
			},
		},
	}
}

func getAllTools() []OpenAITool {
	return []OpenAITool{
		{
			Type: "function",
			Function: OpenAIFunctionDef{
				Name:        "read_file",
				Description: "Read file contents with advanced options for line ranges, character limits, or full content",
				Parameters: map[string]interface{}{
					"type": "object",
					"properties": map[string]interface{}{
						"path": map[string]interface{}{
							"type":        "string",
							"description": "The file path to read",
						},
						"start_line": map[string]interface{}{
							"type":        "number",
							"description": "Starting line number (1-based, optional)",
						},
						"end_line": map[string]interface{}{
							"type":        "number", 
							"description": "Ending line number (1-based, optional)",
						},
						"max_chars": map[string]interface{}{
							"type":        "number",
							"description": "Maximum characters to return (optional, smart defaults apply)",
						},
						"full": map[string]interface{}{
							"type":        "boolean",
							"description": "Read entire file regardless of size (optional, default false)",
						},
					},
					"required": []string{"path"},
				},
			},
		},
		{
			Type: "function",
			Function: OpenAIFunctionDef{
				Name:        "write_file",
				Description: "Write content to a file",
				Parameters: map[string]interface{}{
					"type": "object",
					"properties": map[string]interface{}{
						"path": map[string]interface{}{
							"type":        "string",
							"description": "The file path to write to",
						},
						"content": map[string]interface{}{
							"type":        "string",
							"description": "The content to write to the file",
						},
					},
					"required": []string{"path", "content"},
				},
			},
		},
		{
			Type: "function",
			Function: OpenAIFunctionDef{
				Name:        "list_directory",
				Description: "List files and directories in a path",
				Parameters: map[string]interface{}{
					"type": "object",
					"properties": map[string]interface{}{
						"path": map[string]interface{}{
							"type":        "string",
							"description": "The directory path to list",
						},
					},
					"required": []string{},
				},
			},
		},
		{
			Type: "function",
			Function: OpenAIFunctionDef{
				Name:        "execute_command",
				Description: "Execute a shell command",
				Parameters: map[string]interface{}{
					"type": "object",
					"properties": map[string]interface{}{
						"command": map[string]interface{}{
							"type":        "string",
							"description": "The shell command to execute",
						},
					},
					"required": []string{"command"},
				},
			},
		},
		{
			Type: "function",
			Function: OpenAIFunctionDef{
				Name:        "find_files",
				Description: "Find files matching a pattern",
				Parameters: map[string]interface{}{
					"type": "object",
					"properties": map[string]interface{}{
						"pattern": map[string]interface{}{
							"type":        "string",
							"description": "The pattern to search for",
						},
						"path": map[string]interface{}{
							"type":        "string",
							"description": "The directory to search in",
						},
					},
					"required": []string{"pattern"},
				},
			},
		},
	}
}

func estimateTokens(text string) int {
	return len(text) / 4
}