package main

import (
	"encoding/json"
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"io"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"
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
	// For backward compatibility - calls without app context
	return te.ExecuteToolWithApp(tool, nil)
}

// ExecuteToolWithApp executes a tool with app context for permissions
func (te *ToolExecutor) ExecuteToolWithApp(tool ToolCall, app *App) string {
	// Check if we should execute in sandbox (and we're not already in a sandbox worker)
	if isSandboxEnabled() && !IsSandboxWorker() {
		result, err := ExecuteToolInSandbox(tool.Name, tool.Args)
		if err != nil {
			// If sandbox execution fails, return error
			// This could be because Landlock isn't available or subprocess failed
			return fmt.Sprintf("Sandbox execution error: %v", err)
		}
		return result
	}
	
	// Normal execution path (either sandbox is disabled or we're already in sandbox worker)
	// Validate that we have arguments if the tool requires them
	if tool.Args == "" || tool.Args == "{}" {
		// Check if this tool requires arguments
		switch tool.Name {
		case "list_directory", "manage_plan":
			// These can work with empty/default args
			if tool.Args == "" {
				tool.Args = "{}"
			}
		default:
			// Most tools need arguments
			return fmt.Sprintf("Error: Tool '%s' called with empty arguments. Please provide required parameters.", tool.Name)
		}
	}
	
	// If running in sandbox, apply additional validation
	var sandbox *SandboxConfig
	if IsRunningInSandbox() {
		sandbox = DefaultSandbox()
		if err := sandbox.WrapToolExecution(tool.Name, tool.Args); err != nil {
			return fmt.Sprintf("Sandbox validation failed: %v", err)
		}
	}
	
	switch tool.Name {
	case "read_file":
		return te.readFile(tool.Args)
	case "write_file":
		if app != nil && te.requiresPermission("write_file", app) {
			if !te.requestPermissionFromUser(tool, app) {
				return "Permission denied for write_file"
			}
		}
		return te.writeFile(tool.Args)
	case "apply_diff":
		if app != nil && te.requiresPermission("apply_diff", app) {
			if !te.requestPermissionFromUser(tool, app) {
				return "Permission denied for apply_diff"
			}
		}
		return te.applyDiff(tool.Args)
	case "list_directory":
		return te.listDirectory(tool.Args)
	case "execute_command":
		if app != nil && te.requiresPermission("execute_command", app) {
			if !te.requestPermissionFromUser(tool, app) {
				return "Permission denied for execute_command"
			}
		}
		// Additional sandbox validation for commands
		if sandbox != nil {
			var cmdArgs struct {
				Command string `json:"command"`
			}
			if err := json.Unmarshal([]byte(tool.Args), &cmdArgs); err == nil {
				if err := sandbox.ValidateCommand(cmdArgs.Command); err != nil {
					return fmt.Sprintf("Command blocked: %v", err)
				}
			}
		}
		return te.executeCommand(tool.Args)
	case "find_files":
		return te.findFiles(tool.Args)
	case "fetch_url":
		if app != nil && te.requiresPermission("fetch_url", app) {
			if !te.requestPermissionFromUser(tool, app) {
				return "Permission denied for fetch_url"
			}
		}
		return te.fetchURLWithApp(tool.Args, app)
	case "manage_plan":
		return te.managePlan(tool.Args)
	default:
		return fmt.Sprintf("Unknown tool: %s", tool.Name)
	}
}

// fetchURLWithApp fetches URL with app context for permissions
func (te *ToolExecutor) fetchURLWithApp(argsJSON string, app *App) string {
	if app != nil {
		return te.fetchURL(argsJSON, app)
	}
	return te.fetchURLSimple(argsJSON)
}

// fetchURLSimple is a simplified version without permission checking
func (te *ToolExecutor) fetchURLSimple(argsJSON string) string {
	// For now, just do basic URL fetching
	var args struct {
		URL string `json:"url"`
	}
	if err := json.Unmarshal([]byte(argsJSON), &args); err != nil {
		return fmt.Sprintf("Error parsing arguments: %v", err)
	}
	
	resp, err := http.Get(args.URL)
	if err != nil {
		return fmt.Sprintf("Error fetching URL: %v", err)
	}
	defer resp.Body.Close()
	
	body, err := io.ReadAll(io.LimitReader(resp.Body, 10000))
	if err != nil {
		return fmt.Sprintf("Error reading response: %v", err)
	}
	
	return fmt.Sprintf("=== %s ===\nStatus: %s\n\n%s", args.URL, resp.Status, string(body))
}


