package ui

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/charmbracelet/bubbles/spinner"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"

	"github.com/Foxemsx/riptide/internal/engine"
	apptheme "github.com/Foxemsx/riptide/internal/theme"
)

type tickMsg struct{}
type phaseMsg struct{ phase engine.Phase }
type sampleMsg struct{ sample engine.Sample }
type resultMsg struct{ result engine.Result }
type errMsg struct{ err error }
type menuSelectMsg struct{ screen screenID }
type backToMenuMsg struct{}
type pingMsg struct{ ms float64 }

func menuSelectCmd(s screenID) tea.Cmd { return func() tea.Msg { return menuSelectMsg{s} } }
func backToMenuCmd() tea.Cmd           { return func() tea.Msg { return backToMenuMsg{} } }

func lerp(current, target, factor float64) float64 {
	return current + (target-current)*factor
}

const (
	tickInterval   = 60 * time.Millisecond
	animFactor     = 0.22
	cardWidth      = 66
	cardInnerWidth = cardWidth - 4
	graphHeight    = 8
	yAxisWidth     = 6 // e.g. " 250 " + "▌"
)

// cardState holds shared live-metric state for the Speed Test and Bandwidth
// Monitor views.
type cardState struct {
	theme    apptheme.Theme
	progress *engine.Progress
	ctx      context.Context
	cancel   context.CancelFunc
	events   chan tea.Msg
	spinner  spinner.Model
	width    int
	height   int

	phase      engine.Phase
	phaseStart time.Time
	phaseDur   time.Duration
	serverName string
	animPhase  float64

	dlDisplay float64
	ulDisplay float64
	dlTarget  float64
	ulTarget  float64
	pingDisp  float64

	dlGraph *graph
	ulGraph *graph

	showHelp bool
	unit     unitMode
	compact  bool

	err error
}

func newCardState(theme apptheme.Theme, compact bool) *cardState {
	s := spinner.New()
	s.Spinner = spinner.MiniDot
	s.Style = lipgloss.NewStyle().Foreground(theme.Highlight)

	ctx, cancel := context.WithCancel(context.Background())

	return &cardState{
		theme:    theme,
		compact:  compact,
		progress: engine.NewProgress(),
		ctx:      ctx,
		cancel:   cancel,
		events:   make(chan tea.Msg, 64),
		spinner:  s,
		phase:    engine.PhaseInit,
		dlGraph:  newGraph(40, graphHeight, theme.GraphDownBottom, theme.GraphDownTop, theme.AppBg),
		ulGraph:  newGraph(40, graphHeight, theme.GraphUpBottom, theme.GraphUpTop, theme.AppBg),
	}
}

func (c *cardState) setTheme(t apptheme.Theme) {
	c.theme = t
	c.spinner.Style = lipgloss.NewStyle().Foreground(t.Highlight)
	if c.dlGraph != nil {
		c.dlGraph.setPalette(t.GraphDownBottom, t.GraphDownTop, t.AppBg)
	}
	if c.ulGraph != nil {
		c.ulGraph.setPalette(t.GraphUpBottom, t.GraphUpTop, t.AppBg)
	}
}

func bridgeLaunch(ctx context.Context, p *engine.Progress, events chan tea.Msg, run func()) {
	go run()
	go runBridge(ctx, p, events)
}

func runBridge(ctx context.Context, p *engine.Progress, events chan tea.Msg) {
	defer close(events)
	for {
		select {
		case <-ctx.Done():
			select {
			case r, ok := <-p.Result:
				if ok {
					events <- resultMsg{r}
				}
			case <-time.After(600 * time.Millisecond):
			}
			return
		case ph, ok := <-p.Phases:
			if !ok {
				return
			}
			events <- phaseMsg{ph}
		case s, ok := <-p.Samples:
			if !ok {
				return
			}
			events <- sampleMsg{s}
		case r, ok := <-p.Result:
			if !ok {
				return
			}
			events <- resultMsg{r}
			return
		}
	}
}

func listenCmd(events chan tea.Msg) tea.Cmd {
	return func() tea.Msg {
		msg, ok := <-events
		if !ok {
			return nil
		}
		return msg
	}
}

func (c *cardState) tickCmd() tea.Cmd {
	return tea.Tick(tickInterval, func(time.Time) tea.Msg { return tickMsg{} })
}

func (c *cardState) cardWidthFor() int {
	w := cardWidth
	if c.width > 0 && w > c.width-4 {
		w = c.width - 4
	}
	if w < 36 {
		w = 36
	}
	return w
}

