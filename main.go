package main

import (
	"fmt"
	"os"

	tea "github.com/charmbracelet/bubbletea"
)

func main() {
	// Check if we're running as a sandbox worker subprocess
	if IsSandboxWorker() {
		SandboxWorkerMode()
		return
	}
	
	// Normal Jerry startup - no Landlock applied to main process
	if isSandboxEnabled() {
		fmt.Println("🔒 Sandbox mode enabled - AI tools run in isolated subprocess")
		fmt.Println("   Project directory has full access")
		fmt.Println("   System areas are protected from AI tools")
		fmt.Println("   Use --no-sandbox to disable")
		fmt.Println()
	} else {
		fmt.Println("⚠️  Sandbox mode disabled - AI tools have full system access")
		fmt.Println()
	}

	// Load configuration
	config := loadConfig()
	config = parseCommandLineArgs(config)

	// Check environment variables
	if config.APIKey == "" {
		config.APIKey = os.Getenv("OPENAI_API_KEY")
	}

	// Create the Bubble Tea program  
	p := tea.NewProgram(
		newApp(config),
		tea.WithAltScreen(), // Use alt screen for cleaner UI
		tea.WithMouseCellMotion(), // Enable mouse tracking
		tea.WithMouseAllMotion(), // Enable mouse events for selection
	)

	// Run the program
	if _, err := p.Run(); err != nil {
		fmt.Printf("Error running Jerry: %v\n", err)
		os.Exit(1)
	}
}

// parseCommandLineArgs parses CLI arguments
func parseCommandLineArgs(config Config) Config {
	args := os.Args[1:]
	for i := 0; i < len(args); i++ {
		switch args[i] {
		case "--no-sandbox":
			// Skip, already handled
		case "--model", "-m":
			if i+1 < len(args) {
				config.Model = args[i+1]
				i++
			}
		case "--url", "-u":
			if i+1 < len(args) {
				config.BaseURL = args[i+1]
				i++
			}
		case "--provider", "-p":
			if i+1 < len(args) {
				switch args[i+1] {
				case "openai":
					config.Provider = ProviderOpenAI
					if config.BaseURL == "http://localhost:11434" {
						config.BaseURL = "https://api.openai.com"
					}
				case "ollama":
					config.Provider = ProviderOllama
				}
				i++
			}
		case "--key", "-k":
			if i+1 < len(args) {
				config.APIKey = args[i+1]
				i++
			}
		}
	}
	return config
}

// isSandboxEnabled checks if sandbox should be enabled (default true, --no-sandbox disables it)
func isSandboxEnabled() bool {
	for _, arg := range os.Args[1:] {
		if arg == "--no-sandbox" {
			return false
		}
	}
	// Also check environment variable
	if os.Getenv("JERRY_NO_SANDBOX") == "true" {
		return false
	}
	return true // Sandbox is enabled by default
}