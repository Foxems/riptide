package ui

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/charmbracelet/bubbles/spinner"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"

	"github.com/Foxemsx/riptide/internal/engine"
	apptheme "github.com/Foxemsx/riptide/internal/theme"
)

const (
	appsSideMinWidth = 114
	monitorSampleInt = 100 * time.Millisecond
	appsPollEvery    = 1500 * time.Millisecond
)

type appsSnapMsg struct{ procs map[string]int }
type appsPollTickMsg struct{}

type appUse struct {
	name      string
	firstSeen time.Time
	lastSeen  time.Time
	conns     int
	active    bool
}

type monitorModel struct {
	*cardState

	paused    bool
	startTime time.Time

	dlPeak  float64
	ulPeak  float64
	totalRx uint64
	totalTx uint64

	pingDone    bool
	pinging     bool
	unavailable bool
	sampled     bool

	apps          map[string]*appUse
	showApps      bool
	appsLoading   bool
	appsScheduled bool
}

func newMonitorModel(cs *cardState) *monitorModel {
	return &monitorModel{
		cardState: cs,
		startTime: time.Now(),
		apps:      map[string]*appUse{},
	}
}

func (m *monitorModel) Start() tea.Cmd {
	ctx, p := m.ctx, m.progress
	cmds := []tea.Cmd{
		func() tea.Msg { engine.RunMonitor(ctx, p, monitorSampleInt); return nil },
		m.scoped(m.spinner.Tick),
		m.tickCmd(),
		m.listenCmd(),
	}
	if m.showApps {
		m.appsLoading = true
		cmds = append(cmds, m.fetchAppsCmd())
	}
	return tea.Batch(cmds...)
}

func (m *monitorModel) reset() tea.Cmd {
	if m.cancel != nil {
		m.cancel()
	}
	w, h, unit, showApps := m.width, m.height, m.unit, m.showApps
	m.cardState = newCardState(m.theme, m.compact)
	m.width, m.height, m.unit = w, h, unit
	m.syncLayout()

	m.startTime = time.Now()
	m.dlPeak = 0
	m.ulPeak = 0
	m.totalRx = 0
	m.totalTx = 0
	m.pingDone = false
	m.pinging, m.appsScheduled, m.appsLoading, m.unavailable = false, false, false, false
	m.sampled = false
	m.paused = false
	m.showApps = showApps
	m.apps = map[string]*appUse{}

	return m.Start()
}

func (m *monitorModel) probePingCmd() tea.Cmd {
	ctx := m.ctx
	return m.scoped(func() tea.Msg {
		pctx, cancel := context.WithTimeout(ctx, 4*time.Second)
		defer cancel()
		ms, err := engine.ProbeLatency(pctx)
		if err != nil {
			return pingMsg{ms: -1}
		}
		return pingMsg{ms: ms}
	})
}

func (m *monitorModel) fetchAppsCmd() tea.Cmd {
	ctx := m.ctx
	return m.scoped(func() tea.Msg {
		pctx, cancel := context.WithTimeout(ctx, 2*time.Second)
		defer cancel()
		return appsSnapMsg{procs: engine.ActiveProcsContext(pctx)}
	})
}

func (m *monitorModel) scheduleAppsCmd() tea.Cmd {
	m.appsScheduled = true
	return m.scoped(tea.Tick(appsPollEvery, func(time.Time) tea.Msg { return appsPollTickMsg{} }))
}

