package tui

import (
	"fmt"
	"strings"
	"time"

	"github.com/charmbracelet/bubbles/spinner"
	"github.com/charmbracelet/bubbles/textinput"
	"github.com/charmbracelet/bubbles/viewport"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/glamour"
	"github.com/charmbracelet/glamour/styles"
	"github.com/charmbracelet/lipgloss"
)

type agentStatus int

const (
	statusIdle agentStatus = iota
	statusConnecting
	statusThinking
	statusToolCall
	statusError
)

type SendFunc func(content string) tea.Cmd
type ConnectFunc func() tea.Cmd

// sessionStats tracks cumulative stats for the stats bar.
type sessionStats struct {
	MessageCount     int
	PromptTokens     int32
	CompletionTokens int32
	TotalLatency     time.Duration
	TurnCount        int
}

type Model struct {
	messages []ChatMessage
	input    textinput.Model
	viewport viewport.Model
	spinner  spinner.Model
	styles   Styles
	mdRender *glamour.TermRenderer

	width  int
	height int
	ready  bool

	status     agentStatus
	toolName   string
	lastErr    string
	splashHold bool

	connected bool
	endpoint  string
	modelName string
	tools     []string

	pendingConnected *ConnectedMsg
	stats            sessionStats
	turnStart        time.Time

	send    SendFunc
	connect ConnectFunc
}

func New(send SendFunc, connect ConnectFunc) Model {
	ti := textinput.New()
	ti.Placeholder = "type a message... (/help <query> for Civic help)"
	ti.Focus()
	ti.CharLimit = 4096
	ti.Prompt = "› "
	ti.PromptStyle = lipgloss.NewStyle().Foreground(civicBlue)
	ti.TextStyle = lipgloss.NewStyle().Foreground(textPrimary)

	sp := spinner.New()
	sp.Spinner = spinner.Dot
	sp.Style = lipgloss.NewStyle().Foreground(civicBlue)

	return Model{
		input:   ti,
		spinner: sp,
		styles:  NewStyles(),
		status:  statusConnecting,
		send:    send,
		connect: connect,
	}
}

func (m Model) Init() tea.Cmd {
	cmds := []tea.Cmd{textinput.Blink, m.spinner.Tick}
	if m.connect != nil {
		cmds = append(cmds, m.connect())
	}
	return tea.Batch(cmds...)
}

