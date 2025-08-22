package main

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"syscall"
)

// SandboxConfig defines sandbox restrictions
type SandboxConfig struct {
	// Paths
	AllowedPaths   []string // Whitelist of allowed paths
	RestrictedPaths []string // Blacklist of restricted paths
	WorkingDir     string   // Restrict to this directory
	
	// Commands
	AllowedCommands []string // Whitelist of allowed commands
	BlockedCommands []string // Dangerous commands to block
	
	// Resources
	MaxFileSize    int64 // Max file size in bytes
	MaxExecTime    int   // Max execution time in seconds
	MaxMemory      int64 // Max memory usage
	
	// Network
	AllowNetwork   bool
	AllowedHosts   []string
}

// DefaultSandbox returns a safe default configuration
func DefaultSandbox() *SandboxConfig {
	cwd, _ := os.Getwd()
	return &SandboxConfig{
		AllowedPaths: []string{
			cwd,
			"/tmp",
		},
		RestrictedPaths: []string{
			"/etc",
			"/sys",
			"/proc",
			"/boot",
			"/root",
			os.Getenv("HOME") + "/.ssh",
			os.Getenv("HOME") + "/.aws",
			os.Getenv("HOME") + "/.config",
		},
		WorkingDir: cwd,
		BlockedCommands: []string{
			"rm -rf /",
			"dd",
			"mkfs",
			"format",
			":(){ :|:& };:", // Fork bomb
			"sudo",
			"su",
			"chmod 777",
			"curl | sh",
			"wget | sh",
		},
		AllowedCommands: []string{
			"ls", "cat", "grep", "find", "echo",
			"go", "python", "node", "npm",
			"git", "make", "gcc",
		},
		MaxFileSize: 10 * 1024 * 1024, // 10MB
		MaxExecTime: 30,                // 30 seconds
		AllowNetwork: true,
	}
}

// ValidatePath checks if a path is allowed
func (s *SandboxConfig) ValidatePath(path string) error {
	absPath, err := filepath.Abs(path)
	if err != nil {
		return err
	}
	
	// Check restricted paths
	for _, restricted := range s.RestrictedPaths {
		if strings.HasPrefix(absPath, restricted) {
			return fmt.Errorf("🚫 Access denied: %s is in restricted area", path)
		}
	}
	
	// Check if in allowed paths
	allowed := false
	for _, allowedPath := range s.AllowedPaths {
		if strings.HasPrefix(absPath, allowedPath) {
			allowed = true
			break
		}
	}
	
	if !allowed {
		return fmt.Errorf("🚫 Access denied: %s is outside allowed workspace", path)
	}
	
	return nil
}

// ValidateCommand checks if a command is safe to execute
func (s *SandboxConfig) ValidateCommand(cmd string) error {
	cmdLower := strings.ToLower(cmd)
	
	// Check for dangerous patterns
	dangerous := []string{
		"rm -rf",
		"sudo",
		"su -",
		"chmod 777",
		"dd if=",
		"mkfs",
		"> /dev/",
		"fork()",
		":()",
	}
	
	for _, pattern := range dangerous {
		if strings.Contains(cmdLower, pattern) {
			return fmt.Errorf("🚫 Dangerous command blocked: contains '%s'", pattern)
		}
	}
	
	// Check blocked commands
	for _, blocked := range s.BlockedCommands {
		if strings.Contains(cmdLower, blocked) {
			return fmt.Errorf("🚫 Command blocked: %s", blocked)
		}
	}
	
	// Check pipes to shells
	if strings.Contains(cmd, "| sh") || strings.Contains(cmd, "| bash") {
		return fmt.Errorf("🚫 Piping to shell is blocked for safety")
	}
	
	return nil
}

// SetResourceLimits sets process resource limits (Linux only)
func (s *SandboxConfig) SetResourceLimits() error {
	// Set file size limit
	if s.MaxFileSize > 0 {
		limit := &syscall.Rlimit{
			Cur: uint64(s.MaxFileSize),
			Max: uint64(s.MaxFileSize),
		}
		if err := syscall.Setrlimit(syscall.RLIMIT_FSIZE, limit); err != nil {
			return fmt.Errorf("failed to set file size limit: %v", err)
		}
	}
	
	// Set CPU time limit
	if s.MaxExecTime > 0 {
		limit := &syscall.Rlimit{
			Cur: uint64(s.MaxExecTime),
			Max: uint64(s.MaxExecTime),
		}
		if err := syscall.Setrlimit(syscall.RLIMIT_CPU, limit); err != nil {
			return fmt.Errorf("failed to set CPU time limit: %v", err)
		}
	}
	
	return nil
}

// WrapToolExecution wraps tool execution with safety checks
func (s *SandboxConfig) WrapToolExecution(toolName string, args string) error {
	switch toolName {
	case "write_file", "apply_diff":
		// Extract path from args and validate
		var pathArgs struct {
			Path string `json:"path"`
		}
		if err := json.Unmarshal([]byte(args), &pathArgs); err == nil {
			if err := s.ValidatePath(pathArgs.Path); err != nil {
				return err
			}
		}
		
	case "execute_command":
		// Extract command and validate
		var cmdArgs struct {
			Command string `json:"command"`
		}
		if err := json.Unmarshal([]byte(args), &cmdArgs); err == nil {
			if err := s.ValidateCommand(cmdArgs.Command); err != nil {
				return err
			}
		}
		
	case "read_file":
		// Validate read path
		var readArgs struct {
			Path string `json:"path"`
		}
		if err := json.Unmarshal([]byte(args), &readArgs); err == nil {
			if err := s.ValidatePath(readArgs.Path); err != nil {
				return err
			}
		}
	}
	
	return nil
}

// IsRunningInSandbox detects if we're running inside a sandbox
func IsRunningInSandbox() bool {
	// Check if SANDBOX environment variable is set (set by our sandbox implementations)
	if os.Getenv("SANDBOX") != "" {
		return true
	}
	
	return false
}