func (m *monitorModel) Update(msg tea.Msg) (tea.Cmd, bool) {
	switch msg := msg.(type) {
	case tea.KeyMsg:
		if m.showHelp {
			switch msg.String() {
			case "?", "esc":
				m.showHelp = false
				return nil, false
			case "m":
				m.showHelp = false
				return m.scoped(backToMenuCmd()), false
			case "q", "ctrl+c":
				if m.cancel != nil {
					m.cancel()
				}
				return tea.Quit, true
			}
			return nil, false
		}

		switch msg.String() {
		case "q", "ctrl+c":
			if m.cancel != nil {
				m.cancel()
			}
			return tea.Quit, true
		case "esc", "m":
			return m.scoped(backToMenuCmd()), false
		case "?":
			m.showHelp = !m.showHelp
		case "r":
			return m.reset(), false
		case "c":
			m.unit = (m.unit + 1) % 4
		case "p":
			m.paused = !m.paused
		case "l":
			if !m.pinging {
				m.pinging = true
				return m.probePingCmd(), false
			}
		case "a":
			m.showApps = !m.showApps
			if !m.showApps {
				m.apps = map[string]*appUse{}
				return nil, false
			}
			if m.showApps && !m.appsLoading && !m.appsScheduled {
				m.appsLoading = true
				return m.fetchAppsCmd(), false
			}
		}

	case tea.WindowSizeMsg:
		m.width = msg.Width
		m.height = msg.Height
		m.syncLayout()

	case spinner.TickMsg:
		var cmd tea.Cmd
		m.spinner, cmd = m.spinner.Update(msg)
		return m.scoped(cmd), false

	case phaseMsg:
		m.phase = msg.phase
		if msg.phase == engine.PhaseConnected {
			if name := m.progress.GetServerName(); name != "" {
				m.serverName = name
			}
			m.phase = engine.PhaseUpload
		}
		return m.listenCmd(), false

	case sampleMsg:
		m.sampled = true
		m.unavailable = msg.sample.Unavailable
		m.serverName = m.progress.GetServerName()
		if !m.paused {
			mbps := engine.BytesPerSecToMbps(msg.sample.Rate)
			switch msg.sample.Phase {
			case engine.PhaseDownload:
				m.dlTarget = mbps
				m.totalRx = msg.sample.Bytes
				if mbps > m.dlPeak {
					m.dlPeak = mbps
				}
			case engine.PhaseUpload:
				m.ulTarget = mbps
				m.totalTx = msg.sample.Bytes
				if mbps > m.ulPeak {
					m.ulPeak = mbps
				}
			}
		}
		return m.listenCmd(), false

	case pingMsg:
		m.pinging = false
		m.pingDone = msg.ms >= 0
		m.pingDisp = msg.ms

	case appsSnapMsg:
		m.appsLoading = false
		if m.showApps {
			m.mergeApps(msg.procs)
			return m.scheduleAppsCmd(), false
		}

	case appsPollTickMsg:
		m.appsScheduled = false
		if m.showApps && !m.paused && !m.appsLoading {
			m.appsLoading = true
			return m.fetchAppsCmd(), false
		}
		if m.showApps {
			return m.scheduleAppsCmd(), false
		}

	case tickMsg:
		m.advance()
		return m.tickCmd(), false
	}
	return nil, false
}

func (m *monitorModel) advance() {
	m.animPhase += 0.02
	if m.animPhase >= 1 {
		m.animPhase -= 1
	}
	if m.paused {
		return
	}
	m.dlDisplay = lerp(m.dlDisplay, m.dlTarget, animFactor)
	m.ulDisplay = lerp(m.ulDisplay, m.ulTarget, animFactor)
	m.dlGraph.push(m.dlDisplay)
	m.ulGraph.push(m.ulDisplay)
}

func (m *monitorModel) mergeApps(live map[string]int) {
	now := time.Now()
	for name, n := range live {
		if a, ok := m.apps[name]; ok {
			a.conns = n
			a.active = true
			a.lastSeen = now
		} else {
			m.apps[name] = &appUse{name: name, firstSeen: now, lastSeen: now, conns: n, active: true}
		}
	}
	for _, a := range m.apps {
		if _, ok := live[a.name]; !ok {
			a.active = false
			if now.Sub(a.lastSeen) > time.Minute {
				delete(m.apps, a.name)
			}
		}
	}
}