func (m Model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	var cmds []tea.Cmd

	switch msg := msg.(type) {

	case tea.KeyMsg:
		if m.status == statusError {
			m.status = statusIdle
			m.lastErr = ""
		}

		switch msg.Type {
		case tea.KeyCtrlC, tea.KeyEsc:
			return m, tea.Quit
		case tea.KeyEnter:
			raw := strings.TrimSpace(m.input.Value())
			if raw == "" || m.status != statusIdle {
				return m, nil
			}

			// /quit and /exit shortcuts.
			if raw == "/quit" || raw == "/exit" {
				return m, tea.Quit
			}

			m.input.Reset()

			// /help shortcut — call Civic's built-in help tool.
			var content, display string
			if strings.HasPrefix(raw, "/help") {
				query := strings.TrimSpace(strings.TrimPrefix(raw, "/help"))
				if query == "" {
					query = "Tell me about available capabilities"
				}
				display = "[Help] " + query
				content = fmt.Sprintf("Use the help tool with the query: %q", query)
			} else {
				display = raw
				content = raw
			}

			m.messages = append(m.messages, ChatMessage{
				Role:      RoleUser,
				Content:   display,
				Timestamp: time.Now(),
			})
			m.stats.MessageCount++
			m.turnStart = time.Now()
			m.status = statusThinking
			m.refreshViewport()
			if m.send != nil {
				cmds = append(cmds, m.send(content))
			}
		case tea.KeyPgUp, tea.KeyPgDown:
			var cmd tea.Cmd
			m.viewport, cmd = m.viewport.Update(msg)
			cmds = append(cmds, cmd)
			return m, tea.Batch(cmds...)
		}

		if m.status == statusIdle {
			var cmd tea.Cmd
			m.input, cmd = m.input.Update(msg)
			cmds = append(cmds, cmd)
		}
		return m, tea.Batch(cmds...)

	case tea.WindowSizeMsg:
		m.width = msg.Width
		m.height = msg.Height

		headerH := 2
		statsH := 1
		statusH := 1
		inputH := 3 // border + input + border
		chrome := headerH + statsH + statusH + inputH
		vpH := max(1, m.height-chrome)

		if !m.ready {
			m.viewport = viewport.New(m.width, vpH)
			m.ready = true
		} else {
			m.viewport.Width = m.width
			m.viewport.Height = vpH
		}
		m.mdRender = newMarkdownRenderer(m.width)
		m.input.Width = max(1, m.width-4)
		m.input.SetValue("")
		m.refreshViewport()
		return m, nil

	case splashDoneMsg:
		m.splashHold = false
		if m.pendingConnected != nil {
			cm := m.pendingConnected
			m.pendingConnected = nil
			m.connected = true
			m.endpoint = cm.Endpoint
			m.modelName = cm.ModelName
			m.tools = cm.Tools
			m.status = statusIdle
			var toolInfo string
			if len(cm.Tools) > 0 {
				toolInfo = fmt.Sprintf("Connected to Civic. %d tool(s): %s",
					len(cm.Tools), strings.Join(cm.Tools, ", "))
			} else {
				toolInfo = "Connected to Civic."
			}
			m.appendSystem(toolInfo)
		}

	case ConnectedMsg:
		m.splashHold = true
		m.pendingConnected = &msg
		cmds = append(cmds, tea.Tick(2500*time.Millisecond, func(time.Time) tea.Msg {
			return splashDoneMsg{}
		}))

	case ConnectionErrorMsg:
		m.splashHold = false
		m.status = statusError
		m.lastErr = msg.Err.Error()
		m.appendSystem(fmt.Sprintf("Connection failed: %v", msg.Err))

	case AgentResponseMsg:
		if msg.Content != "" {
			m.appendAgentText(msg.Content)
		}
		if msg.Done {
			m.status = statusIdle
			m.stats.MessageCount++
			m.refreshViewport()
		}

	case ToolCallStartMsg:
		m.status = statusToolCall
		m.toolName = msg.Name
		m.appendToolStart(msg.Name, msg.Input)

	case ToolCallResultMsg:
		m.status = statusThinking
		m.toolName = ""
		m.updateToolResult(msg.Name, msg.Result, msg.Error)

	case StatsUpdateMsg:
		m.stats.PromptTokens += msg.PromptTokens
		m.stats.CompletionTokens += msg.CompletionTokens
		m.stats.TotalLatency += msg.Latency
		m.stats.TurnCount++

	case AgentErrorMsg:
		m.status = statusError
		m.lastErr = msg.Err.Error()
		m.appendSystem(fmt.Sprintf("Error: %v", msg.Err))

	case spinner.TickMsg:
		var cmd tea.Cmd
		m.spinner, cmd = m.spinner.Update(msg)
		cmds = append(cmds, cmd)
	}

	var cmd tea.Cmd
	m.viewport, cmd = m.viewport.Update(msg)
	cmds = append(cmds, cmd)

	return m, tea.Batch(cmds...)
}

// --- Message helpers ---

func (m *Model) appendSystem(text string) {
	m.messages = append(m.messages, ChatMessage{
		Role: RoleSystem, Content: text, Timestamp: time.Now(),
	})
	m.refreshViewport()
}

func (m *Model) appendAgentText(text string) {
	n := len(m.messages)
	if n > 0 && m.messages[n-1].Role == RoleAgent {
		msg := &m.messages[n-1]
		if len(msg.Parts) > 0 && msg.Parts[len(msg.Parts)-1].ToolCall == nil {
			msg.Parts[len(msg.Parts)-1].Text += text
		} else {
			msg.Parts = append(msg.Parts, AgentPart{Text: text})
		}
	} else {
		m.messages = append(m.messages, ChatMessage{
			Role:      RoleAgent,
			Parts:     []AgentPart{{Text: text}},
			Timestamp: time.Now(),
		})
	}
	m.refreshViewport()
}

