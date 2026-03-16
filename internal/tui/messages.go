package tui

import "time"

// Role identifies who sent a chat message.
type Role int

const (
	RoleUser Role = iota
	RoleAgent
	RoleSystem
)

// AgentPart is a single element in an agent message — either text or a tool
// call. Parts are stored in arrival order so the TUI renders them interleaved.
type AgentPart struct {
	Text     string    // non-empty for text parts
	ToolCall *ToolCall // non-nil for tool call parts
}

// ChatMessage is a single entry in the conversation history.
type ChatMessage struct {
	Role      Role
	Content   string      // used for User and System messages
	Parts     []AgentPart // used for Agent messages (ordered)
	Timestamp time.Time
}

// ToolCall represents an MCP tool invocation through Civic.
type ToolCall struct {
	Name   string
	Input  string
	Result string
	Error  string
	Done   bool
}

// --- Bubble Tea messages sent by the agent back-end ---

// ConnectedMsg indicates a successful connection to Civic.
type ConnectedMsg struct {
	Endpoint  string
	ModelName string
	Tools     []string
}

// ConnectionErrorMsg indicates the connection to Civic failed.
type ConnectionErrorMsg struct {
	Err error
}

// AgentResponseMsg carries (possibly streamed) text from the agent.
type AgentResponseMsg struct {
	Content string
	Done    bool
}

// ToolCallStartMsg indicates the agent is invoking an MCP tool.
type ToolCallStartMsg struct {
	Name  string
	Input string
}

// ToolCallResultMsg carries the result of a completed tool call.
type ToolCallResultMsg struct {
	Name   string
	Result string
	Error  string
}

// AgentErrorMsg indicates the agent encountered an error.
type AgentErrorMsg struct {
	Err error
}

// StatsUpdateMsg carries token usage and latency for the stats bar.
type StatsUpdateMsg struct {
	PromptTokens     int32
	CompletionTokens int32
	TotalTokens      int32
	Latency          time.Duration
}

// splashDoneMsg is sent after the splash hold timer expires.
type splashDoneMsg struct{}
