// +build linux

package main

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	
	"github.com/landlock-lsm/go-landlock/landlock"
)

// LandlockSandbox implements sandboxing using Linux Landlock LSM
type LandlockSandbox struct {
	projectDir string
	restricted bool
}

// NewLandlockSandbox creates a new Landlock sandbox
func NewLandlockSandbox(projectDir string) *LandlockSandbox {
	absPath, _ := filepath.Abs(projectDir)
	return &LandlockSandbox{
		projectDir: absPath,
		restricted: false,
	}
}

// IsAvailable checks if Landlock is available
func (l *LandlockSandbox) IsAvailable() bool {
	// Check if Landlock is supported by checking if we can get the ABI version
	// IMPORTANT: Don't actually apply any restrictions here!
	// Just check if the kernel supports Landlock
	config := landlock.V3.BestEffort()
	// If config is nil or has no ruleset, Landlock is not available
	return config.String() != ""
}

// Name returns the sandbox name
func (l *LandlockSandbox) Name() string {
	return "Landlock (Linux Security Module)"
}

// SetupRestrictions applies Landlock restrictions to the current process
func (l *LandlockSandbox) SetupRestrictions() error {
	if l.restricted {
		return nil // Already restricted
	}
	
	// Use Landlock V3 which is more compatible
	config := landlock.V3.BestEffort()
	
	// Apply restrictions - use the exact same approach that worked in test
	err := config.RestrictPaths(
		landlock.RWDirs(l.projectDir),
		landlock.RODirs("/usr", "/bin", "/lib", "/lib64", "/etc"),
		landlock.RWDirs("/tmp"),
	)
	
	if err != nil {
		return fmt.Errorf("failed to apply Landlock restrictions: %w", err)
	}
	
	l.restricted = true
	return nil
}

// Execute runs a command (Landlock restrictions should already be applied)
func (l *LandlockSandbox) Execute(command string, args []string) (*exec.Cmd, error) {
	// Ensure restrictions are applied
	if err := l.SetupRestrictions(); err != nil {
		return nil, err
	}
	
	// Create the command - it will inherit our Landlock restrictions
	cmd := exec.Command(command, args...)
	
	// Set working directory
	cmd.Dir = l.projectDir
	
	// Set up environment
	cmd.Env = append(os.Environ(), 
		"PS1=🔒 landlock $ ",
		"SANDBOX=landlock",
	)
	
	return cmd, nil
}

// Cleanup performs cleanup
func (l *LandlockSandbox) Cleanup() error {
	// Landlock restrictions can't be removed once applied
	// They persist for the lifetime of the process
	return nil
}