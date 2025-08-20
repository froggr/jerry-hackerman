package main

import (
	"fmt"
	"os"

	tea "github.com/charmbracelet/bubbletea"
)

func main() {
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
		// Removed tea.WithAltScreen() to enable text selection
		tea.WithMouseCellMotion(),
		tea.WithMouseAllMotion(), // Enable text selection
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