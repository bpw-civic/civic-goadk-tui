# civic-goadk-tui

A reference implementation demonstrating [Civic](https://civic.com)'s MCP hub integration with [Google's Agent Development Kit (ADK)](https://google.github.io/adk-docs/) in Go, presented through an interactive terminal UI.

This project shows how to connect an AI agent to Civic's MCP server for tool discovery and execution, using any OpenAI-compatible LLM provider (configured for [OpenRouter](https://openrouter.ai) by default).

## Features

- **Civic MCP Integration** — Connects to Civic via Streamable HTTP transport with Bearer token authentication. Automatically discovers and exposes all tools from your configured Civic profile.
- **Google ADK Go** — Uses the official ADK agent framework with its runner, session management, and MCP toolset integration.
- **OpenRouter LLM Backend** — Supports any OpenAI-compatible model via OpenRouter. Default: `anthropic/claude-sonnet-4`.
- **Interactive TUI** — Built with [Bubble Tea](https://github.com/charmbracelet/bubbletea) and [Lip Gloss](https://github.com/charmbracelet/lipgloss), featuring:
  - Streamed agent responses with real-time tool call visibility
  - Interleaved text and tool call rendering (matches actual execution order)
  - Markdown rendering via [Glamour](https://github.com/charmbracelet/glamour)
  - Session stats bar (message count, input/output tokens, average latency)
  - `/help <query>` shortcut for Civic's built-in help tool
  - Civic brand color palette

## Architecture

```
cmd/civic-agent/main.go       Entry point — wires TUI callbacks to agent, streams events
internal/
  agent/agent.go               ADK agent setup: OpenRouter LLM + Civic MCP toolset + runner
  config/config.go             Environment variable loading and validation
  tui/
    model.go                   Bubble Tea model — all UI logic, rendering, state management
    messages.go                Message types for TUI ↔ agent communication
    styles.go                  Lip Gloss styles using Civic brand palette
```

The TUI and agent layers are fully decoupled via callback functions (`SendFunc`, `ConnectFunc`). The agent streams events back to the TUI through `tea.Program.Send()`, enabling real-time updates as tool calls execute and responses arrive.

## Prerequisites

- [Go](https://go.dev/dl/) 1.24+
- A [Civic](https://civic.com) account with an active profile and bearer token
- An [OpenRouter](https://openrouter.ai) API key

## Setup

```bash
git clone https://github.com/bpw-civic/civic-goadk-tui.git
cd civic-goadk-tui
```

Copy the example environment file and fill in your credentials:

```bash
cp .env.example .env
```

```env
# Civic MCP endpoint (includes accountId and profile query params)
CIVIC_URL=https://nexus.civic.com/hub/mcp?accountId=YOUR_ACCOUNT&profile=YOUR_PROFILE

# Civic bearer token (time-limited, generate from civic.com dashboard)
CIVIC_TOKEN=your_civic_token_here

# OpenRouter
OPENROUTER_API_KEY=your_openrouter_api_key
OPENROUTER_MODEL=anthropic/claude-sonnet-4
```

## Usage

### Run directly

```bash
go run ./cmd/civic-agent
```

### Build and run as a binary

```bash
go build -o civic ./cmd/civic-agent
./civic
```

### Enable logging

```bash
./civic --log
# In another terminal:
tail -f civic-agent.log
```

### Keyboard shortcuts

| Shortcut | Action |
|---|---|
| `/help <query>` | Call Civic's built-in help tool |
| `/quit` or `/exit` | Exit the application |
| `PgUp` / `PgDn` | Scroll chat history |
| `Esc` or `Ctrl+C` | Exit the application |

## How It Works

1. **Startup** — The app connects to Civic's MCP server, performs the MCP handshake, and discovers available tools. A splash screen is shown during this process.

2. **Chat** — User messages are sent through the ADK runner, which manages the agent loop: the LLM reasons about the input, optionally calls Civic tools, processes results, and generates a response.

3. **Tool Calls** — When the agent invokes a Civic tool, the TUI displays the tool name and input parameters in a bordered card. Results appear in real-time as they complete. Multiple tool calls in a single turn are shown interleaved with the agent's text in execution order.

4. **Streaming** — Agent events are streamed to the TUI as they arrive from the ADK runner. Text appears incrementally, and tool call status updates live (running → complete).

## Dependencies

| Package | Purpose |
|---|---|
| [google.golang.org/adk](https://github.com/google/adk-go) | Google Agent Development Kit for Go |
| [github.com/achetronic/adk-utils-go](https://github.com/achetronic/adk-utils-go) | OpenAI-compatible LLM adapter for ADK |
| [github.com/modelcontextprotocol/go-sdk](https://github.com/modelcontextprotocol/go-sdk) | MCP protocol client |
| [github.com/charmbracelet/bubbletea](https://github.com/charmbracelet/bubbletea) | Terminal UI framework |
| [github.com/charmbracelet/lipgloss](https://github.com/charmbracelet/lipgloss) | Terminal styling |
| [github.com/charmbracelet/glamour](https://github.com/charmbracelet/glamour) | Markdown rendering |

## License

[MIT](LICENSE)
