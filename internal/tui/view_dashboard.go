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

	pingBadge := BadgeConnected.Render(fmt.Sprintf(" ⚡ %d ms ", snap.PingMs))
	statusBadge := BadgeConnecting.Render(fmt.Sprintf(" %s ", snap.Status))
	if snap.Status == "connected" {
		statusBadge = BadgeConnected.Render(" CONNECTED ")
	}

	header := lipgloss.JoinHorizontal(lipgloss.Center, modeBadge, " ", statusBadge, " ", pingBadge)
	if a.toast != "" {
		header = lipgloss.JoinHorizontal(lipgloss.Center, header, "  ", ToastStyle.Render(a.toast))
	}
	b.WriteString(header)
	b.WriteString("\n\n")

	if !a.isHost && a.generatedToken != "" {
		b.WriteString(fmt.Sprintf("Your Answer Token (Send to Host - Press %s to copy):\n", KeyStyle.Render("[c]")))
		b.WriteString(CardMutedStyle.Render(fmt.Sprintf("%s...\n\n", a.generatedToken[:min(50, len(a.generatedToken))])))
	}

	metrics := fmt.Sprintf(
		"Ping: %s | Active: %d | Up: %s (%s) | Down: %s (%s)",
		CardValueStyle.Render(fmt.Sprintf("%d ms", snap.PingMs)),
		snap.ActiveConns,
		CardValueStyle.Render(p2p.FormatBytes(snap.UpstreamBytes)),
		CardMutedStyle.Render(p2p.FormatRate(snap.UpstreamRate)),
		CardValueStyle.Render(p2p.FormatBytes(snap.DownstreamBytes)),
		CardMutedStyle.Render(p2p.FormatRate(snap.DownstreamRate)),
	)
	b.WriteString(metrics)
	b.WriteString("\n\n")

	b.WriteString(CardTitleStyle.Render("📜 Live Real-Time Logs\n"))
	b.WriteString(a.viewport.View())
	b.WriteString("\n")

	footer := fmt.Sprintf("%s Copy Token  •  %s Stop & Back  •  %s Quit",
		KeyStyle.Render("[c]"),
		KeyStyle.Render("[b]"),
		KeyStyle.Render("[q]"),
	)
	b.WriteString(FooterStyle.Render(footer))

	return b.String()
}
