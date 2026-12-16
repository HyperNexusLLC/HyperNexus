# Grok Build - SpaceXAI Coding Agent

VS Code integration for Grok Build, SpaceXAI's terminal-based AI coding agent.

## Features

- **Explain Code** - Get instant explanations for selected code
- **Fix Code** - Auto-fix issues with AI suggestions
- **Refactor Code** - Improve code quality and readability
- **Generate Tests** - Create comprehensive unit tests
- **Review Code** - Get code review feedback
- **Chat Panel** - Interactive chat with Grok
- **Run Tasks** - Execute complex coding tasks
- **Web Search** - Search the web for solutions
- **Headless Mode** - Run Grok in CI/CD pipelines

## Commands

| Command | Description |
|---------|-------------|
| `Grok: Open Terminal` | Open Grok TUI terminal |
| `Grok: Explain Code` | Explain selected code |
| `Grok: Fix Code` | Fix code issues |
| `Grok: Refactor Code` | Refactor selected code |
| `Grok: Generate Tests` | Generate unit tests |
| `Grok: Review Code` | Review code for issues |
| `Grok: Open Chat Panel` | Open interactive chat |
| `Grok: Run Task` | Run a coding task |
| `Grok: Search Web` | Search the web |
| `Grok: Run Headless` | Run headless mode |

## Configuration

| Setting | Default | Description |
|---------|---------|-------------|
| `grok.path` | `grok` | Path to grok binary |
| `grok.autoStart` | `false` | Auto-start on launch |
| `grok.defaultModel` | `grok-2` | Default model |
| `grok.enableMCP` | `true` | Enable MCP integration |
| `grok.mcpEndpoint` | `http://localhost:8080/mcp` | MCP server endpoint |
| `grok.enableWebSearch` | `true` | Enable web search |
| `grok.headlessTimeout` | `300` | Headless timeout (seconds) |

## Installation

1. Install Grok Build: `curl -fsSL https://x.ai/cli/install.sh | bash`
2. Install this extension from VS Code marketplace
3. Configure MCP endpoint in settings

## Requirements

- Grok Build binary installed
- HyperNexus MCP server running (optional)

## License

MIT