func (m *Model) appendToolStart(name, input string) {
	tc := &ToolCall{Name: name, Input: input}
	n := len(m.messages)
	if n > 0 && m.messages[n-1].Role == RoleAgent {
		m.messages[n-1].Parts = append(m.messages[n-1].Parts, AgentPart{ToolCall: tc})
	} else {
		m.messages = append(m.messages, ChatMessage{
			Role:      RoleAgent,
			Parts:     []AgentPart{{ToolCall: tc}},
			Timestamp: time.Now(),
		})
	}
	m.refreshViewport()
}

func (m *Model) updateToolResult(name, result, errStr string) {
	for i := len(m.messages) - 1; i >= 0; i-- {
		for j := range m.messages[i].Parts {
			tc := m.messages[i].Parts[j].ToolCall
			if tc != nil && tc.Name == name && !tc.Done {
				tc.Result = result
				tc.Error = errStr
				tc.Done = true
				m.refreshViewport()
				return
			}
		}
	}
}

func (m *Model) refreshViewport() {
	if !m.ready {
		return
	}
	m.viewport.SetContent(m.renderChat())
	m.viewport.GotoBottom()
}

// -------------------------------------------------------------------------
// View
// -------------------------------------------------------------------------

const splashArt = `  .g8"""bgd ` + "`" + `7MMF'` + "`" + `7MMF'   ` + "`" + `7MF'` + "`" + `7MMF'  .g8"""bgd
.dP'     ` + "`" + `M   MM    ` + "`" + `MA     ,V    MM  .dP'     ` + "`" + `M
dM'       ` + "`" + `   MM     VM:   ,V     MM  dM'       ` + "`" + `
MM            MM      MM.  M'     MM  MM
MM.           MM      ` + "`" + `MM A'      MM  MM.
` + "`" + `Mb.     ,'   MM       :MM;       MM  ` + "`" + `Mb.     ,'
  ` + "`" + `"bmmmd'  .JMML.      VF      .JMML.  ` + "`" + `"bmmmd'`

const (
	splashWidth  = 55
	splashHeight = 12
)

func (m Model) View() string {
	if !m.ready {
		if m.status == statusConnecting {
			return "\n  Loading Civic..."
		}
		return "\n  Initializing..."
	}

	if (m.status == statusConnecting || m.splashHold) && m.width >= splashWidth && m.height >= splashHeight {
		return m.viewSplash()
	}
	if m.status == statusConnecting || m.splashHold {
		return "\n  Loading Civic..."
	}

	return lipgloss.JoinVertical(lipgloss.Left,
		m.viewHeader(),
		m.viewport.View(),
		m.viewStatus(),
		m.viewStats(),
		m.viewInput(),
	)
}

func (m Model) viewSplash() string {
	art := m.styles.Splash.Render(splashArt)
	sub := lipgloss.NewStyle().
		Foreground(textSecondary).
		Render(m.spinner.View() + " loading Civic...")

	block := lipgloss.JoinVertical(lipgloss.Center, art, "", sub)

	return lipgloss.Place(m.width, m.height,
		lipgloss.Center, lipgloss.Center,
		block,
	)
}

func (m Model) viewHeader() string {
	title := m.styles.HeaderTitle.Render("◆ CIVIC")

	var right string
	if m.connected {
		dot := m.styles.HeaderDot.Render("●")
		info := m.styles.HeaderInfo.Render(m.modelName)
		right = dot + " " + info
	} else if m.status == statusError {
		dot := lipgloss.NewStyle().Foreground(danger).Render("✗")
		right = dot + " " + m.styles.HeaderInfo.Render("error")
	} else {
		dot := lipgloss.NewStyle().Foreground(warning).Render("○")
		right = dot + " " + m.styles.HeaderInfo.Render("connecting...")
	}

	gap := strings.Repeat(" ", max(0, m.width-lipgloss.Width(title)-lipgloss.Width(right)-4))
	return m.styles.HeaderBar.Width(m.width).Render(title + gap + right)
}

func (m Model) renderChat() string {
	if len(m.messages) == 0 {
		return lipgloss.NewStyle().
			Foreground(textMuted).
			Padding(1, 2).
			Render("No messages yet. Type a message to begin.")
	}

	var sb strings.Builder
	for _, msg := range m.messages {
		sb.WriteString(m.renderMessage(msg))
		sb.WriteString("\n")
	}
	return sb.String()
}

