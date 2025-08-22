// +build darwin

package main

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
)

// MacOSSandbox implements sandboxing using sandbox-exec on macOS
type MacOSSandbox struct {
	projectDir  string
	profilePath string
}

// NewMacOSSandbox creates a new macOS sandbox
func NewMacOSSandbox(projectDir string) *MacOSSandbox {
	absPath, _ := filepath.Abs(projectDir)
	return &MacOSSandbox{
		projectDir: absPath,
	}
}

// IsAvailable checks if sandbox-exec is available
func (m *MacOSSandbox) IsAvailable() bool {
	// sandbox-exec is available on all macOS systems
	_, err := exec.LookPath("sandbox-exec")
	if err != nil {
		return false
	}
	
	// Create sandbox profile
	profile := m.createProfile()
	tmpFile, err := os.CreateTemp("", "jerry-sandbox-*.sb")
	if err != nil {
		return false
	}
	defer os.Remove(tmpFile.Name())
	
	if err := os.WriteFile(tmpFile.Name(), []byte(profile), 0644); err != nil {
		return false
	}
	
	m.profilePath = tmpFile.Name()
	return true
}

// Name returns the sandbox name
func (m *MacOSSandbox) Name() string {
	return "sandbox-exec (macOS App Sandbox)"
}

// createProfile creates a sandbox profile for macOS
func (m *MacOSSandbox) createProfile() string {
	return fmt.Sprintf(`(version 1)
(deny default)

; Allow read access to system
(allow file-read*
    (subpath "/usr")
    (subpath "/System")
    (subpath "/Library")
    (subpath "/bin")
    (subpath "/sbin")
    (subpath "/private/etc")
    (subpath "/dev"))

; Allow write access to project directory
(allow file-read* file-write*
    (subpath "%s"))

; Allow write to temp directories
(allow file-read* file-write*
    (subpath "/private/tmp")
    (subpath "/private/var/tmp"))

; Allow network access
(allow network*)

; Allow process execution
(allow process-exec
    (subpath "/usr")
    (subpath "/bin")
    (subpath "/sbin")
    (subpath "%s"))

; Allow process fork
(allow process-fork)

; Allow sysctl read
(allow sysctl-read)

; Allow mach operations
(allow mach*)

; Allow IOKit
(allow iokit*)
`, m.projectDir, m.projectDir)
}

// Execute runs a command in the macOS sandbox
func (m *MacOSSandbox) Execute(command string, args []string) (*exec.Cmd, error) {
	// Create sandbox profile if not exists
	if m.profilePath == "" {
		profile := m.createProfile()
		tmpFile, err := os.CreateTemp("", "jerry-sandbox-*.sb")
		if err != nil {
			return nil, fmt.Errorf("failed to create sandbox profile: %v", err)
		}
		
		if err := os.WriteFile(tmpFile.Name(), []byte(profile), 0644); err != nil {
			return nil, fmt.Errorf("failed to write sandbox profile: %v", err)
		}
		
		m.profilePath = tmpFile.Name()
	}
	
	// Build sandbox-exec command
	sandboxArgs := []string{
		"-f", m.profilePath,
		command,
	}
	sandboxArgs = append(sandboxArgs, args...)
	
	cmd := exec.Command("sandbox-exec", sandboxArgs...)
	
	// Set working directory
	cmd.Dir = m.projectDir
	
	// Set up environment
	cmd.Env = append(os.Environ(),
		"PS1=🔒 sandbox $ ",
		"SANDBOX=macos",
	)
	
	// Inherit std streams
	cmd.Stdin = os.Stdin
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr
	
	return cmd, nil
}

// Cleanup removes temporary files
func (m *MacOSSandbox) Cleanup() error {
	if m.profilePath != "" {
		return os.Remove(m.profilePath)
	}
	return nil
}