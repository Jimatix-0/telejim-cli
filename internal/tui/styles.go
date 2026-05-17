package tui

import "github.com/charmbracelet/lipgloss"

// Retro terminal palette: phosphor green on near-black.
var (
	colorBg      = lipgloss.Color("#0a0a0a")
	colorFg      = lipgloss.Color("#33ff33")
	colorDim     = lipgloss.Color("#1a8c1a")
	colorAccent  = lipgloss.Color("#ffb000")
	colorBorder  = lipgloss.Color("#228822")
	colorSidebar = lipgloss.Color("#0d140d")
)

var (
	styleApp = lipgloss.NewStyle().
			Background(colorBg).
			Foreground(colorFg)

	styleTitle = lipgloss.NewStyle().
			Bold(true).
			Foreground(colorAccent).
			Background(colorBg)

	styleStatusBar = lipgloss.NewStyle().
			Foreground(colorDim).
			Background(colorBg)

	styleSidebar = lipgloss.NewStyle().
			Background(colorSidebar).
			Border(lipgloss.RoundedBorder()).
			BorderForeground(colorBorder).
			Padding(0, 1)

	styleMain = lipgloss.NewStyle().
			Background(colorBg).
			Border(lipgloss.RoundedBorder()).
			BorderForeground(colorBorder).
			Padding(0, 1)

	styleChatSelected = lipgloss.NewStyle().
				Foreground(colorBg).
				Background(colorFg).
				Bold(true)

	styleChatItem = lipgloss.NewStyle().
			Foreground(colorFg)

	styleMessageUser = lipgloss.NewStyle().
				Foreground(colorAccent)

	styleMessageOther = lipgloss.NewStyle().
				Foreground(colorFg)

	styleHeader = lipgloss.NewStyle().
			Bold(true).
			Foreground(colorAccent)
)