// formatTimestamp renders a timestamp in NA style: M/D/YY @ h:mm PM
func formatTimestamp(t time.Time) string {
	return t.Format("1/2/06 @ 3:04 PM")
}

func (m Model) renderMessage(msg ChatMessage) string {
	pad := lipgloss.NewStyle().PaddingLeft(2).PaddingRight(2)
	ts := formatTimestamp(msg.Timestamp)
	sep := m.styles.RoleSep.Width(m.width).Render(strings.Repeat("─", m.width))

	var sb strings.Builder

	switch msg.Role {
	case RoleUser:
		// Inverted bar: bright bg, dark text.
		bar := m.styles.UserBar.Width(m.width).Render(
			"You" + m.barGap("You", ts, m.styles.UserBar) + ts)
		sb.WriteString(bar)
		sb.WriteString("\n")
		sb.WriteString(pad.Render(m.styles.Body.Render(msg.Content)))
		sb.WriteString("\n")
		sb.WriteString(sep)

	case RoleAgent:
		bar := m.styles.AgentBar.Width(m.width).Render(
			"Agent" + m.barGap("Agent", ts, m.styles.AgentBar) + ts)
		sb.WriteString(bar)
		sb.WriteString("\n")
		for _, part := range msg.Parts {
			if part.ToolCall != nil {
				sb.WriteString(m.renderToolCall(*part.ToolCall))
				sb.WriteString("\n")
			} else if part.Text != "" {
				sb.WriteString(pad.Render(m.renderMarkdown(part.Text)))
				sb.WriteString("\n")
			}
		}
		sb.WriteString(sep)

	case RoleSystem:
		wrapped := wordWrap(msg.Content, max(20, m.width-8))
		sb.WriteString(pad.Render(m.styles.SystemText.Render("  " + wrapped)))
	}

	return sb.String()
}

func (m Model) renderToolCall(tc ToolCall) string {
	var lines []string
	lines = append(lines, m.styles.ToolName.Render("⚙ "+tc.Name))
	if tc.Input != "" {
		wrapped := wordWrap(tc.Input, max(20, m.width-16))
		lines = append(lines, m.styles.ToolInput.Render(wrapped))
	}
	if tc.Done {
		if tc.Error != "" {
			lines = append(lines, m.styles.ToolError.Render("✗ "+tc.Error))
		} else {
			result := tc.Result
			if len(result) > 300 {
				result = result[:300] + "…"
			}
			lines = append(lines, m.styles.ToolResult.Render("✓ "+result))
		}
	} else {
		lines = append(lines, m.styles.ToolWait.Render("⋯ running"))
	}

	content := strings.Join(lines, "\n")
	box := m.styles.ToolBox.Width(max(20, m.width-10)).Render(content)
	return lipgloss.NewStyle().PaddingLeft(2).Render(box)
}

func (m Model) viewStatus() string {
	// Build left/right as plain text, then colorize the whole bar at once
	// so the background fills the full width.
	// Build the status bar as plain text, then apply a single full-width
	// background style to the entire line. This avoids ANSI code width
	// miscalculations that cause the background to not fill.
	var leftPlain string
	var leftColor lipgloss.Color
	switch m.status {
	case statusIdle:
		leftPlain = "◇ idle"
		leftColor = textMuted
	case statusConnecting:
		leftPlain = "● connecting..."
		leftColor = civicBlue
	case statusThinking:
		leftPlain = "● thinking..."
		leftColor = civicBlue
	case statusToolCall:
		leftPlain = "● calling " + m.toolName + "..."
		leftColor = civicBlue
	case statusError:
		errText := m.lastErr
		maxW := m.width - 20
		if maxW > 0 && len(errText) > maxW {
			errText = errText[:maxW] + "…"
		}
		leftPlain = "✗ " + errText
		leftColor = danger
	}

	rightPlain := "/quit · pgup/pgdn scroll"
	usedW := lipgloss.Width(leftPlain) + lipgloss.Width(rightPlain) + 2
	gap := max(0, m.width-usedW)

	leftStyled := lipgloss.NewStyle().Background(civicCard).Foreground(leftColor).Render(" " + leftPlain)
	midAndRight := lipgloss.NewStyle().Background(civicCard).Foreground(textMuted).
		Render(strings.Repeat(" ", gap) + rightPlain + " ")
	return leftStyled + midAndRight
}

