package main

import (
	"fmt"
	"strings"

	"github.com/charmbracelet/lipgloss"
)

// SlashCommand represents a slash command for the typeahead menu
type SlashCommand struct {
	Name        string
	Description string
	Usage       string
	Category    string
}

// updateSlashMenu updates the slash menu state based on current input
func (a *App) updateSlashMenu() {
	input := a.input.Value()
	
	// Check if input starts with / and has content after it
	if strings.HasPrefix(input, "/") && len(input) > 1 {
		// Extract the filter (everything after /)
		a.slashMenuFilter = input[1:]
		filtered := a.getFilteredSlashCommands()
		
		if len(filtered) > 0 {
			a.showSlashMenu = true
			// Reset index if it's out of bounds
			if a.slashMenuIndex >= len(filtered) {
				a.slashMenuIndex = 0
			}
		} else {
			a.showSlashMenu = false
		}
	} else {
		a.showSlashMenu = false
		a.slashMenuFilter = ""
		a.slashMenuIndex = 0
	}
}

// getFilteredSlashCommands returns commands that match the current filter
func (a *App) getFilteredSlashCommands() []SlashCommand {
	if a.slashMenuFilter == "" {
		return a.slashMenuItems
	}
	
	var filtered []SlashCommand
	filterLower := strings.ToLower(a.slashMenuFilter)
	
	for _, cmd := range a.slashMenuItems {
		if strings.HasPrefix(strings.ToLower(cmd.Name), filterLower) {
			filtered = append(filtered, cmd)
		}
	}
	
	return filtered
}

// renderSlashMenu renders the HACKERMAN typeahead menu
func (a *App) renderSlashMenu() string {
	filtered := a.getFilteredSlashCommands()
	if len(filtered) == 0 {
		return ""
	}
	
	// Limit to first 8 commands to avoid too long menu
	maxItems := 8
	if len(filtered) > maxItems {
		filtered = filtered[:maxItems]
	}
	
	var menuItems []string
	menuItems = append(menuItems, "🔥 HACKERMAN Commands:")
	
	for i, cmd := range filtered {
		var itemStyle lipgloss.Style
		if i == a.slashMenuIndex {
			// Highlighted item
			itemStyle = lipgloss.NewStyle().
				Background(lipgloss.Color("#00FF41")).
				Foreground(lipgloss.Color("#000000")).
				Bold(true).
				Padding(0, 1)
		} else {
			// Normal item
			itemStyle = lipgloss.NewStyle().
				Foreground(lipgloss.Color("#00FF41")).
				Padding(0, 1)
		}
		
		// Format: command - description
		itemText := fmt.Sprintf("%-15s - %s", cmd.Usage, cmd.Description)
		menuItems = append(menuItems, itemStyle.Render(itemText))
	}
	
	// Show navigation help
	helpText := lipgloss.NewStyle().
		Foreground(lipgloss.Color("#666666")).
		Italic(true).
		Render("↑↓ navigate • TAB select • ESC cancel")
	menuItems = append(menuItems, helpText)
	
	// Create menu box
	menuContent := strings.Join(menuItems, "\n")
	menuBox := lipgloss.NewStyle().
		Border(lipgloss.RoundedBorder()).
		BorderForeground(lipgloss.Color("#00FF41")).
		Padding(1, 2).
		Background(lipgloss.Color("#111111")).
		Render(menuContent)
	
	return menuBox
}