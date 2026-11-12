package tui

import (
	"fmt"
	"strings"

	"github.com/charmbracelet/lipgloss"
	"playp2p/internal/p2p"
)

func (a *App) renderDashboardView() string {
	var b strings.Builder

	var modeBadge string
	if a.isHost {
		modeBadge = BadgeHost.Render(" HOST ")
	} else {
		modeBadge = BadgePlayer.Render(" PLAYER ")
	}

	snap := p2p.StatsSnapshot{}
	if a.stats != nil {
		snap = a.stats.Snapshot()
	}

	var statusBadge string
	switch strings.ToLower(snap.Status) {
	case "connected":
		statusBadge = BadgeConnected.Render(" CONNECTED ")
	case "failed", "closed":
		statusBadge = BadgeError.Render(" " + strings.ToUpper(snap.Status) + " ")
	default:
		statusBadge = BadgeConnecting.Render(" " + strings.ToUpper(snap.Status) + " ")
	}

	var pingText string
	if snap.PingMs > 0 {
		pingText = CardValueStyle.Render(fmt.Sprintf("RTT: %d ms", snap.PingMs))
	} else {
		pingText = CardMutedStyle.Render("RTT: --")
	}

	header := lipgloss.JoinHorizontal(lipgloss.Center, modeBadge, "  ", statusBadge, "  ", pingText)
	if a.toast != "" {
		if a.toastIsErr {
			header = lipgloss.JoinHorizontal(lipgloss.Center, header, "  ", ToastErrorStyle.Render(" "+a.toast+" "))
		} else {
			header = lipgloss.JoinHorizontal(lipgloss.Center, header, "  ", ToastStyle.Render(" "+a.toast+" "))
		}
	}
	b.WriteString(header)
	b.WriteString("\n\n")

	if !a.isHost {
		if a.generatedToken != "" {
			tokenPreview := a.generatedToken
			if len(tokenPreview) > 52 {
				tokenPreview = tokenPreview[:52] + "..."
			}
			b.WriteString(fmt.Sprintf("Your Answer Token (Send to Host - press %s to copy):\n", KeyStyle.Render("[c]")))
			b.WriteString(CardMutedStyle.Render(tokenPreview))
			b.WriteString("\n")
		}
		b.WriteString(CardValueStyle.Render(fmt.Sprintf("> Loopback listener active on 127.0.0.1:%s (point game client here)\n\n", a.portInput.Value())))
	} else {
		b.WriteString(CardValueStyle.Render(fmt.Sprintf("> Local game port: %s bridged over P2P\n\n", a.portInput.Value())))
	}

	metrics := fmt.Sprintf(
		"Latency: %s  |  Active: %s  |  Up: %s (%s)  |  Down: %s (%s)",
		CardValueStyle.Render(fmt.Sprintf("%d ms", snap.PingMs)),
		CardValueStyle.Render(fmt.Sprintf("%d", snap.ActiveConns)),
		CardValueStyle.Render(p2p.FormatBytes(snap.UpstreamBytes)),
		CardMutedStyle.Render(p2p.FormatRate(snap.UpstreamRate)),
		CardValueStyle.Render(p2p.FormatBytes(snap.DownstreamBytes)),
		CardMutedStyle.Render(p2p.FormatRate(snap.DownstreamRate)),
	)
	b.WriteString(metrics)
	b.WriteString("\n\n")

	b.WriteString(CardTitleStyle.Render("EVENT LOGS\n"))
	b.WriteString(a.viewport.View())
	b.WriteString("\n")

	footer := fmt.Sprintf("%s Copy Token  •  %s Yank  •  %s Back to Menu  •  %s Quit",
		KeyStyle.Render("[c]"),
		KeyStyle.Render("[ctrl+y]"),
		KeyStyle.Render("[esc]"),
		KeyStyle.Render("[q]"),
	)
	b.WriteString(FooterStyle.Render(footer))

	return b.String()
}