func (m *monitorModel) View() string {
	if m.showHelp {
		return m.renderHelp()
	}
	if (m.width > 0 && m.width < 50) || (m.height > 0 && m.height < 20) {
		label := "Waiting for interface counters"
		if m.sampled && !m.unavailable {
			label = fmt.Sprintf("↓ %.2f  ↑ %.2f Mbps", m.dlDisplay, m.ulDisplay)
		}
		if m.unavailable {
			label = "Interface counters unavailable"
		}
		return apptheme.PaintScreen(m.theme, m.width, m.height, "Bandwidth Monitor\n"+plainText(m.serverName)+"\n"+label+"\nesc menu · ? controls")
	}

	m.syncLayout()
	bg := m.theme.AppBg
	cardW := m.cardWidthFor()
	innerW := cardW - 4

	var body strings.Builder

	// Top bar: LIVE/PAUSED pill, active adapters, and active unit badge.
	var statePill string
	if !m.sampled {
		statePill = subtleChip(m.theme.Surface(), m.theme.Muted, "WAITING")
	} else if m.unavailable {
		statePill = subtleChip(m.theme.Surface(), m.theme.Muted, "NO DATA")
	} else if m.paused {
		statePill = subtleChip(m.theme.Surface(), m.theme.Muted, "Ⅱ PAUSED")
	} else {
		statePill = chip(m.theme.AccentHL, m.theme.InkColor(), "● LIVE")
	}
	unitPill := subtleChip(m.theme.Surface(), m.theme.AccentDL, m.unit.label())

	ifaceLabel := "detecting interfaces…"
	if m.serverName != "" {
		ifaceLabel = m.serverName
	}
	avail := max(innerW-lipgloss.Width(statePill)-lipgloss.Width(unitPill)-4, 8)
	ifaceText := lipgloss.NewStyle().Foreground(m.theme.Muted).Background(bg).Render(truncate(ifaceLabel, avail))
	sp := lipgloss.NewStyle().Background(bg).Render("  ")
	padR := max(innerW-lipgloss.Width(statePill)-2-lipgloss.Width(ifaceText)-lipgloss.Width(unitPill), 1)
	body.WriteString(statePill + sp + ifaceText + lipgloss.NewStyle().Background(bg).Render(strings.Repeat(" ", padR)) + unitPill)
	body.WriteString("\n\n")

	if m.unavailable {
		body.WriteString("No readable interface counters.")
	} else {
		body.WriteString(m.metricBlock(
			"↓ download", m.theme.Download, m.dlDisplay, m.dlGraph, m.dlPeak, engine.PhaseDownload,
		))
		body.WriteString("\n\n")

		body.WriteString(m.metricBlock(
			"↑ upload", m.theme.Upload, m.ulDisplay, m.ulGraph, m.ulPeak, engine.PhaseUpload,
		))
		body.WriteString("\n\n")

		body.WriteString(m.statsStrip(innerW))
	}

	card := lipgloss.NewStyle().
		Border(lipgloss.RoundedBorder()).
		BorderForeground(m.theme.Border).
		Background(bg).
		Padding(1, 2).
		Width(cardW).
		Render(body.String())

	var header string
	if m.useCompactHeader() {
		header = renderCompactBar(m.theme, "Bandwidth Monitor", "Real-time OS interface traffic")
	} else {
		header = renderBrandHeader(m.theme, "Live OS interface traffic · zero test load", m.animPhase)
	}

	main := card
	if m.showApps {
		sideBySide := m.width >= appsSideMinWidth
		appW := cardW
		if sideBySide {
			appW = min(max(m.width-cardW-8, 36), 50)
		}
		appsCard := appsBlock(m.theme, m.apps, m.appsLoading, appW)
		if sideBySide {
			gap := lipgloss.NewStyle().Background(bg).Width(2).Render("  ")
			main = lipgloss.JoinHorizontal(lipgloss.Top, card, gap, appsCard)
		} else {
			main = lipgloss.JoinVertical(lipgloss.Center, card, "", appsCard)
		}
	}

	appsLabel := "apps"
	if m.showApps {
		appsLabel = "hide apps"
	}
	pauseLabel := "pause"
	if m.paused {
		pauseLabel = "resume"
	}
	hint := renderKeyBar(m.theme,
		keyHint{"esc", "menu"},
		keyHint{"p", pauseLabel},
		keyHint{"a", appsLabel},
		keyHint{"c", "units"},
		keyHint{"r", "reset"},
		keyHint{"?", "help"},
	)

	stack := lipgloss.JoinVertical(lipgloss.Center, header, "", main, "", hint)
	return apptheme.PaintScreen(m.theme, m.width, m.height, stack)
}

func (m *monitorModel) statsStrip(innerW int) string {
	bg := m.theme.Surface()
	sp := lipgloss.NewStyle().Background(bg).Render("  ")
	sep := lipgloss.NewStyle().Foreground(m.theme.Border).Background(bg).Render("│")

	rx := lipgloss.NewStyle().Foreground(m.theme.Download).Background(bg).Bold(true).Render("↓ " + formatBytes(m.totalRx))
	tx := lipgloss.NewStyle().Foreground(m.theme.Upload).Background(bg).Bold(true).Render("↑ " + formatBytes(m.totalTx))
	up := lipgloss.NewStyle().Foreground(m.theme.Muted).Background(bg).Render("up " + formatUptime(time.Since(m.startTime)))

	pgStr := "—"
	if m.pingDone {
		pgStr = fmt.Sprintf("%.0f ms", m.pingDisp)
	}
	pg := lipgloss.NewStyle().Foreground(m.theme.Latency).Background(bg).Bold(true).Render("ping " + pgStr)

	row := rx + sp + tx + sp + sep + sp + up + sp + sep + sp + pg
	return lipgloss.NewStyle().
		Background(bg).
		Width(innerW).
		Align(lipgloss.Center).
		Render(row)
}

