package tui

import "github.com/charmbracelet/lipgloss"

// Civic brand palette — from brand-guidelines.
var (
	// Primary
	civicBlue  = lipgloss.Color("#7C75FF") // primary accent
	civicLight = lipgloss.Color("#A5B4FC") // secondary accent

	// Backgrounds
	civicDark    = lipgloss.Color("#0A0919") // main bg
	civicSurface = lipgloss.Color("#0f0e1c") // surface bg
	civicCard    = lipgloss.Color("#141228") // card bg

	// Borders
	civicBorder = lipgloss.Color("#1E293B") // standard border

	// Text
	textPrimary   = lipgloss.Color("#f0efff") // primary text
	textSecondary = lipgloss.Color("#8b8abf") // secondary text
	textMuted     = lipgloss.Color("#4a4870") // muted text

	// Semantic
	danger  = lipgloss.Color("#f87171") // error/blocked
	warning = lipgloss.Color("#fbbf24") // warning/pending
)

// Styles holds all Lip Gloss styles for the TUI.
type Styles struct {
	HeaderBar   lipgloss.Style
	HeaderTitle lipgloss.Style
	HeaderDot   lipgloss.Style
	HeaderInfo  lipgloss.Style

	// Role bars — inverted bg/fg with separator.
	UserBar    lipgloss.Style
	AgentBar   lipgloss.Style
	RoleSep    lipgloss.Style
	Timestamp  lipgloss.Style
	Body       lipgloss.Style
	SystemText lipgloss.Style

	ToolBox    lipgloss.Style
	ToolName   lipgloss.Style
	ToolInput  lipgloss.Style
	ToolResult lipgloss.Style
	ToolError  lipgloss.Style
	ToolWait   lipgloss.Style

	StatusBar    lipgloss.Style
	StatusIdle   lipgloss.Style
	StatusActive lipgloss.Style
	StatusTool   lipgloss.Style

	StatsBar lipgloss.Style

	InputArea lipgloss.Style
	HelpText  lipgloss.Style

	Splash lipgloss.Style
}

// NewStyles returns the default style set using the Civic brand palette.
func NewStyles() Styles {
	return Styles{
		HeaderBar: lipgloss.NewStyle().
			BorderStyle(lipgloss.NormalBorder()).
			BorderBottom(true).
			BorderForeground(civicBorder).
			Padding(0, 1),

		HeaderTitle: lipgloss.NewStyle().
			Foreground(civicBlue).
			Bold(true),

		HeaderDot: lipgloss.NewStyle().
			Foreground(civicLight),

		HeaderInfo: lipgloss.NewStyle().
			Foreground(textSecondary),

		// Inverted role bars.
		UserBar: lipgloss.NewStyle().
			Background(textPrimary).
			Foreground(civicDark).
			Bold(true).
			Padding(0, 1),

		AgentBar: lipgloss.NewStyle().
			Background(civicBlue).
			Foreground(civicDark).
			Bold(true).
			Padding(0, 1),

		RoleSep: lipgloss.NewStyle().
			Foreground(civicBorder),

		Timestamp: lipgloss.NewStyle().
			Foreground(textMuted),

		Body: lipgloss.NewStyle().
			Foreground(textPrimary),

		SystemText: lipgloss.NewStyle().
			Foreground(textSecondary).
			Italic(true),

		ToolBox: lipgloss.NewStyle().
			BorderStyle(lipgloss.RoundedBorder()).
			BorderForeground(civicBorder).
			Padding(0, 1).
			MarginLeft(2),

		ToolName: lipgloss.NewStyle().
			Foreground(civicBlue).
			Bold(true),

		ToolInput: lipgloss.NewStyle().
			Foreground(textMuted),

		ToolResult: lipgloss.NewStyle().
			Foreground(civicLight),

		ToolError: lipgloss.NewStyle().
			Foreground(danger),

		ToolWait: lipgloss.NewStyle().
			Foreground(warning),

		StatusBar: lipgloss.NewStyle().
			Background(civicCard).
			Foreground(textSecondary).
			Padding(0, 1),

		StatusIdle: lipgloss.NewStyle().
			Foreground(textMuted),

		StatusActive: lipgloss.NewStyle().
			Foreground(warning),

		StatusTool: lipgloss.NewStyle().
			Foreground(civicBlue),

		StatsBar: lipgloss.NewStyle().
			Foreground(textMuted).
			Padding(0, 1),

		InputArea: lipgloss.NewStyle().
			Padding(0, 1),

		HelpText: lipgloss.NewStyle().
			Foreground(textMuted),

		Splash: lipgloss.NewStyle().
			Foreground(civicBlue).
			Bold(true),
	}
}
