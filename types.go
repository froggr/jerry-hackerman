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

// PermissionRequest represents a pending permission request
type PermissionRequest struct {
	ToolName    string
	Description string
	Details     string // Shows diff preview or URL to fetch
}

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
		MaxContextTokens: 8192, // Default context size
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
		{
			Type: "function",
			Function: OpenAIFunctionDef{
				Name:        "manage_plan",
				Description: "Manage todo list and track progress on tasks. Actions: add, update, complete, list, summary, remove, clear",
				Parameters: map[string]interface{}{
					"type": "object",
					"properties": map[string]interface{}{
						"action": map[string]interface{}{
							"type":        "string",
							"description": "Action to perform: add, update, complete, list, summary, remove, clear",
							"enum":        []string{"add", "update", "complete", "list", "summary", "remove", "clear"},
						},
						"id": map[string]interface{}{
							"type":        "string",
							"description": "Task ID (for update, complete, remove)",
						},
						"title": map[string]interface{}{
							"type":        "string",
							"description": "Task title (for add)",
						},
						"description": map[string]interface{}{
							"type":        "string",
							"description": "Task description (optional)",
						},
						"status": map[string]interface{}{
							"type":        "string",
							"description": "Task status: pending, in_progress, completed, blocked",
							"enum":        []string{"pending", "in_progress", "completed", "blocked"},
						},
						"priority": map[string]interface{}{
							"type":        "number",
							"description": "Priority 1-5 (1=highest, 5=lowest)",
						},
						"subtasks": map[string]interface{}{
							"type":        "array",
							"description": "List of subtasks",
							"items": map[string]interface{}{
								"type": "string",
							},
						},
					},
					"required": []string{"action"},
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
				Description: "Read file contents efficiently with line numbers. Supports line ranges, function extraction (Go), and full file reading",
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
						"function": map[string]interface{}{
							"type":        "string",
							"description": "Function name to extract (Go files only, optional)",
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
				Name:        "apply_diff",
				Description: "Apply a unified diff to a file. Much more efficient than write_file for small changes",
				Parameters: map[string]interface{}{
					"type": "object",
					"properties": map[string]interface{}{
						"path": map[string]interface{}{
							"type":        "string",
							"description": "The file path to apply diff to",
						},
						"diff": map[string]interface{}{
							"type":        "string",
							"description": "Unified diff format (e.g., '@@ -45,4 +45,8 @@\\n-old line\\n+new line')",
						},
					},
					"required": []string{"path", "diff"},
				},
			},
		},
		{
			Type: "function",
			Function: OpenAIFunctionDef{
				Name:        "write_file",
				Description: "Write content to a file (use for new files or complete rewrites)",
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
		{
			Type: "function",
			Function: OpenAIFunctionDef{
				Name:        "manage_plan",
				Description: "Manage todo list and track progress on tasks. Actions: add, update, complete, list, summary, remove, clear",
				Parameters: map[string]interface{}{
					"type": "object",
					"properties": map[string]interface{}{
						"action": map[string]interface{}{
							"type":        "string",
							"description": "Action to perform: add, update, complete, list, summary, remove, clear",
							"enum":        []string{"add", "update", "complete", "list", "summary", "remove", "clear"},
						},
						"id": map[string]interface{}{
							"type":        "string",
							"description": "Task ID (for update, complete, remove)",
						},
						"title": map[string]interface{}{
							"type":        "string",
							"description": "Task title (for add)",
						},
						"description": map[string]interface{}{
							"type":        "string",
							"description": "Task description (optional)",
						},
						"status": map[string]interface{}{
							"type":        "string",
							"description": "Task status: pending, in_progress, completed, blocked",
							"enum":        []string{"pending", "in_progress", "completed", "blocked"},
						},
						"priority": map[string]interface{}{
							"type":        "number",
							"description": "Priority 1-5 (1=highest, 5=lowest)",
						},
						"subtasks": map[string]interface{}{
							"type":        "array",
							"description": "List of subtasks",
							"items": map[string]interface{}{
								"type": "string",
							},
						},
					},
					"required": []string{"action"},
				},
			},
		},
		{
			Type: "function",
			Function: OpenAIFunctionDef{
				Name:        "fetch_url",
				Description: "Fetch content from a URL",
				Parameters: map[string]interface{}{
					"type": "object",
					"properties": map[string]interface{}{
						"url": map[string]interface{}{
							"type":        "string",
							"description": "The URL to fetch",
						},
						"headers": map[string]interface{}{
							"type":        "object",
							"description": "Optional HTTP headers to send",
							"additionalProperties": map[string]interface{}{
								"type": "string",
							},
						},
						"timeout": map[string]interface{}{
							"type":        "number",
							"description": "Timeout in seconds (optional, default 30)",
						},
					},
					"required": []string{"url"},
				},
			},
		},
	}
}

func estimateTokens(text string) int {
	return len(text) / 4
}