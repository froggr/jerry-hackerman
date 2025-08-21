package main

import (
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

// ToolExecutor handles execution of function calls
type ToolExecutor struct{}

// NewToolExecutor creates a new tool executor
func NewToolExecutor() *ToolExecutor {
	return &ToolExecutor{}
}

// ExecuteTools executes multiple tool calls and returns formatted results
func (te *ToolExecutor) ExecuteTools(toolCalls []ToolCall) string {
	var results []string
	for _, tool := range toolCalls {
		result := te.ExecuteTool(tool)
		results = append(results, tool.Name+": "+result)
	}
	return strings.Join(results, "\n")
}

// ExecuteTool executes a single tool call with JSON arguments
func (te *ToolExecutor) ExecuteTool(tool ToolCall) string {
	switch tool.Name {
	case "read_file":
		return te.readFile(tool.Args)
	case "write_file":
		return te.writeFile(tool.Args)
	case "list_directory":
		return te.listDirectory(tool.Args)
	case "execute_command":
		return te.executeCommand(tool.Args)
	case "find_files":
		return te.findFiles(tool.Args)
	default:
		return fmt.Sprintf("Unknown tool: %s", tool.Name)
	}
}

func (te *ToolExecutor) readFile(argsJSON string) string {
	var args struct {
		Path      string `json:"path"`
		StartLine int    `json:"start_line,omitempty"`
		EndLine   int    `json:"end_line,omitempty"`
		MaxChars  int    `json:"max_chars,omitempty"`
		Full      bool   `json:"full,omitempty"`
	}
	if err := json.Unmarshal([]byte(argsJSON), &args); err != nil {
		return fmt.Sprintf("Error parsing arguments: %v", err)
	}

	content, err := os.ReadFile(args.Path)
	if err != nil {
		return fmt.Sprintf("Error reading %s: %v", args.Path, err)
	}

	// Get file size for reporting
	fileSize := len(content)
	lines := strings.Split(string(content), "\n")
	totalLines := len(lines)

	// Handle full file request
	if args.Full {
		return fmt.Sprintf("=== %s ===\nFile size: %d bytes, %d lines\n\n%s", 
			args.Path, fileSize, totalLines, string(content))
	}

	// Handle line range requests
	if args.StartLine > 0 || args.EndLine > 0 {
		startLine := args.StartLine
		if startLine <= 0 {
			startLine = 1
		}
		endLine := args.EndLine
		if endLine <= 0 || endLine > totalLines {
			endLine = totalLines
		}

		if startLine > totalLines {
			return fmt.Sprintf("Error: start_line %d exceeds file length (%d lines)", startLine, totalLines)
		}

		// Extract line range (convert to 0-based indexing)
		startIdx := startLine - 1
		endIdx := endLine
		if endIdx > totalLines {
			endIdx = totalLines
		}

		selectedLines := lines[startIdx:endIdx]
		result := strings.Join(selectedLines, "\n")
		
		return fmt.Sprintf("=== %s (lines %d-%d of %d) ===\nFile size: %d bytes\n\n%s", 
			args.Path, startLine, endLine, totalLines, fileSize, result)
	}

	// Handle character limit (smart default based on file size)
	maxChars := args.MaxChars
	if maxChars <= 0 {
		// Smart defaults based on file size
		if fileSize <= 2048 {
			maxChars = fileSize // Show full content for small files
		} else if fileSize <= 10240 {
			maxChars = 8000 // Show most of medium files
		} else {
			maxChars = 5000 // Show substantial portion of large files
		}
	}

	result := string(content)
	if len(result) > maxChars {
		result = result[:maxChars] + fmt.Sprintf("\n\n...[truncated - showing %d of %d bytes, %d total lines]\n\nUse read_file with 'start_line'/'end_line' for specific sections or 'full':true for complete file", 
			maxChars, fileSize, totalLines)
	}

	return fmt.Sprintf("=== %s ===\nFile size: %d bytes, %d lines\n\n%s", 
		args.Path, fileSize, totalLines, result)
}

func (te *ToolExecutor) writeFile(argsJSON string) string {
	var args struct {
		Path    string `json:"path"`
		Content string `json:"content"`
	}
	if err := json.Unmarshal([]byte(argsJSON), &args); err != nil {
		return fmt.Sprintf("Error parsing arguments: %v", err)
	}

	// Create directory if needed
	dir := filepath.Dir(args.Path)
	if dir != "." {
		if err := os.MkdirAll(dir, 0755); err != nil {
			return fmt.Sprintf("Error creating directory %s: %v", dir, err)
		}
	}

	err := os.WriteFile(args.Path, []byte(args.Content), 0644)
	if err != nil {
		return fmt.Sprintf("Error writing %s: %v", args.Path, err)
	}
	return fmt.Sprintf("✓ Written to %s", args.Path)
}

func (te *ToolExecutor) listDirectory(argsJSON string) string {
	var args struct {
		Path string `json:"path"`
	}
	
	// Handle empty or malformed JSON - default to current directory
	if argsJSON == "" || argsJSON == "{}" {
		args.Path = "."
	} else {
		if err := json.Unmarshal([]byte(argsJSON), &args); err != nil {
			return fmt.Sprintf("Error parsing arguments: %v (JSON: '%s')", err, argsJSON)
		}
	}

	path := args.Path
	if path == "" {
		path = "."
	}

	entries, err := os.ReadDir(path)
	if err != nil {
		return fmt.Sprintf("Error listing %s: %v", path, err)
	}

	var items []string
	for i, entry := range entries {
		if i >= 30 { // Show more entries for HACKERMAN
			items = append(items, fmt.Sprintf("... and %d more items", len(entries)-i))
			break
		}
		
		if entry.IsDir() {
			items = append(items, "📁 "+entry.Name()+"/")
		} else {
			// Get file info for size
			size := ""
			if info, err := entry.Info(); err == nil {
				fileSize := info.Size()
				if fileSize < 1024 {
					size = fmt.Sprintf(" (%dB)", fileSize)
				} else if fileSize < 1024*1024 {
					size = fmt.Sprintf(" (%.1fKB)", float64(fileSize)/1024)
				} else if fileSize < 1024*1024*1024 {
					size = fmt.Sprintf(" (%.1fMB)", float64(fileSize)/(1024*1024))
				} else {
					size = fmt.Sprintf(" (%.1fGB)", float64(fileSize)/(1024*1024*1024))
				}
			}
			items = append(items, "📄 "+entry.Name()+size)
		}
	}

	if len(items) == 0 {
		return "Directory is empty"
	}

	return strings.Join(items, "\n")
}

func (te *ToolExecutor) executeCommand(argsJSON string) string {
	var args struct {
		Command string `json:"command"`
	}
	if err := json.Unmarshal([]byte(argsJSON), &args); err != nil {
		return fmt.Sprintf("Error parsing arguments: %v", err)
	}

	cmd := exec.Command("sh", "-c", args.Command)
	output, err := cmd.CombinedOutput()
	if err != nil {
		return fmt.Sprintf("Command failed: %v\nOutput: %s", err, string(output))
	}

	result := string(output)
	if len(result) > 1500 {
		result = result[:1500] + "...[truncated]"
	}

	if result == "" {
		return "Command executed successfully (no output)"
	}

	return result
}

func (te *ToolExecutor) findFiles(argsJSON string) string {
	var args struct {
		Pattern string `json:"pattern"`
		Path    string `json:"path"`
	}
	if err := json.Unmarshal([]byte(argsJSON), &args); err != nil {
		return fmt.Sprintf("Error parsing arguments: %v", err)
	}

	searchPath := args.Path
	if searchPath == "" {
		searchPath = "."
	}

	var matches []string
	err := filepath.WalkDir(searchPath, func(path string, d os.DirEntry, err error) error {
		if err != nil {
			return nil // Continue walking even if there's an error
		}

		// Skip hidden directories and files
		if strings.HasPrefix(d.Name(), ".") && path != searchPath {
			if d.IsDir() {
				return filepath.SkipDir
			}
			return nil
		}

		matched, _ := filepath.Match(args.Pattern, d.Name())
		if matched {
			if d.IsDir() {
				matches = append(matches, "📁 "+path+"/")
			} else {
				matches = append(matches, "📄 "+path)
			}
		}

		// Limit results
		if len(matches) >= 50 {
			return fmt.Errorf("too many matches")
		}

		return nil
	})

	if err != nil && err.Error() != "too many matches" {
		return fmt.Sprintf("Error searching: %v", err)
	}

	if len(matches) == 0 {
		return fmt.Sprintf("No files found matching pattern: %s", args.Pattern)
	}

	if len(matches) >= 50 {
		return strings.Join(matches[:50], "\n") + "\n... (showing first 50 matches)"
	}

	return strings.Join(matches, "\n")
}