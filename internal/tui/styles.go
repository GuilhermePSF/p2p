package tui

import "github.com/charmbracelet/lipgloss"

var (
	ColorWhite   = lipgloss.Color("#ffffff")
	ColorText    = lipgloss.Color("#e5e7eb")
	ColorMuted   = lipgloss.Color("#6b7280")
	ColorDim     = lipgloss.Color("#374151")
	ColorAccent  = lipgloss.Color("#38bdf8")
	ColorPurple  = lipgloss.Color("#a78bfa")
	ColorSuccess = lipgloss.Color("#4ade80")
	ColorWarning = lipgloss.Color("#fbbf24")
	ColorDanger  = lipgloss.Color("#f87171")

	AppStyle = lipgloss.NewStyle().Padding(1, 2)

	TitleStyle = lipgloss.NewStyle().
			Bold(true).
			Foreground(ColorWhite)

	SubtitleStyle = lipgloss.NewStyle().
			Foreground(ColorMuted).
			MarginBottom(1)

	BorderBox = lipgloss.NewStyle().
			BorderStyle(lipgloss.NormalBorder()).
			BorderForeground(ColorDim).
			Padding(0, 1)

	BadgeHost = lipgloss.NewStyle().
			Bold(true).
			Background(ColorAccent).
			Foreground(lipgloss.Color("#000000")).
			Padding(0, 1)

	BadgePlayer = lipgloss.NewStyle().
			Bold(true).
			Background(ColorPurple).
			Foreground(lipgloss.Color("#000000")).
			Padding(0, 1)

	BadgeOffer = lipgloss.NewStyle().
			Bold(true).
			Background(ColorAccent).
			Foreground(lipgloss.Color("#000000")).
			Padding(0, 1)

	BadgeConnected = lipgloss.NewStyle().
			Bold(true).
			Background(ColorSuccess).
			Foreground(lipgloss.Color("#000000")).
			Padding(0, 1)

	BadgeConnecting = lipgloss.NewStyle().
			Bold(true).
			Background(ColorWarning).
			Foreground(lipgloss.Color("#000000")).
			Padding(0, 1)

	BadgeError = lipgloss.NewStyle().
			Bold(true).
			Background(ColorDanger).
			Foreground(ColorWhite).
			Padding(0, 1)

	CardTitleStyle = lipgloss.NewStyle().
			Bold(true).
			Foreground(ColorAccent)

	CardValueStyle = lipgloss.NewStyle().
			Bold(true).
			Foreground(ColorWhite)

	CardMutedStyle = lipgloss.NewStyle().
			Foreground(ColorMuted)

	ButtonActive = lipgloss.NewStyle().
			Bold(true).
			Foreground(lipgloss.Color("#000000")).
			Background(ColorText).
			Padding(0, 2)

	ButtonInactive = lipgloss.NewStyle().
			Foreground(ColorMuted).
			Background(ColorDim).
			Padding(0, 2)

	FooterStyle = lipgloss.NewStyle().
			Foreground(ColorMuted).
			MarginTop(1)

	KeyStyle = lipgloss.NewStyle().
			Bold(true).
			Foreground(ColorAccent)

	ToastStyle = lipgloss.NewStyle().
			Bold(true).
			Foreground(lipgloss.Color("#000000")).
			Background(ColorSuccess).
			Padding(0, 1)

	ToastErrorStyle = lipgloss.NewStyle().
			Bold(true).
			Foreground(ColorWhite).
			Background(ColorDanger).
			Padding(0, 1)
)
