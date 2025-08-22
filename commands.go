package main

import (
	"encoding/json"
	"fmt"
	"os"
	"strings"
	"time"
)

// handleCommand handles HACKERMAN slash commands
func (a *App) handleCommand(cmd string) {
	parts := strings.Fields(cmd[1:]) // Remove the '/'
	if len(parts) == 0 {
		return
	}

	switch strings.ToLower(parts[0]) {
	case "clear":
		// Clear messages and conversation
		a.messagesMutex.Lock()
		a.messages = []Message{}
		a.messagesMutex.Unlock()
		
		a.conversationMutex.Lock()
		a.conversation = []OpenAIMessage{}
		a.conversationMutex.Unlock()
		
		// Re-add welcome message
		a.addWelcomeMessage()

	case "debug":
		// Show conversation history with accurate token counts
		a.conversationMutex.Lock()
		var debugOutput strings.Builder
		debugOutput.WriteString("📊 **Conversation Analysis**\n\n")
		
		// Track tokens by type
		userTokens := 0
		assistantTokens := 0
		toolResultTokens := 0
		systemTokens := len(a.getSystemPrompt()) / 4
		
		debugOutput.WriteString("### Messages in Context:\n")
		for i, msg := range a.conversation {
			msgChars := len(msg.Content)
			msgTokens := msgChars / 4
			
			// Track by role
			switch msg.Role {
			case "user":
				userTokens += msgTokens
			case "assistant":
				assistantTokens += msgTokens
				// Add tokens for tool calls
				for _, tc := range msg.ToolCalls {
					tcTokens := (len(tc.Function.Name) + len(tc.Function.Arguments) + 50) / 4
					assistantTokens += tcTokens
				}
			case "tool":
				toolResultTokens += msgTokens
			}
			
			// Format output
			preview := msg.Content
			if len(preview) > 100 {
				preview = preview[:100] + "..."
			}
			
			roleEmoji := map[string]string{
				"user": "👤",
				"assistant": "🤖",
				"tool": "🔧",
				"system": "⚙️",
			}[msg.Role]
			
			debugOutput.WriteString(fmt.Sprintf("%d. %s **%s** (~%d tokens)", 
				i+1, roleEmoji, msg.Role, msgTokens))
			
			if msg.Role == "tool" && msg.ToolCallID != "" {
				debugOutput.WriteString(fmt.Sprintf(" [%s]", msg.ToolCallID))
			}
			if len(msg.ToolCalls) > 0 {
				debugOutput.WriteString(fmt.Sprintf(" [%d tool calls]", len(msg.ToolCalls)))
			}
			debugOutput.WriteString(fmt.Sprintf("\n   %s\n\n", preview))
		}
		a.conversationMutex.Unlock()
		
		debugOutput.WriteString("\n### Token Breakdown:\n")
		debugOutput.WriteString(fmt.Sprintf("- 👤 User messages: **~%d tokens**\n", userTokens))
		debugOutput.WriteString(fmt.Sprintf("- 🤖 Assistant messages: **~%d tokens**\n", assistantTokens))
		debugOutput.WriteString(fmt.Sprintf("- 🔧 Tool results: **~%d tokens** ⚠️\n", toolResultTokens))
		debugOutput.WriteString(fmt.Sprintf("- ⚙️ System prompt: **~%d tokens**\n", systemTokens))
		debugOutput.WriteString(fmt.Sprintf("\n**📈 Total Context: ~%d tokens**\n", 
			userTokens + assistantTokens + toolResultTokens + systemTokens))
		
		if toolResultTokens > (userTokens + assistantTokens) {
			debugOutput.WriteString("\n⚠️ **Warning:** Tool results are using more tokens than the actual conversation!\n")
			debugOutput.WriteString("Consider using more efficient tools or clearing old messages.\n")
		}
		
		a.messagesMutex.Lock()
		a.messages = append(a.messages, Message{
			Role:    "system",
			Content: debugOutput.String(),
			UIOnly:  true,
		})
		a.messagesMutex.Unlock()

	case "mode":
		if len(parts) < 2 {
			a.addSystemMessage("Usage: /mode <convo|plan|hack>")
			return
		}
		switch strings.ToLower(parts[1]) {
		case "convo":
			a.currentMode = ModeConvo
			a.addSystemMessage("🗨️ Switched to CONVERSATION mode")
		case "plan":
			a.currentMode = ModePlan
			a.addSystemMessage("📋 Switched to PLANNING mode")
		case "hack", "hacker":
			a.currentMode = ModeHacker
			a.addSystemMessage("💀 HACKER MODE ACTIVATED - All tools enabled!")
		default:
			a.addSystemMessage("❌ Unknown mode. Use: convo, plan, or hack")
		}

	case "save":
		// Save conversation to file for analysis
		timestamp := time.Now().Format("2006-01-02-15-04-05")
		filename := fmt.Sprintf("jerry-conversation-%s.json", timestamp)
		
		a.conversationMutex.Lock()
		data, err := json.MarshalIndent(a.conversation, "", "  ")
		a.conversationMutex.Unlock()
		
		if err != nil {
			a.addSystemMessage(fmt.Sprintf("❌ Failed to save: %v", err))
		} else {
			if err := os.WriteFile(filename, data, 0644); err != nil {
				a.addSystemMessage(fmt.Sprintf("❌ Failed to write: %v", err))
			} else {
				// Calculate size
				fileInfo, _ := os.Stat(filename)
				size := fileInfo.Size()
				sizeStr := fmt.Sprintf("%d bytes", size)
				if size > 1024*1024 {
					sizeStr = fmt.Sprintf("%.2f MB", float64(size)/(1024*1024))
				} else if size > 1024 {
					sizeStr = fmt.Sprintf("%.2f KB", float64(size)/1024)
				}
				
				a.addSystemMessage(fmt.Sprintf("✅ Conversation saved to: **%s** (%s)\nUse this file to analyze token usage offline.", filename, sizeStr))
			}
		}

	case "help":
		helpText := `🔥 HACKERMAN Commands:
/help - Show this help
/debug - Show token usage breakdown
/save - Save conversation to JSON file
/mode <convo|plan|hack> - Switch modes  
/config - Configuration management
/yolo - Enable YOLO mode (no safety)
/safe - Enable safe mode
/clear - Clear chat history

🔧 Config Commands:
/config show - Display current settings
/config provider <ollama|openai> - Set LLM provider
/config model <name> - Set model name
/config context <length> - Set max context tokens
/config save - Save config to file

⌨️  Keyboard:
TAB - Cycle through modes
CTRL+C - Exit
CTRL+ENTER - New line in input
ENTER - Send message`

		a.addSystemMessage(helpText)

	case "yolo":
		a.safetyMode = SafetyYolo
		a.addSystemMessage("🔥 YOLO MODE ACTIVATED - No safety checks!")

	case "safe":
		a.safetyMode = SafetyNormal
		a.addSystemMessage("🛡️ Safe mode enabled")

	case "config":
		a.handleConfigCommand(parts)

	default:
		a.addSystemMessage(fmt.Sprintf("❌ Unknown command: %s", parts[0]))
	}

	a.updateViewportContent()
}