func formatUptime(d time.Duration) string {
	d = d.Round(time.Second)
	h := int(d.Hours())
	m := int(d.Minutes()) % 60
	s := int(d.Seconds()) % 60
	if h > 0 {
		return fmt.Sprintf("%dh %02dm", h, m)
	}
	if m > 0 {
		return fmt.Sprintf("%dm %02ds", m, s)
	}
	return fmt.Sprintf("%ds", s)
}

func (m *monitorModel) renderHelp() string {
	return renderHelpPanel(m.theme, "Bandwidth — Controls", []helpBinding{
		{keys: "esc / m", action: "return to main menu"},
		{keys: "?", action: "close this help"},
		{keys: "q", action: "quit riptide"},
		{keys: "p", action: "pause or resume live monitoring"},
		{keys: "l", action: "TCP probe to 1.1.1.1 or 8.8.8.8"},
		{keys: "a", action: "toggle active network apps panel"},
		{keys: "r", action: "reset session counters & peaks"},
		{keys: "c", action: "cycle units (Mbps · KB/s · MB/s · GB/s)"},
		{keys: "t", action: "toggle compact header"},
	}, m.width, m.height)
}

func sortedApps(apps map[string]*appUse) []*appUse {
	out := make([]*appUse, 0, len(apps))
	for _, a := range apps {
		out = append(out, a)
	}
	slices.SortFunc(out, func(a, b *appUse) int {
		if a.active != b.active {
			if a.active {
				return -1
			}
			return 1
		}
		if a.conns != b.conns {
			return b.conns - a.conns
		}
		if a.name < b.name {
			return -1
		}
		if a.name > b.name {
			return 1
		}
		return 0
	})
	return out
}

func appsBlock(t apptheme.Theme, apps map[string]*appUse, loading bool, width int) string {
	width = max(width, 32)
	bg := t.Surface()
	ink := t.InkColor()
	innerW := max(width-4, 24)

	fg := func(c lipgloss.TerminalColor, bold bool) lipgloss.Style {
		s := lipgloss.NewStyle().Foreground(c).Background(bg)
		if bold {
			s = s.Bold(true)
		}
		return s
	}
	sp := lipgloss.NewStyle().Background(bg).Render(" ")

	list := sortedApps(apps)
	activeCount := 0
	maxConns := 1
	for _, a := range list {
		if a.active {
			activeCount++
		}
		if a.conns > maxConns {
			maxConns = a.conns
		}
	}

	meta := fmt.Sprintf("%d active", activeCount)
	if loading && len(list) == 0 {
		meta = "scanning…"
	}

	var body []string
	body = append(body, fillLine(innerW, bg, chip(t.AccentDL, ink, "Active apps"), sp, fg(t.Muted, false).Render(meta)))
	body = append(body, fillLine(innerW, bg, fg(t.Border, false).Render(strings.Repeat("─", innerW))))

	if len(list) == 0 {
		body = append(body, fillLine(innerW, bg, fg(t.Muted, false).Render("No active network apps detected yet.")))
	} else {
		const maxShow = 14
		shown := list
		if len(shown) > maxShow {
			shown = shown[:maxShow]
		}
		const barW = 6
		const connW = 6
		nameW := max(innerW-barW-connW-4, 8)

		for _, a := range shown {
			dot := fg(t.Muted, false).Render("○ ")
			nameStyle := fg(t.Muted, false)
			barCol := lipgloss.TerminalColor(t.Border)
			if a.active {
				dot = fg(t.Download, true).Render("● ")
				nameStyle = fg(t.Foreground, false)
				barCol = t.AccentDL
			}

			filled := max(1, int(float64(a.conns)/float64(maxConns)*barW+0.5))
			if !a.active {
				filled = 0
			}
			filled = min(filled, barW)
			miniBar := fg(barCol, false).Render(strings.Repeat("▪", filled)) +
				fg(t.Border, false).Render(strings.Repeat("·", barW-filled))

			body = append(body, fillLine(innerW, bg,
				dot,
				nameStyle.Render(padRight(truncate(a.name, nameW-1), nameW)),
				miniBar,
				sp,
				fg(t.Muted, false).Render(padLeft(fmt.Sprintf("%d", a.conns), connW-1)),
			))
		}
		if len(list) > maxShow {
			body = append(body, fillLine(innerW, bg, fg(t.Muted, false).Render(
				fmt.Sprintf("… and %d more", len(list)-maxShow),
			)))
		}
	}

	return lipgloss.NewStyle().
		Border(lipgloss.RoundedBorder()).
		BorderForeground(t.Border).
		Background(bg).
		Padding(0, 1).
		Width(width).
		Render(strings.Join(body, "\n"))
}
