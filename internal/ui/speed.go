package ui

import (
	"fmt"
	"strings"
	"time"

	"github.com/atotto/clipboard"
	"github.com/charmbracelet/bubbles/spinner"
	"github.com/charmbracelet/bubbles/textinput"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"

	"github.com/Foxemsx/riptide/internal/db"
	"github.com/Foxemsx/riptide/internal/engine"
	apptheme "github.com/Foxemsx/riptide/internal/theme"
)

const toastDuration = 3500 * time.Millisecond

type copyDoneMsg struct{ text string }

// speedModel drives the one-shot Speed Test screen.
type speedModel struct {
	*cardState

	testStart time.Time
	result    engine.Result
	gotResult bool

	store       *db.Store
	history     []db.TestRun
	avg         db.Averages
	savePrompt  savePromptModel
	autoSaved   bool
	lastSavedID int64

	toastText  string
	toastUntil time.Time
}

func newSpeedModel(cs *cardState, store *db.Store) *speedModel {
	m := &speedModel{
		cardState:  cs,
		store:      store,
		savePrompt: newSavePrompt(cs.theme, "speed"),
		testStart:  time.Now(),
	}
	m.loadAverages()
	return m
}

func (m *speedModel) loadAverages() {
	if m.store == nil {
		return
	}
	if a, err := m.store.Averages("speed"); err == nil {
		m.avg = a
	}
}

func (m *speedModel) setToast(msg string) {
	m.toastText = msg
	m.toastUntil = time.Now().Add(toastDuration)
}

func (m *speedModel) Start() tea.Cmd {
	bridgeLaunch(m.ctx, m.progress, m.events, func() {
		engine.Run(m.ctx, m.progress, engine.DefaultConnections, engine.DefaultDuration)
	})
	return tea.Batch(
		m.spinner.Tick,
		m.tickCmd(),
		listenCmd(m.events),
	)
}

func (m *speedModel) reset() tea.Cmd {
	if m.cancel != nil {
		m.cancel()
	}
	w, h, unit := m.width, m.height, m.unit
	m.cardState = newCardState(m.theme, m.compact)
	m.width, m.height, m.unit = w, h, unit
	m.syncLayout()

	m.testStart = time.Now()
	m.result = engine.Result{}
	m.gotResult = false
	m.autoSaved = false
	m.lastSavedID = 0
	m.toastText = ""
	m.savePrompt = newSavePrompt(m.theme, "speed")
	m.savePrompt.width, m.savePrompt.height = w, h
	m.loadAverages()

	bridgeLaunch(m.ctx, m.progress, m.events, func() {
		engine.Run(m.ctx, m.progress, engine.DefaultConnections, engine.DefaultDuration)
	})
	return tea.Batch(
		m.spinner.Tick,
		m.tickCmd(),
		listenCmd(m.events),
	)
}

