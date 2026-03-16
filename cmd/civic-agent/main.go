package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"log"
	"os"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/joho/godotenv"
	adkagent "google.golang.org/adk/agent"
	"google.golang.org/genai"

	"github.com/bpw-civic/civic-goadk-tui/internal/agent"
	"github.com/bpw-civic/civic-goadk-tui/internal/config"
	"github.com/bpw-civic/civic-goadk-tui/internal/tui"
)

var (
	logger       *log.Logger
	currentAgent *agent.Agent
	program      *tea.Program
)

func main() {
	enableLog := flag.Bool("log", false, "enable logging to civic-agent.log")
	flag.Parse()

	if *enableLog {
		logFile, err := os.OpenFile("civic-agent.log", os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0644)
		if err != nil {
			fmt.Fprintf(os.Stderr, "log: %v\n", err)
			os.Exit(1)
		}
		defer logFile.Close()
		logger = log.New(logFile, "", log.LstdFlags|log.Lmicroseconds)
		logger.Println("starting civic-agent")
	} else {
		logger = log.New(io.Discard, "", 0)
	}

	// Load .env if present (no error if missing).
	_ = godotenv.Load()

	cfg, err := config.Load()
	if err != nil {
		fmt.Fprintf(os.Stderr, "config: %v\n", err)
		os.Exit(1)
	}
	logger.Printf("config loaded: civic_url=%s model=%s", cfg.CivicURL, cfg.OpenRouterModel)
	agent.SetLogger(logger)

	ctx := context.Background()

	// connect wires the TUI's ConnectFunc — called once on Init.
	connectFn := func() tea.Cmd {
		return func() tea.Msg {
			logger.Println("connect: starting agent.New...")
			ag, err := agent.New(ctx, cfg)
			if err != nil {
				logger.Printf("connect: error: %v", err)
				return tui.ConnectionErrorMsg{Err: err}
			}
			currentAgent = ag
			logger.Printf("connect: success, %d tools discovered: %v", len(ag.ToolList), ag.ToolList)
			return tui.ConnectedMsg{
				Endpoint:  cfg.CivicURL,
				ModelName: cfg.OpenRouterModel,
				Tools:     ag.ToolList,
			}
		}
	}

	// send streams events back to the TUI via program.Send() as they arrive.
	sendFn := func(content string) tea.Cmd {
		return func() tea.Msg {
			ag := currentAgent
			if ag == nil {
				logger.Println("send: not connected")
				return tui.AgentErrorMsg{Err: fmt.Errorf("not connected")}
			}
			logger.Printf("send: user message: %q", content)
			streamAgent(ctx, ag, content)
			return nil
		}
	}

	m := tui.New(sendFn, connectFn)
	program = tea.NewProgram(m, tea.WithAltScreen())
	if _, err := program.Run(); err != nil {
		fmt.Fprintf(os.Stderr, "tui: %v\n", err)
		os.Exit(1)
	}
	logger.Println("exiting")
}

// streamAgent iterates the ADK runner's event stream and pushes each event
// to the TUI in real-time via program.Send().
func streamAgent(ctx context.Context, ag *agent.Agent, userMessage string) {
	userContent := &genai.Content{
		Role: "user",
		Parts: []*genai.Part{
			{Text: userMessage},
		},
	}

	logger.Println("streamAgent: starting runner.Run...")
	startTime := time.Now()
	eventCount := 0
	var totalPrompt, totalCompletion, totalTokens int32

	for event, err := range ag.Runner.Run(ctx, "default", ag.SessionID, userContent, adkagent.RunConfig{}) {
		if err != nil {
			logger.Printf("streamAgent: error on event %d: %v", eventCount, err)
			program.Send(tui.AgentErrorMsg{Err: err})
			return
		}
		eventCount++
		if event == nil || event.Content == nil {
			continue
		}

		// Accumulate token usage from events.
		if event.UsageMetadata != nil {
			totalPrompt += event.UsageMetadata.PromptTokenCount
			totalCompletion += event.UsageMetadata.CandidatesTokenCount
			totalTokens += event.UsageMetadata.TotalTokenCount
		}

		logger.Printf("streamAgent: event %d: author=%q partial=%v turnComplete=%v parts=%d",
			eventCount, event.Author, event.Partial, event.TurnComplete, countParts(event.Content))

		for _, part := range event.Content.Parts {
			switch {
			case part.FunctionCall != nil:
				fc := part.FunctionCall
				input := formatArgs(fc.Args)
				logger.Printf("streamAgent: tool call: %s(%s)", fc.Name, truncate(input, 100))
				program.Send(tui.ToolCallStartMsg{
					Name:  fc.Name,
					Input: input,
				})

			case part.FunctionResponse != nil:
				fr := part.FunctionResponse
				result := formatArgs(fr.Response)
				logger.Printf("streamAgent: tool result: %s -> %s", fr.Name, truncate(result, 200))
				program.Send(tui.ToolCallResultMsg{
					Name:   fr.Name,
					Result: truncate(result, 500),
				})

			case part.Text != "":
				logger.Printf("streamAgent: text (partial=%v): %s", event.Partial, truncate(part.Text, 200))
				program.Send(tui.AgentResponseMsg{Content: part.Text, Done: false})
			}
		}
	}

	latency := time.Since(startTime)
	logger.Printf("streamAgent: done, %d events, %d tokens, %s", eventCount, totalTokens, latency)
	program.Send(tui.StatsUpdateMsg{
		PromptTokens:     totalPrompt,
		CompletionTokens: totalCompletion,
		TotalTokens:      totalTokens,
		Latency:          latency,
	})
	program.Send(tui.AgentResponseMsg{Done: true})
}

func countParts(c *genai.Content) int {
	if c == nil {
		return 0
	}
	return len(c.Parts)
}

func formatArgs(m map[string]any) string {
	if len(m) == 0 {
		return ""
	}
	b, err := json.Marshal(m)
	if err != nil {
		return fmt.Sprintf("%v", m)
	}
	return string(b)
}

func truncate(s string, n int) string {
	if len(s) <= n {
		return s
	}
	return s[:n] + "..."
}
