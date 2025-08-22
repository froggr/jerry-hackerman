# Sandbox Setup for Jerry

Jerry runs commands in a sandbox **by default** for security. Use `--no-sandbox` to disable.

## Platform Support

### Linux: Bubblewrap
Jerry includes an embedded bubblewrap binary for sandboxing on Linux systems. No installation required!

If you want to use your system's bubblewrap instead (optional):
```bash
# Ubuntu/Debian
sudo apt-get install bubblewrap

# Fedora/RHEL
sudo dnf install bubblewrap

# Arch
sudo pacman -S bubblewrap
```

### macOS: sandbox-exec
Jerry uses the built-in `sandbox-exec` tool on macOS. No installation needed - it's included with macOS.

### Windows/Other: Validation-only
On unsupported platforms, Jerry performs command validation without true isolation.

## How it Works

The sandbox (enabled by default):
1. Allows full read/write access to your current project directory
2. Provides read-only access to system binaries and libraries
3. Blocks access to sensitive areas like ~/.ssh, ~/.aws, ~/Documents
4. Isolates the process tree (can't see/affect other processes)
5. Maintains network access for package managers

## Security Model

- ✅ **Project Directory**: Full access to edit, create, delete files
- 👁️ **System Tools**: Read-only access to /usr/bin, /lib, etc.
- 🚫 **Blocked Areas**: No access to home directory (except project), SSH keys, credentials
- 🌐 **Network**: Allowed by default (for npm, pip, git, etc.)

## Usage

```bash
# Default - runs with sandbox
jerry

# Disable sandbox (not recommended)
jerry --no-sandbox

# Also controlled via environment variable
export JERRY_NO_SANDBOX=true
```

## Testing Sandbox

To verify sandbox is working:
```bash
# Should work - access project files
jerry
> execute_command {"command": "ls -la"}

# Should fail - access blocked area  
jerry
> execute_command {"command": "ls ~/.ssh"}
```