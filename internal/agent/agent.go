package agent

import (
	"context"
	"fmt"
	"log"
	"net/http"

	"github.com/bpw-civic/civic-goadk-tui/internal/config"

	genaiopenai "github.com/achetronic/adk-utils-go/genai/openai"
	mcp "github.com/modelcontextprotocol/go-sdk/mcp"
	"google.golang.org/adk/agent/llmagent"
	"google.golang.org/adk/model"
	"google.golang.org/adk/runner"
	"google.golang.org/adk/session"
	"google.golang.org/adk/tool"
	"google.golang.org/adk/tool/mcptoolset"
)

// Agent wraps the ADK runner and session state for a single conversation.
type Agent struct {
	Runner    *runner.Runner
	SessionID string
	Config    *config.Config
	Model     model.LLM
	Toolset   tool.Toolset
	ToolList  []string // populated at connect time via raw MCP ListTools
}

// New creates and initialises the full agent stack:
//   - OpenRouter LLM via adk-utils-go
//   - Civic MCP toolset (Streamable HTTP + Bearer token)
//   - ADK LLM agent with the above wired in
//   - ADK runner with in-memory session service
// SetLogger configures the package-level logger. Call before New().
func SetLogger(l *log.Logger) { logger = l }

var logger *log.Logger

func logf(format string, args ...any) {
	if logger != nil {
		logger.Printf(format, args...)
	}
}

func New(ctx context.Context, cfg *config.Config) (*Agent, error) {
	// --- LLM (OpenRouter) ---
	llm := genaiopenai.New(genaiopenai.Config{
		APIKey:    cfg.OpenRouterAPIKey,
		BaseURL:   "https://openrouter.ai/api/v1",
		ModelName: cfg.OpenRouterModel,
	})

	// Build the HTTP client with Bearer auth for Civic.
	httpClient := &http.Client{
		Transport: &bearerTransport{
			token: cfg.CivicToken,
			base:  http.DefaultTransport,
		},
	}

	// --- Eager tool discovery via raw MCP client ---
	// We do this separately because the ADK mcptoolset's Tools() method
	// requires an agent.ReadonlyContext that's only available mid-invocation.
	logf("agent.New: creating MCP probe transport to %s", cfg.CivicURL)
	probeTransport := &mcp.StreamableClientTransport{
		Endpoint:            cfg.CivicURL,
		HTTPClient:          httpClient,
		DisableStandaloneSSE: true,
	}
	probeClient := mcp.NewClient(&mcp.Implementation{
		Name:    "civic-goadk-tui-probe",
		Version: "0.1.0",
	}, nil)
	logf("agent.New: calling probeClient.Connect...")
	probeSession, err := probeClient.Connect(ctx, probeTransport, nil)
	if err != nil {
		return nil, fmt.Errorf("mcp probe connect: %w", err)
	}
	logf("agent.New: probe connected, calling ListTools...")
	toolResult, err := probeSession.ListTools(ctx, nil)
	if err != nil {
		return nil, fmt.Errorf("mcp list tools: %w", err)
	}
	var toolNames []string
	for _, t := range toolResult.Tools {
		toolNames = append(toolNames, t.Name)
	}
	logf("agent.New: ListTools returned %d tools: %v", len(toolNames), toolNames)
	probeSession.Close()

	logf("agent.New: creating agent MCP toolset...")
	// --- Civic MCP toolset (for the agent) ---
	agentTransport := &mcp.StreamableClientTransport{
		Endpoint:            cfg.CivicURL,
		HTTPClient:          httpClient,
		DisableStandaloneSSE: true,
	}
	mcpTools, err := mcptoolset.New(mcptoolset.Config{
		Transport: agentTransport,
	})
	if err != nil {
		return nil, fmt.Errorf("mcp toolset: %w", err)
	}

	logf("agent.New: mcptoolset created, building ADK agent...")
	// --- ADK Agent ---
	root, err := llmagent.New(llmagent.Config{
		Name:        "civic_agent",
		Description: "Reference agent using Civic MCP tools via ADK Go.",
		Instruction: "You are a helpful assistant. Use the available tools when they can help answer the user's question.",
		Model:       llm,
		Toolsets:    []tool.Toolset{mcpTools},
	})
	if err != nil {
		return nil, fmt.Errorf("llm agent: %w", err)
	}

	logf("agent.New: ADK agent created, building runner...")
	// --- Runner ---
	sessionSvc := session.InMemoryService()
	r, err := runner.New(runner.Config{
		AppName:        "civic-goadk-tui",
		Agent:          root,
		SessionService: sessionSvc,
	})
	if err != nil {
		return nil, fmt.Errorf("runner: %w", err)
	}

	// Create initial session.
	resp, err := sessionSvc.Create(ctx, &session.CreateRequest{
		AppName: "civic-goadk-tui",
		UserID:  "default",
	})
	if err != nil {
		return nil, fmt.Errorf("session create: %w", err)
	}

	return &Agent{
		Runner:    r,
		SessionID: resp.Session.ID(),
		Config:    cfg,
		Model:     llm,
		Toolset:   mcpTools,
		ToolList:  toolNames,
	}, nil
}

// bearerTransport injects the Authorization header into every outbound request.
type bearerTransport struct {
	token string
	base  http.RoundTripper
}

func (t *bearerTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	req = req.Clone(req.Context())
	req.Header.Set("Authorization", "Bearer "+t.token)
	return t.base.RoundTrip(req)
}