func (m *speedModel) Update(msg tea.Msg) (tea.Cmd, bool) {
	if m.savePrompt.active {
		cmd := m.savePrompt.Update(msg)
		if cmd != nil || m.savePrompt.active {
			return cmd, false
		}
	}

	switch msg := msg.(type) {
	case tea.KeyMsg:
		if m.showHelp {
			switch msg.String() {
			case "?", "esc":
				m.showHelp = false
				return nil, false
			case "m":
				m.showHelp = false
				if m.cancel != nil {
					m.cancel()
				}
				return backToMenuCmd(), false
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
			if m.cancel != nil {
				m.cancel()
			}
			return backToMenuCmd(), false
		case "?":
			m.showHelp = !m.showHelp
		case "r":
			return m.reset(), false
		case "c":
			m.unit = (m.unit + 1) % 4
		case "y":
			return m.copyResultCmd(), false
		case "s":
			dl, ul, pg := m.currentMetrics()
			m.savePrompt.width = m.width
			m.savePrompt.height = m.height
			m.savePrompt.theme = m.theme
			m.savePrompt.open(m.lastSavedID, dl, ul, pg, m.result.DownloadPeak, m.result.UploadPeak, m.serverName)
			return textinput.Blink, false
		}

	case tea.WindowSizeMsg:
		m.width = msg.Width
		m.height = msg.Height
		m.syncLayout()
		m.savePrompt.width = msg.Width
		m.savePrompt.height = msg.Height

	case spinner.TickMsg:
		var cmd tea.Cmd
		m.spinner, cmd = m.spinner.Update(msg)
		return cmd, false

	case phaseMsg:
		m.phase = msg.phase
		if msg.phase == engine.PhaseConnected {
			if name := m.progress.GetServerName(); name != "" {
				m.serverName = name
			}
		}
		if msg.phase == engine.PhaseDownload || msg.phase == engine.PhaseUpload {
			m.phaseStart = time.Now()
			m.phaseDur = engine.DefaultDuration
		}
		return listenCmd(m.events), false

	case sampleMsg:
		mbps := engine.BytesPerSecToMbps(msg.sample.Rate)
		switch msg.sample.Phase {
		case engine.PhaseDownload:
			m.dlTarget = mbps
			if mbps > m.result.DownloadPeak {
				m.result.DownloadPeak = mbps
			}
		case engine.PhaseUpload:
			m.ulTarget = mbps
			if mbps > m.result.UploadPeak {
				m.result.UploadPeak = mbps
			}
		}
		return listenCmd(m.events), false

	case tickMsg:
		m.advance()
		return m.tickCmd(), false

	case resultMsg:
		m.result = msg.result
		m.gotResult = true
		m.phase = engine.PhaseDone
		if msg.result.Server != "" {
			m.serverName = msg.result.Server
		}
		if msg.result.Err != nil {
			m.err = msg.result.Err
		} else if m.progress != nil && m.progress.GetErr() != nil {
			m.err = m.progress.GetErr()
		}
		if m.result.DownloadMbps > 0 {
			m.dlTarget = m.result.DownloadMbps
			m.dlDisplay = m.result.DownloadMbps
		}
		if m.result.UploadMbps > 0 {
			m.ulTarget = m.result.UploadMbps
			m.ulDisplay = m.result.UploadMbps
		}
		if m.result.PingMs > 0 {
			m.pingDisp = m.result.PingMs
		}
		return m.autoSaveCmd(), false

	case errMsg:
		m.err = msg.err
		m.phase = engine.PhaseDone
		if m.cancel != nil {
			m.cancel()
		}

	case copyDoneMsg:
		m.setToast("Copied  " + msg.text)
	}
	return nil, false
}

func (m *speedModel) currentMetrics() (dl, ul, ping float64) {
	if m.gotResult {
		return m.result.DownloadMbps, m.result.UploadMbps, m.result.PingMs
	}
	return m.dlDisplay, m.ulDisplay, m.pingDisp
}

func (m *speedModel) autoSaveCmd() tea.Cmd {
	if m.autoSaved || m.store == nil {
		return nil
	}
	if m.result.DownloadMbps <= 0 && m.result.UploadMbps <= 0 {
		return nil
	}
	m.autoSaved = true
	run := db.TestRun{
		Name:         db.AutoName("speed", time.Now()),
		Kind:         "speed",
		DownloadMbps: m.result.DownloadMbps,
		UploadMbps:   m.result.UploadMbps,
		PingMs:       m.result.PingMs,
		DownloadPeak: m.result.DownloadPeak,
		UploadPeak:   m.result.UploadPeak,
		Server:       m.serverName,
		CreatedAt:    time.Now(),
	}
	return func() tea.Msg { return saveRunMsg{run: run} }
}

func (m *speedModel) copyResultCmd() tea.Cmd {
	dl, ul, ping := m.currentMetrics()
	if dl <= 0 && ul <= 0 && ping <= 0 {
		return nil
	}
	text := fmt.Sprintf("↓%.0f ↑%.0f %.0fms", dl, ul, ping)
	return func() tea.Msg {
		_ = clipboard.WriteAll(text)
		return copyDoneMsg{text: text}
	}
}

func (m *speedModel) advance() {
	m.animPhase += 0.02
	if m.animPhase >= 1 {
		m.animPhase -= 1
	}
	if m.toastText != "" && time.Now().After(m.toastUntil) {
		m.toastText = ""
	}

	if !m.gotResult {
		m.dlDisplay = lerp(m.dlDisplay, m.dlTarget, animFactor)
		m.ulDisplay = lerp(m.ulDisplay, m.ulTarget, animFactor)
	} else {
		m.dlDisplay = m.dlTarget
		m.ulDisplay = m.ulTarget
	}

	switch m.phase {
	case engine.PhaseDownload:
		if m.dlDisplay > 0 {
			m.dlGraph.push(m.dlDisplay)
		}
	case engine.PhaseUpload:
		if m.ulDisplay > 0 {
			m.ulGraph.push(m.ulDisplay)
		}
	}
}

func (m *speedModel) View() string {
	if m.savePrompt.active {
		m.savePrompt.width = m.width
		m.savePrompt.height = m.height
		m.savePrompt.theme = m.theme
		return m.savePrompt.View()
	}
	if m.showHelp {
		return m.renderHelp()
	}

	m.syncLayout()
	bg := m.theme.AppBg
	cardW := m.cardWidthFor()
	innerW := cardW - 4

	var body strings.Builder

	// Top metadata line: server location on left, active unit chip on right.
	srvLabel := "locating server…"
	if m.serverName != "" {
		srvLabel = "◉ " + m.serverName
	}
	srvStyle := lipgloss.NewStyle().Foreground(m.theme.Muted).Background(bg)
	unitBadge := subtleChip(m.theme.Surface(), m.theme.AccentDL, m.unit.label())
	srvText := srvStyle.Render(truncate(srvLabel, innerW-lipgloss.Width(unitBadge)-2))
	pad := max(innerW-lipgloss.Width(srvText)-lipgloss.Width(unitBadge), 1)
	body.WriteString(srvText + lipgloss.NewStyle().Background(bg).Render(strings.Repeat(" ", pad)) + unitBadge)
	body.WriteString("\n\n")

	body.WriteString(m.phaseStepper())
	body.WriteString("\n")
	body.WriteString(m.statusLine())
	body.WriteString("\n\n")

	body.WriteString(m.metricBlock(
		"↓ download", m.theme.Download, m.dlDisplay, m.dlGraph, m.result.DownloadPeak, engine.PhaseDownload,
	))
	body.WriteString("\n\n")

	body.WriteString(m.metricBlock(
		"↑ upload", m.theme.Upload, m.ulDisplay, m.ulGraph, m.result.UploadPeak, engine.PhaseUpload,
	))
	body.WriteString("\n\n")

	body.WriteString(m.summaryStrip(innerW))

	if m.toastText != "" {
		body.WriteString("\n")
		toast := lipgloss.NewStyle().Foreground(m.theme.Highlight).Background(bg).Bold(true).Render("✓ " + m.toastText)
		body.WriteString(center(toast, innerW))
	}

	card := lipgloss.NewStyle().
		Border(lipgloss.RoundedBorder()).
		BorderForeground(m.theme.Border).
		Background(bg).
		Padding(1, 2).
		Width(cardW).
		Render(body.String())

	// Side panel (history + average + quality) beside card on wide terminals.
	sideBySide := m.width >= historySideMinWidth
	sideW := cardW
	if sideBySide {
		sideW = min(max(m.width-cardW-8, 38), 54)
	}

	hist := historyBlock(m.theme, m.history, sideW, m.unit)
	avg := averageBlock(m.theme, m.avg, m.unit, sideW)

	var qDl, qUl, qPing float64
	hasQ := false
	if m.avg.Count > 0 {
		qDl, qUl, qPing = m.avg.DownloadMbps, m.avg.UploadMbps, m.avg.PingMs
		hasQ = true
	} else if m.gotResult {
		qDl, qUl, qPing = m.result.DownloadMbps, m.result.UploadMbps, m.result.PingMs
		hasQ = qDl > 0 || qUl > 0 || qPing > 0
	}
	quality := qualityBlock(m.theme, qDl, qUl, qPing, hasQ, sideW)

	var main string
	if sideBySide {
		right := lipgloss.JoinVertical(lipgloss.Left, hist, "", avg, "", quality)
		gap := lipgloss.NewStyle().Background(bg).Width(2).Render("  ")
		main = lipgloss.JoinHorizontal(lipgloss.Top, card, gap, right)
	} else {
		main = lipgloss.JoinVertical(lipgloss.Center, card, "", hist, "", avg, "", quality)
	}

	var header string
	if m.useCompactHeader() {
		header = renderCompactBar(m.theme, "Speed Test", "Download · Upload · Latency")
	} else {
		header = renderBrandHeader(m.theme, "One-shot connection benchmark", m.animPhase)
	}

	hint := renderKeyBar(m.theme,
		keyHint{"esc", "menu"},
		keyHint{"s", "save"},
		keyHint{"y", "copy"},
		keyHint{"r", "retry"},
		keyHint{"c", "units"},
		keyHint{"?", "help"},
	)

	stack := lipgloss.JoinVertical(lipgloss.Center, header, "", main, "", hint)
	return apptheme.PaintScreen(m.theme, m.width, m.height, stack)
}

func (m *speedModel) summaryStrip(innerW int) string {
	bg := m.theme.Surface()
	sp := lipgloss.NewStyle().Background(bg).Render("   ")
	sep := lipgloss.NewStyle().Foreground(m.theme.Border).Background(bg).Render("│")

	if m.phase != engine.PhaseDone {
		var msg string
		if m.phase == engine.PhaseLatency {
			msg = "probing round-trip latency…"
		} else {
			msg = "live summary updates when finished"
		}
		txt := lipgloss.NewStyle().Foreground(m.theme.Muted).Background(bg).Render(msg)
		return lipgloss.NewStyle().
			Background(bg).
			Width(innerW).
			Align(lipgloss.Center).
			Render(txt)
	}

	if m.err != nil && m.result.DownloadMbps <= 0 && m.result.UploadMbps <= 0 {
		txt := lipgloss.NewStyle().Foreground(m.theme.DangerColor()).Background(bg).Bold(true).Render(truncate(m.err.Error(), innerW-2))
		return lipgloss.NewStyle().Background(bg).Width(innerW).Align(lipgloss.Center).Render(txt)
	}

	dlVal, ulVal, pgVal := m.currentMetrics()
	dl := lipgloss.NewStyle().Foreground(m.theme.Download).Background(bg).Bold(true).Render("↓ " + m.formatPeak(dlVal))
	ul := lipgloss.NewStyle().Foreground(m.theme.Upload).Background(bg).Bold(true).Render("↑ " + m.formatPeak(ulVal))
	pgStr := "—"
	if pgVal > 0 {
		pgStr = fmt.Sprintf("%.0f ms", pgVal)
	}
	pg := lipgloss.NewStyle().Foreground(m.theme.Latency).Background(bg).Bold(true).Render("ping " + pgStr)

	row := dl + sp + sep + sp + ul + sp + sep + sp + pg
	return lipgloss.NewStyle().
		Background(bg).
		Width(innerW).
		Align(lipgloss.Center).
		Render(row)
}

func (m *speedModel) renderHelp() string {
	return renderHelpPanel(m.theme, "Speed Test — Controls", []helpBinding{
		{keys: "esc / m", action: "return to main menu"},
		{keys: "?", action: "close this help"},
		{keys: "q", action: "quit riptide"},
		{keys: "s", action: "save or rename the current run"},
		{keys: "y", action: "copy summary (↓248 ↑19 12ms)"},
		{keys: "r", action: "restart the speed test"},
		{keys: "c", action: "cycle units (Mbps · KB/s · MB/s · GB/s)"},
		{keys: "t", action: "toggle compact header"},
	}, m.width, m.height)
}