func (m Model) viewStats() string {
	msgs := fmt.Sprintf("msgs: %s", humanizeInt(int(m.stats.MessageCount)))
	tokIn := fmt.Sprintf("in: %s", humanizeInt(int(m.stats.PromptTokens)))
	tokOut := fmt.Sprintf("out: %s", humanizeInt(int(m.stats.CompletionTokens)))
	latency := "avg latency: —"
	if m.stats.TurnCount > 0 {
		avg := m.stats.TotalLatency / time.Duration(m.stats.TurnCount)
		latency = fmt.Sprintf("avg latency: %s", avg.Round(time.Millisecond))
	}

	content := strings.Join([]string{msgs, tokIn, tokOut, latency}, "  ·  ")
	// Pad to full width using display width so background fills.
	usedW := lipgloss.Width(content) + 1
	padded := " " + content + strings.Repeat(" ", max(0, m.width-usedW))
	return lipgloss.NewStyle().
		Background(civicCard).
		Foreground(textSecondary).
		Render(padded)
}

func (m Model) viewInput() string {
	// Swap the prompt to a spinner when the agent is working.
	if m.status == statusThinking || m.status == statusToolCall || m.status == statusConnecting {
		m.input.Prompt = m.spinner.View() + " "
		m.input.Placeholder = "Agent working, please wait..."
	} else {
		m.input.Prompt = "› "
		m.input.PromptStyle = lipgloss.NewStyle().Foreground(civicBlue)
		m.input.Placeholder = "type a message... (/help <query> for Civic help)"
	}

	border := lipgloss.NewStyle().Foreground(civicBorder).Render(strings.Repeat("─", m.width))
	input := m.styles.InputArea.Width(m.width).Render(m.input.View())
	return border + "\n" + input + "\n" + border
}

// humanizeInt formats an integer with comma separators (e.g. 29024 → "29,024").
func humanizeInt(n int) string {
	if n < 0 {
		return "-" + humanizeInt(-n)
	}
	s := fmt.Sprintf("%d", n)
	if len(s) <= 3 {
		return s
	}
	var sb strings.Builder
	for i, c := range s {
		if i > 0 && (len(s)-i)%3 == 0 {
			sb.WriteByte(',')
		}
		sb.WriteRune(c)
	}
	return sb.String()
}

// barGap calculates spacing for a full-width role bar.
func (m Model) barGap(label, ts string, style lipgloss.Style) string {
	// Account for the 1-char padding on each side of the bar.
	w := m.width - lipgloss.Width(label) - lipgloss.Width(ts) - 2
	if w < 1 {
		return " "
	}
	return strings.Repeat(" ", w)
}

func (m Model) renderMarkdown(content string) string {
	if m.mdRender == nil {
		return m.styles.Body.Render(content)
	}
	rendered, err := m.mdRender.Render(content)
	if err != nil {
		return m.styles.Body.Render(content)
	}
	return strings.TrimRight(rendered, "\n")
}

// newMarkdownRenderer creates a glamour renderer with heading prefixes removed.
func newMarkdownRenderer(width int) *glamour.TermRenderer {
	w := max(40, width-6)

	// Start from the dark style and strip heading prefixes.
	style := styles.DarkStyleConfig
	style.H1.Prefix = ""
	style.H1.Suffix = ""
	style.H2.Prefix = ""
	style.H3.Prefix = ""
	style.H4.Prefix = ""
	style.H5.Prefix = ""
	style.H6.Prefix = ""

	r, err := glamour.NewTermRenderer(
		glamour.WithStyles(style),
		glamour.WithWordWrap(w),
	)
	if err != nil {
		return nil
	}
	return r
}

func wordWrap(s string, width int) string {
	if width <= 0 || len(s) <= width {
		return s
	}
	var sb strings.Builder
	for len(s) > width {
		idx := strings.LastIndex(s[:width], " ")
		if idx <= 0 {
			idx = width
		}
		sb.WriteString(s[:idx])
		sb.WriteByte('\n')
		s = strings.TrimLeft(s[idx:], " ")
	}
	sb.WriteString(s)
	return sb.String()
}