// handleConfigCommand handles config subcommands
func (a *App) handleConfigCommand(parts []string) {
	if len(parts) < 2 {
		// Show config help
		helpText := `🔧 HACKERMAN Config Commands:
/config show - Display current configuration
/config provider <ollama|openai> - Set LLM provider
/config model <model_name> - Set model name  
/config url <base_url> - Set API base URL
/config key <api_key> - Set API key
/config context <length> - Set max context tokens
/config save - Save config to ~/.jerry.json

Examples:
/config provider openai
/config model gpt-4
/config context 32000
/config url https://api.openai.com`

		a.addSystemMessage(helpText)
		return
	}

	switch strings.ToLower(parts[1]) {
	case "show":
		// Display current config
		configText := fmt.Sprintf(`📋 Current Configuration:
Provider: %s
Model: %s
Base URL: %s
API Key: %s
Max Context: %d tokens

Mode: %s
Safety: %s`,
			a.config.Provider,
			a.config.Model,
			a.config.BaseURL,
			func() string {
				if a.config.APIKey == "" {
					return "(not set)"
				}
				if len(a.config.APIKey) > 8 {
					return a.config.APIKey[:4] + "..." + a.config.APIKey[len(a.config.APIKey)-4:]
				}
				return "***"
			}(),
			a.config.MaxContextTokens,
			a.currentMode,
			a.safetyMode,
		)

		a.addSystemMessage(configText)

	case "provider":
		if len(parts) < 3 {
			a.addConfigMessage("❌ Usage: /config provider <ollama|openai>")
			return
		}
		provider := strings.ToLower(parts[2])
		switch provider {
		case "ollama":
			a.config.Provider = ProviderOllama
			if a.config.BaseURL == "" || strings.Contains(a.config.BaseURL, "openai") {
				a.config.BaseURL = "http://localhost:11434"
			}
			a.addConfigMessage("✅ Provider set to Ollama")
		case "openai":
			a.config.Provider = ProviderOpenAI
			if a.config.BaseURL == "" || strings.Contains(a.config.BaseURL, "11434") {
				a.config.BaseURL = "https://api.openai.com"
			}
			a.addConfigMessage("✅ Provider set to OpenAI")
		default:
			a.addConfigMessage("❌ Unknown provider. Use 'ollama' or 'openai'")
		}

	case "model":
		if len(parts) < 3 {
			a.addConfigMessage("❌ Usage: /config model <model_name>")
			return
		}
		a.config.Model = parts[2]
		a.addConfigMessage(fmt.Sprintf("✅ Model set to %s", a.config.Model))

	case "url":
		if len(parts) < 3 {
			a.addConfigMessage("❌ Usage: /config url <base_url>")
			return
		}
		a.config.BaseURL = parts[2]
		a.addConfigMessage(fmt.Sprintf("✅ Base URL set to %s", a.config.BaseURL))

	case "key":
		if len(parts) < 3 {
			a.addConfigMessage("❌ Usage: /config key <api_key>")
			return
		}
		a.config.APIKey = parts[2]
		a.addConfigMessage("✅ API key updated")

	case "context":
		if len(parts) < 3 {
			a.addConfigMessage("❌ Usage: /config context <length>")
			return
		}
		contextLength := 0
		fmt.Sscanf(parts[2], "%d", &contextLength)
		if contextLength < 100 {
			a.addConfigMessage("❌ Context length must be at least 100")
			return
		}
		a.config.MaxContextTokens = contextLength
		a.addConfigMessage(fmt.Sprintf("✅ Max context set to %d tokens", contextLength))

	case "save":
		if err := saveConfig(a.config); err != nil {
			a.addConfigMessage(fmt.Sprintf("❌ Failed to save config: %v", err))
		} else {
			a.addConfigMessage("✅ Configuration saved to ~/.jerry.json")
		}

	default:
		a.addConfigMessage("❌ Unknown config command. Use /config for help")
	}

	// Update LLM client with new config
	a.llmClient = NewStreamingLLMClient(a.config.Provider, a.config.Model, a.config.BaseURL, a.config.APIKey)
	
	a.updateViewportContent()
}

