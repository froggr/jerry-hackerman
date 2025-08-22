// +build linux

package main

import (
	"fmt"
	"os"
	"os/exec"
)

// ExecuteToolInSandbox spawns a new sandboxed subprocess for each tool execution
func ExecuteToolInSandbox(toolName string, toolArgs string) (string, error) {
	if !isSandboxEnabled() {
		return "", fmt.Errorf("sandbox is disabled")
	}
	
	// Get current working directory to preserve it in subprocess
	cwd, err := os.Getwd()
	if err != nil {
		return "", fmt.Errorf("failed to get working directory: %v", err)
	}
	
	// Create command for sandbox worker subprocess
	cmd := exec.Command(os.Args[0], "--sandbox-worker")
	
	// IMPORTANT: Set working directory for subprocess
	cmd.Dir = cwd
	
	// Pass tool info via environment variables
	cmd.Env = append(os.Environ(),
		fmt.Sprintf("JERRY_TOOL_NAME=%s", toolName),
		fmt.Sprintf("JERRY_TOOL_ARGS=%s", toolArgs),
	)
	
	// Run and capture output
	output, err := cmd.CombinedOutput()
	if err != nil {
		// Check if the error is because the tool itself failed (which is ok)
		// vs the subprocess crashed (which is bad)
		if exitErr, ok := err.(*exec.ExitError); ok && exitErr.ExitCode() == 1 {
			// Tool execution failed but subprocess worked fine
			return string(output), nil
		}
		return "", fmt.Errorf("sandbox subprocess failed: %v\nOutput: %s", err, string(output))
	}
	
	return string(output), nil
}

// SandboxWorkerMode runs as a sandboxed subprocess to execute a single tool
func SandboxWorkerMode() {
	// Get tool info from environment
	toolName := os.Getenv("JERRY_TOOL_NAME")
	toolArgs := os.Getenv("JERRY_TOOL_ARGS")
	
	if toolName == "" {
		fmt.Fprint(os.Stderr, "Error: No tool specified for sandbox worker")
		os.Exit(2)
	}
	
	// Apply Landlock restrictions immediately
	cwd, err := os.Getwd()
	if err != nil {
		fmt.Fprintf(os.Stderr, "Error: Failed to get working directory: %v", err)
		os.Exit(2)
	}
	
	sandbox := NewLandlockSandbox(cwd)
	
	if sandbox.IsAvailable() {
		if err := sandbox.SetupRestrictions(); err != nil {
			fmt.Fprintf(os.Stderr, "Error: Failed to apply Landlock: %v", err)
			os.Exit(2)
		}
	}
	
	// Create tool executor and run the tool
	te := NewToolExecutor()
	tool := ToolCall{
		Name: toolName,
		Args: toolArgs,
	}
	
	// Execute and output result
	result := te.ExecuteTool(tool)
	fmt.Print(result)
	
	// Exit with code 0 for success, 1 for tool errors (but still successful execution)
	os.Exit(0)
}

// IsSandboxWorker checks if we're running as a sandbox worker subprocess
func IsSandboxWorker() bool {
	for _, arg := range os.Args[1:] {
		if arg == "--sandbox-worker" {
			return true
		}
	}
	return false
}