func (c *cardState) syncLayout() {
	content := c.cardWidthFor() - 4
	plotW := max(content-yAxisWidth, 12)
	h := graphHeight
	if c.height > 0 && c.height < 32 {
		h = 6
	}
	if c.dlGraph != nil {
		c.dlGraph.height = h
		c.dlGraph.setWidth(plotW)
	}
	if c.ulGraph != nil {
		c.ulGraph.height = h
		c.ulGraph.setWidth(plotW)
	}
}

func (c *cardState) useCompactHeader() bool {
	return c.compact || (c.height > 0 && c.height < 34)
}

func (c *cardState) formatValue(mbps float64) (string, string) {
	return c.unit.formatValue(mbps)
}

func (c *cardState) formatPeak(mbps float64) string {
	return c.unit.formatPeak(mbps)
}

// phaseStepper renders the 4-stage lifecycle indicator for the speed test.
func (c *cardState) phaseStepper() string {
	bg := c.theme.AppBg
	steps := []struct {
		label string
		phase engine.Phase
		col   lipgloss.AdaptiveColor
	}{
		{"Servers", engine.PhaseFinding, c.theme.Highlight},
		{"Download", engine.PhaseDownload, c.theme.Download},
		{"Upload", engine.PhaseUpload, c.theme.Upload},
		{"Latency", engine.PhaseLatency, c.theme.Latency},
	}

	var parts []string
	for i, st := range steps {
		if i > 0 {
			connCol := c.theme.Border
			if c.phase >= st.phase {
				connCol = st.col
			}
			parts = append(parts, lipgloss.NewStyle().Foreground(connCol).Background(bg).Render(" ── "))
		}

		var dot, text string
		switch {
		case c.phase > st.phase || c.phase == engine.PhaseDone:
			dot = lipgloss.NewStyle().Foreground(st.col).Background(bg).Bold(true).Render("●")
			text = lipgloss.NewStyle().Foreground(c.theme.Muted).Background(bg).Render(" " + st.label)
		case c.phase == st.phase || (st.phase == engine.PhaseFinding && (c.phase == engine.PhaseInit || c.phase == engine.PhaseConnected)):
			dot = lipgloss.NewStyle().Foreground(st.col).Background(bg).Bold(true).Render("◉")
			text = lipgloss.NewStyle().Foreground(st.col).Background(bg).Bold(true).Render(" " + st.label)
		default:
			dot = lipgloss.NewStyle().Foreground(c.theme.Border).Background(bg).Render("○")
			text = lipgloss.NewStyle().Foreground(c.theme.Border).Background(bg).Render(" " + st.label)
		}
		parts = append(parts, dot+text)
	}
	return center(strings.Join(parts, ""), c.cardWidthFor()-4)
}

func (c *cardState) statusLine() string {
	bg := c.theme.AppBg
	innerW := c.cardWidthFor() - 4

	var label string
	var color lipgloss.AdaptiveColor
	switch c.phase {
	case engine.PhaseFinding, engine.PhaseInit:
		txt := c.spinner.View() + lipgloss.NewStyle().Foreground(c.theme.Muted).Background(bg).Render("  finding nearest servers…")
		return center(txt, innerW)
	case engine.PhaseConnected:
		who := "server"
		if c.serverName != "" {
			who = c.serverName
		}
		txt := lipgloss.NewStyle().Foreground(c.theme.Highlight).Background(bg).Bold(true).Render("✓ connected") +
			lipgloss.NewStyle().Foreground(c.theme.Muted).Background(bg).Render("  "+who)
		return center(txt, innerW)
	case engine.PhaseDownload:
		label, color = "download", c.theme.Download
	case engine.PhaseUpload:
		label, color = "upload", c.theme.Upload
	case engine.PhaseLatency:
		txt := c.spinner.View() + lipgloss.NewStyle().Foreground(c.theme.Latency).Background(bg).Bold(true).Render("  measuring latency…")
		return center(txt, innerW)
	case engine.PhaseDone:
		if c.err != nil {
			txt := lipgloss.NewStyle().Foreground(c.theme.DangerColor()).Background(bg).Bold(true).Render("✕ " + truncate(c.err.Error(), innerW-4))
			return center(txt, innerW)
		}
		txt := lipgloss.NewStyle().Foreground(c.theme.Highlight).Background(bg).Bold(true).Render("✓ test complete")
		return center(txt, innerW)
	default:
		return ""
	}

	elapsed := time.Since(c.phaseStart)
	total := c.phaseDur
	if total <= 0 {
		total = engine.DefaultDuration
	}
	frac := clamp01(elapsed.Seconds() / total.Seconds())
	remain := max(total-elapsed, 0)

	labelStyled := lipgloss.NewStyle().Foreground(color).Background(bg).Bold(true).Render(c.spinner.View() + " " + label)
	timer := lipgloss.NewStyle().Foreground(c.theme.Muted).Background(bg).Render(fmt.Sprintf("%4.1fs", remain.Seconds()))
	bar := c.progressBar(frac, color, 20)
	sp := lipgloss.NewStyle().Background(bg).Render("  ")
	return center(labelStyled+sp+bar+sp+timer, innerW)
}