// getSlashCommands returns all available slash commands for the typeahead menu
func getSlashCommands() []SlashCommand {
	return []SlashCommand{
		// Core commands
		{Name: "help", Description: "Show help and available commands", Usage: "/help", Category: "Core"},
		{Name: "clear", Description: "Clear chat history", Usage: "/clear", Category: "Core"},
		{Name: "debug", Description: "Show token usage breakdown", Usage: "/debug", Category: "Core"},
		{Name: "save", Description: "Save conversation to JSON file", Usage: "/save", Category: "Core"},
		
		// Mode commands
		{Name: "mode", Description: "Switch between conversation modes", Usage: "/mode <convo|plan|hack>", Category: "Mode"},
		{Name: "yolo", Description: "Enable YOLO mode (no safety)", Usage: "/yolo", Category: "Mode"},
		{Name: "safe", Description: "Enable safe mode", Usage: "/safe", Category: "Mode"},
		
		// Config commands
		{Name: "config", Description: "Configuration management", Usage: "/config <command>", Category: "Config"},
		{Name: "config show", Description: "Display current configuration", Usage: "/config show", Category: "Config"},
		{Name: "config provider", Description: "Set LLM provider", Usage: "/config provider <ollama|openai>", Category: "Config"},
		{Name: "config model", Description: "Set model name", Usage: "/config model <name>", Category: "Config"},
		{Name: "config url", Description: "Set API base URL", Usage: "/config url <url>", Category: "Config"},
		{Name: "config key", Description: "Set API key", Usage: "/config key <key>", Category: "Config"},
		{Name: "config context", Description: "Set max context tokens", Usage: "/config context <length>", Category: "Config"},
		{Name: "config save", Description: "Save configuration to file", Usage: "/config save", Category: "Config"},
	}
}

// addSystemMessage adds a system message to the UI
func (a *App) addSystemMessage(content string) {
	a.messagesMutex.Lock()
	a.messages = append(a.messages, Message{
		Role:    "system",
		Content: content,
		UIOnly:  true,
	})
	a.messagesMutex.Unlock()
}

// addConfigMessage adds a config message to UI
func (a *App) addConfigMessage(content string) {
	a.messagesMutex.Lock()
	a.messages = append(a.messages, Message{
		Role:    "system",
		Content: content,
		UIOnly:  true,
	})
	a.messagesMutex.Unlock()
}