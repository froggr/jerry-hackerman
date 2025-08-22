# Jerry - The Vibe-Coded Local LLM Coding Assistant 🤖

> **⚠️ EXPERIMENTAL PROJECT WARNING ⚠️**  
> This is a **vibe-coded** project built in a few one-shot attempts. It's designed specifically for **agentic coding with locally hosted models** (primarily Ollama). The architecture is intentionally simple and hacky. Use at your own risk!

## What is Jerry?

Jerry is a terminal-based (TUI) coding assistant that connects to local LLMs via Ollama or OpenAI-compatible APIs. It's designed for developers who want an AI pair programmer that runs entirely on their own hardware.

### Why "Vibe-Coded"?

This project was built stream-of-consciousness style without extensive planning or architecture design. It works, but it's not production-ready. Think of it as a functional prototype that somehow became useful.

## Features

- 🖥️ **Terminal UI** - Full TUI interface using Bubble Tea
- 🏠 **Local-First** - Designed for Ollama and local models
- 🔒 **Sandboxed Execution** - Commands run in bubblewrap/sandbox-exec isolation by default
- 🎯 **Multiple Modes**:
  - **Conversation Mode** - Chat without file modifications
  - **Hacker Mode** - Full access to read/write files and execute commands
  - **Plan Mode** - Strategic planning without immediate execution
- 🛡️ **Safety Modes**:
  - **Safe** - Requires permission for dangerous operations
  - **YOLO** - No confirmations needed (use with caution!)
- 📋 **Task Management** - Built-in todo list for tracking coding tasks
- 🔄 **Streaming Responses** - Real-time streaming from LLM

## Installation

```bash
# Clone the repo
git clone https://github.com/yourusername/jerry.git
cd jerry

# Build it
go build .

# Run it
./jerry
```

### Requirements

- Go 1.21+
- Ollama (for local models) or OpenAI API key
- Linux: bubblewrap (embedded, but system install recommended)
- macOS: Uses built-in sandbox-exec

## Quick Start

### With Ollama (Recommended)
```bash
# Start Ollama with your preferred model
ollama run llama3.2

# Run Jerry (defaults to Ollama)
./jerry
```

### With OpenAI
```bash
export OPENAI_API_KEY=your-key-here
./jerry --provider openai --model gpt-4
```

## Configuration

Jerry looks for `~/.jerry.json` for persistent configuration:

```json
{
  "provider": "ollama",
  "model": "llama3.2",
  "base_url": "http://localhost:11434",
  "api_key": "",
  "mode": "hacker",
  "safety_mode": "safe"
}
```

## Commands

### Mode Commands
- `/convo` - Switch to conversation mode (no file changes)
- `/hacker` - Switch to hacker mode (full access)
- `/plan` - Switch to planning mode

### Safety Commands
- `/safe` - Enable permission prompts
- `/yolo` - Disable all confirmations

### Utility Commands
- `/clear` - Clear the conversation
- `/save [filename]` - Export conversation to JSON
- `/debug` - Show token usage breakdown
- `/config` - View/modify configuration
- `/help` - Show all commands

## Sandbox Security

Jerry runs all commands in a sandbox by default:
- **Linux**: Uses bubblewrap for namespace isolation
- **macOS**: Uses sandbox-exec with custom profiles
- **Project Access**: Your current directory has full read/write
- **System Protection**: Home directory and system files are protected

Disable with `--no-sandbox` (not recommended).

## Architecture Notes

This is intentionally simple:
- Single binary with embedded dependencies
- No database, no complex state management
- Direct API calls to LLM providers
- Minimal abstractions

The codebase prioritizes:
1. **Hackability** - Easy to modify and extend
2. **Simplicity** - No over-engineering
3. **Local-first** - Works great with Ollama
4. **Speed** - Quick iterations for agentic coding

## Known Issues

- Token counting is approximate
- Some edge cases in diff application
- UI can flicker with very long responses
- Plan mode formatting could be better

## Why Use Jerry?

Jerry is for developers who:
- Run local LLMs and want a native TUI interface
- Prefer simple, hackable tools over complex frameworks
- Want sandboxed execution for AI-generated commands
- Like the idea of a "vibe-coded" assistant

## Contributing

This is a personal project, but PRs are welcome if you:
- Keep the vibe (simple and hacky)
- Don't add complex dependencies
- Test with local models

## License

MIT - Because why not?

## Disclaimer

This tool can read, write, and execute code on your system. While it has sandboxing and safety features, use it at your own risk. Always review AI-generated code before running it.

Remember: This was built in a few sessions without much planning. It works, but it's not enterprise software. It's a tool built by a developer, for developers, in the spirit of "let's see what happens."

---

*Built with ☕ and questionable architectural decisions*