func (te *ToolExecutor) writeFile(argsJSON string) string {
	var args struct {
		Path    string `json:"path"`
		Content string `json:"content"`
	}
	if err := json.Unmarshal([]byte(argsJSON), &args); err != nil {
		return fmt.Sprintf("Error parsing arguments: %v", err)
	}

	// Landlock restrictions are already applied at process level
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

	// Landlock restrictions are already applied at process level
	entries, err := os.ReadDir(path)
	if err != nil {
		return fmt.Sprintf("Error listing %s: %v", path, err)
	}

	var items []string
	for i, entry := range entries {
		if i >= 30 {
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

	// Execute command - Landlock restrictions are already applied at process level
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
		return fmt.Sprintf("Error parsing arguments: %v\nExpected format: {\"pattern\": \"*.go\", \"path\": \"./src\"}", err)
	}

	// Validate required parameter
	if args.Pattern == "" {
		return "Error: 'pattern' is required for find_files. Example: {\"pattern\": \"*.go\"}"
	}

	searchPath := args.Path
	if searchPath == "" {
		searchPath = "."
	}

	// Landlock restrictions are already applied at process level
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

// Enhanced tool functions for better context efficiency

// Permission checker for tools based on safety mode
func (te *ToolExecutor) requiresPermission(toolName string, app *App) bool {
	// In YOLO mode, everything runs without permission
	if app.safetyMode == SafetyYolo {
		return false
	}
	
	// In safe mode, these tools require permission
	dangerousTools := map[string]bool{
		"write_file":      true,
		"apply_diff":      true,
		"execute_command": true,
		"fetch_url":       true,
	}
	
	return dangerousTools[toolName]
}

// requestPermissionFromUser sends a permission request to the UI and waits for response
func (te *ToolExecutor) requestPermissionFromUser(tool ToolCall, app *App) bool {
	// In YOLO mode, always allow
	if app == nil || app.safetyMode == SafetyYolo {
		return true
	}
	
	// Parse the tool args to show preview
	var details string
	switch tool.Name {
	case "write_file", "apply_diff":
		var args struct {
			Path    string `json:"path"`
			Content string `json:"content,omitempty"`
			Diff    string `json:"diff,omitempty"`
		}
		json.Unmarshal([]byte(tool.Args), &args)
		if args.Diff != "" {
			// Show diff preview (first few lines)
			lines := strings.Split(args.Diff, "\n")
			preview := strings.Join(lines[:min(10, len(lines))], "\n")
			if len(lines) > 10 {
				preview += fmt.Sprintf("\n... and %d more lines", len(lines)-10)
			}
			details = fmt.Sprintf("File: %s\nDiff preview:\n%s", args.Path, preview)
		} else if args.Content != "" {
			// Show content preview
			preview := args.Content
			if len(preview) > 500 {
				preview = preview[:500] + "..."
			}
			details = fmt.Sprintf("File: %s\nContent preview:\n%s", args.Path, preview)
		}
	case "execute_command":
		var args struct {
			Command string `json:"command"`
		}
		json.Unmarshal([]byte(tool.Args), &args)
		details = fmt.Sprintf("Command: %s", args.Command)
	case "fetch_url":
		var args struct {
			URL string `json:"url"`
		}
		json.Unmarshal([]byte(tool.Args), &args)
		details = fmt.Sprintf("URL: %s", args.URL)
	}
	
	// Create permission request
	app.pendingPermission = &PermissionRequest{
		ToolName:    tool.Name,
		Description: fmt.Sprintf("Tool '%s' wants to perform an action", tool.Name),
		Details:     details,
	}
	
	// Show permission prompt in UI
	app.messagesMutex.Lock()
	app.messages = append(app.messages, Message{
		Role:    "system",
		Content: fmt.Sprintf("🔒 Permission Required: %s\n%s\n\nPress Y to approve, N to deny", tool.Name, details),
		UIOnly:  true,
	})
	app.messagesMutex.Unlock()
	app.updateViewportContent()
	
	// Wait for user response through the permission channel
	if app.permissionChan == nil {
		app.permissionChan = make(chan bool, 1)
	}
	
	// Wait for permission response
	approved := <-app.permissionChan
	
	// Clear the pending permission
	app.pendingPermission = nil
	
	return approved
}

// applyDiff applies a unified diff to a file
func (te *ToolExecutor) applyDiff(argsJSON string) string {
	var args struct {
		Path string `json:"path"`
		Diff string `json:"diff"`
	}
	if err := json.Unmarshal([]byte(argsJSON), &args); err != nil {
		return fmt.Sprintf("Error parsing arguments: %v", err)
	}

	// Landlock restrictions are already applied at process level
	// Read the original file
	content, err := os.ReadFile(args.Path)
	if err != nil {
		return fmt.Sprintf("Error reading %s: %v", args.Path, err)
	}

	lines := strings.Split(string(content), "\n")
	
	// Parse the diff
	diffLines := strings.Split(args.Diff, "\n")
	var result []string
	lineIndex := 0
	
	for _, diffLine := range diffLines {
		if strings.HasPrefix(diffLine, "@@") {
			// Parse the hunk header: @@ -45,4 +45,8 @@
			hunkPattern := regexp.MustCompile(`@@ -(\d+),?(\d*) \+(\d+),?(\d*) @@`)
			matches := hunkPattern.FindStringSubmatch(diffLine)
			if len(matches) > 0 {
				// Skip to the start line
				startLine, _ := strconv.Atoi(matches[1])
				for lineIndex < startLine-1 && lineIndex < len(lines) {
					result = append(result, lines[lineIndex])
					lineIndex++
				}
			}
			continue
		}
		
		if strings.HasPrefix(diffLine, "-") {
			// Skip this line from original
			lineIndex++
		} else if strings.HasPrefix(diffLine, "+") {
			// Add new line
			result = append(result, diffLine[1:])
		} else if strings.HasPrefix(diffLine, " ") || diffLine == "" {
			// Context line or empty - keep as is
			if lineIndex < len(lines) {
				result = append(result, lines[lineIndex])
				lineIndex++
			}
		}
	}
	
	// Add any remaining lines
	for lineIndex < len(lines) {
		result = append(result, lines[lineIndex])
		lineIndex++
	}
	
	// Write the result back
	newContent := strings.Join(result, "\n")
	if err := os.WriteFile(args.Path, []byte(newContent), 0644); err != nil {
		return fmt.Sprintf("Error writing %s: %v", args.Path, err)
	}
	
	return fmt.Sprintf("✓ Applied diff to %s", args.Path)
}

// readFile reads a file with line number formatting and function extraction support
func (te *ToolExecutor) readFile(argsJSON string) string {
	var args struct {
		Path      string `json:"path"`
		StartLine int    `json:"start_line,omitempty"`
		EndLine   int    `json:"end_line,omitempty"`
		Function  string `json:"function,omitempty"`  // Read a specific function
		MaxChars  int    `json:"max_chars,omitempty"`
		Full      bool   `json:"full,omitempty"`
	}
	if err := json.Unmarshal([]byte(argsJSON), &args); err != nil {
		return fmt.Sprintf("Error parsing arguments: %v", err)
	}

	// Landlock restrictions are already applied at process level
	content, err := os.ReadFile(args.Path)
	if err != nil {
		return fmt.Sprintf("Error reading %s: %v", args.Path, err)
	}

	lines := strings.Split(string(content), "\n")
	totalLines := len(lines)
	
	// Handle function reading for Go files
	if args.Function != "" && strings.HasSuffix(args.Path, ".go") {
		return te.readGoFunction(args.Path, args.Function, content)
	}
	
	// Handle full file request
	if args.Full {
		return te.formatLinesWithNumbers(lines, 1, totalLines, args.Path, totalLines)
	}
	
	// Handle line range
	startLine := args.StartLine
	endLine := args.EndLine
	
	if startLine <= 0 {
		startLine = 1
	}
	if endLine <= 0 || endLine > totalLines {
		endLine = min(startLine+50, totalLines) // Default to 50 lines if not specified
	}
	
	if startLine > totalLines {
		return fmt.Sprintf("Error: start_line %d exceeds file length (%d lines)", startLine, totalLines)
	}
	
	return te.formatLinesWithNumbers(lines, startLine, endLine, args.Path, totalLines)
}

// formatLinesWithNumbers formats lines with clean line numbers
func (te *ToolExecutor) formatLinesWithNumbers(lines []string, start, end int, path string, total int) string {
	var result strings.Builder
	
	// Header
	if start == 1 && end == total {
		result.WriteString(fmt.Sprintf("=== %s (%d lines) ===\n", path, total))
	} else {
		result.WriteString(fmt.Sprintf("=== %s (lines %d-%d of %d) ===\n", path, start, end, total))
	}
	
	// Calculate the width needed for line numbers
	numWidth := len(strconv.Itoa(end))
	
	// Format each line with numbers
	for i := start; i <= end && i <= len(lines); i++ {
		lineNum := fmt.Sprintf("%*d", numWidth, i)
		result.WriteString(fmt.Sprintf("%s: %s\n", lineNum, lines[i-1]))
	}
	
	return result.String()
}

// readGoFunction reads a specific Go function with line numbers
func (te *ToolExecutor) readGoFunction(path, funcName string, content []byte) string {
	// Parse the Go file
	fset := token.NewFileSet()
	node, err := parser.ParseFile(fset, path, content, parser.ParseComments)
	if err != nil {
		return fmt.Sprintf("Error parsing Go file: %v", err)
	}
	
	// Find the function
	var funcDecl *ast.FuncDecl
	ast.Inspect(node, func(n ast.Node) bool {
		if fn, ok := n.(*ast.FuncDecl); ok && fn.Name.Name == funcName {
			funcDecl = fn
			return false
		}
		return true
	})
	
	if funcDecl == nil {
		return fmt.Sprintf("Function '%s' not found in %s", funcName, path)
	}
	
	// Get line numbers
	startPos := fset.Position(funcDecl.Pos())
	endPos := fset.Position(funcDecl.End())
	
	lines := strings.Split(string(content), "\n")
	
	// Include function comments if present
	if funcDecl.Doc != nil {
		docStart := fset.Position(funcDecl.Doc.Pos())
		startPos = docStart
	}
	
	return te.formatLinesWithNumbers(lines, startPos.Line, endPos.Line, 
		fmt.Sprintf("%s -> %s()", path, funcName), len(lines))
}

// fetchURL fetches content from a URL
func (te *ToolExecutor) fetchURL(argsJSON string, app *App) string {
	var args struct {
		URL     string            `json:"url"`
		Headers map[string]string `json:"headers,omitempty"`
		Timeout int               `json:"timeout,omitempty"` // seconds
	}
	if err := json.Unmarshal([]byte(argsJSON), &args); err != nil {
		return fmt.Sprintf("Error parsing arguments: %v", err)
	}
	
	// Validate URL
	_, err := url.Parse(args.URL)
	if err != nil {
		return fmt.Sprintf("Invalid URL: %v", err)
	}
	
	// Permission check is handled by ExecuteToolWithApp
	
	// Create HTTP client with timeout
	timeout := 30 * time.Second
	if args.Timeout > 0 {
		timeout = time.Duration(args.Timeout) * time.Second
	}
	
	client := &http.Client{
		Timeout: timeout,
	}
	
	// Create request
	req, err := http.NewRequest("GET", args.URL, nil)
	if err != nil {
		return fmt.Sprintf("Error creating request: %v", err)
	}
	
	// Add headers
	req.Header.Set("User-Agent", "Jerry/1.0 (Hackerman Coding Assistant)")
	for key, value := range args.Headers {
		req.Header.Set(key, value)
	}
	
	// Execute request
	resp, err := client.Do(req)
	if err != nil {
		return fmt.Sprintf("Error fetching URL: %v", err)
	}
	defer resp.Body.Close()
	
	// Read response body (limit to 1MB to prevent memory issues)
	limitedReader := io.LimitReader(resp.Body, 1024*1024)
	body, err := io.ReadAll(limitedReader)
	if err != nil {
		return fmt.Sprintf("Error reading response: %v", err)
	}
	
	// Format response
	result := fmt.Sprintf("=== %s ===\n", args.URL)
	result += fmt.Sprintf("Status: %s\n", resp.Status)
	result += fmt.Sprintf("Content-Type: %s\n", resp.Header.Get("Content-Type"))
	result += fmt.Sprintf("Content-Length: %s\n\n", resp.Header.Get("Content-Length"))
	
	content := string(body)
	if len(content) > 10000 {
		content = content[:10000] + "\n\n...[truncated to 10KB]"
	}
	
	result += content
	
	return result
}

// Helper function
func min(a, b int) int {
	if a < b {
		return a
	}
	return b
}

