package tui

import "github.com/charmbracelet/lipgloss"

var (
	ColorPrimary   = lipgloss.Color("#7D56F4")
	ColorSecondary = lipgloss.Color("#00D2FF")
	ColorSuccess   = lipgloss.Color("#04B575")
	ColorWarning   = lipgloss.Color("#FFB86C")
	ColorDanger    = lipgloss.Color("#FF5555")
	ColorMuted     = lipgloss.Color("#6272A4")
	ColorWhite     = lipgloss.Color("#F8F8F2")

	AppStyle = lipgloss.NewStyle().Padding(1, 2)

	TitleStyle = lipgloss.NewStyle().
			Bold(true).
			Foreground(ColorPrimary).
			MarginBottom(1)

	SubtitleStyle = lipgloss.NewStyle().
			Foreground(ColorMuted).
			MarginBottom(1)

	BadgeHost = lipgloss.NewStyle().
			Bold(true).
			Background(ColorPrimary).
			Foreground(ColorWhite).
			Padding(0, 1)

	BadgePlayer = lipgloss.NewStyle().
			Bold(true).
			Background(ColorSecondary).
			Foreground(lipgloss.Color("#000000")).
			Padding(0, 1)

	BadgeConnected = lipgloss.NewStyle().
			Bold(true).
			Background(ColorSuccess).
			Foreground(ColorWhite).
			Padding(0, 1)

	BadgeConnecting = lipgloss.NewStyle().
			Bold(true).
			Background(ColorWarning).
			Foreground(lipgloss.Color("#000000")).
			Padding(0, 1)

	CardTitleStyle = lipgloss.NewStyle().
			Bold(true).
			Foreground(ColorSecondary)

	CardValueStyle = lipgloss.NewStyle().
			Bold(true).
			Foreground(ColorWhite)

	CardMutedStyle = lipgloss.NewStyle().
			Foreground(ColorMuted)

	ButtonActive = lipgloss.NewStyle().
			Bold(true).
			Foreground(lipgloss.Color("#000000")).
			Background(ColorSecondary).
			Padding(0, 2).
			MarginRight(1)

	ButtonInactive = lipgloss.NewStyle().
			Foreground(ColorWhite).
			Background(lipgloss.Color("#44475A")).
			Padding(0, 2).
			MarginRight(1)

	FooterStyle = lipgloss.NewStyle().
			Foreground(ColorMuted).
			MarginTop(1)

	KeyStyle = lipgloss.NewStyle().
			Bold(true).
			Foreground(ColorSecondary)

	ToastStyle = lipgloss.NewStyle().
			Bold(true).
			Foreground(lipgloss.Color("#000000")).
			Background(ColorSuccess).
			Padding(0, 1)
)