func (c *cardState) progressBar(frac float64, color lipgloss.AdaptiveColor, width int) string {
	bg := c.theme.AppBg
	if width < 4 {
		width = 4
	}
	filled := int(frac * float64(width))
	filled = max(0, min(filled, width))

	fill := lipgloss.NewStyle().Foreground(color).Background(bg).Render(strings.Repeat("━", filled))
	if filled < width {
		head := lipgloss.NewStyle().Foreground(c.theme.Foreground).Background(bg).Render("╸")
		empty := lipgloss.NewStyle().Foreground(c.theme.Border).Background(bg).Render(strings.Repeat("─", width-filled-1))
		return fill + head + empty
	}
	return fill
}

// metricBlock renders a download or upload readout with a framed Y-axis chart.
func (c *cardState) metricBlock(label string, color lipgloss.AdaptiveColor, value float64, g *graph, peak float64, ph engine.Phase) string {
	bg := c.theme.AppBg
	numStr, unit := c.formatValue(value)

	labelStyle := lipgloss.NewStyle().Foreground(color).Background(bg).Bold(true)
	numStyle := lipgloss.NewStyle().Foreground(c.theme.Foreground).Background(bg).Bold(true)
	if c.phase == ph || c.phase == engine.PhaseDone {
		numStyle = numStyle.Foreground(color)
	}
	unitStyle := lipgloss.NewStyle().Foreground(c.theme.Muted).Background(bg)
	muted := lipgloss.NewStyle().Foreground(c.theme.Muted).Background(bg)
	border := lipgloss.NewStyle().Foreground(c.theme.Border).Background(bg)

	if c.phase < ph && c.phase != engine.PhaseDone {
		labelStyle = labelStyle.Faint(true)
		numStyle = numStyle.Faint(true)
	}

	chartW := g.width + yAxisWidth
	sp := lipgloss.NewStyle().Background(bg).Render(" ")
	headLeft := labelStyle.Render(label) + sp + sp + numStyle.Render(strings.TrimSpace(numStr)) + sp + unitStyle.Render(unit)

	head := headLeft
	if peak > 0 {
		peakHead := muted.Render("peak " + c.formatPeak(peak))
		pad := max(chartW-lipgloss.Width(headLeft)-lipgloss.Width(peakHead), 1)
		head = headLeft + lipgloss.NewStyle().Background(bg).Render(strings.Repeat(" ", pad)) + peakHead
	}

	graphView := g.View()
	if graphView == "" {
		graphView = lipgloss.NewStyle().Background(bg).Render(strings.Repeat(" ", g.width))
	}

	// Build Y-axis ticks (top = scale max, mid = half, bottom = 0).
	scaleMax := g.ScaleMax()
	rail := lipgloss.NewStyle().Foreground(color).Background(bg).Render("▌")
	axisW := yAxisWidth - 1
	axisLabel := func(row int) string {
		if scaleMax <= 0 {
			return muted.Render(strings.Repeat(" ", axisW))
		}
		var txt string
		switch row {
		case 0:
			txt = c.unit.formatCompact(scaleMax)
		case g.height / 2:
			txt = c.unit.formatCompact(scaleMax / 2)
		case g.height - 1:
			txt = "0"
		default:
			txt = ""
		}
		return muted.Render(padLeft(txt, axisW-1) + " ")
	}

	lines := strings.Split(graphView, "\n")
	framed := make([]string, 0, len(lines)+1)
	for i, line := range lines {
		framed = append(framed, axisLabel(i)+rail+line)
	}
	corner := lipgloss.NewStyle().Foreground(color).Background(bg).Render("└")
	framed = append(framed,
		muted.Render(strings.Repeat(" ", axisW))+corner+border.Render(strings.Repeat("─", g.width)),
	)

	return head + "\n" + strings.Join(framed, "\n")
}
