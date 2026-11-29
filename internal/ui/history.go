package ui

import (
	"fmt"
	"strings"
	"time"

	"github.com/charmbracelet/bubbles/textinput"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"

	"github.com/Foxemsx/riptide/internal/db"
	apptheme "github.com/Foxemsx/riptide/internal/theme"
)

const (
	historyLimit        = 10
	historySideMinWidth = 112
)

func historyBlock(t apptheme.Theme, runs []db.TestRun, width int, unit unitMode) string {
	width = max(width, 32)
	bg := t.Surface()
	ink := t.InkColor()
	innerW := max(width-4, 26)

	fg := func(c lipgloss.TerminalColor, bold bool) lipgloss.Style {
		s := lipgloss.NewStyle().Foreground(c).Background(bg)
		if bold {
			s = s.Bold(true)
		}
		return s
	}
	sp := lipgloss.NewStyle().Background(bg).Render(" ")

	title := chip(t.AccentLat, ink, "Recent tests")
	unitPill := chip(t.AccentDL, ink, unit.label())

	var body []string
	body = append(body, fillLine(innerW, bg, title, sp, unitPill, sp, fg(t.Muted, false).Render("latest 10")))
	body = append(body, fillLine(innerW, bg, fg(t.Border, false).Render(strings.Repeat("─", innerW))))

	whenW := 10
	rateW := 7
	pingW := 5
	if innerW >= 48 {
		whenW = 11
		rateW = 8
		pingW = 6
	}
	nameW := max(innerW-whenW-rateW*2-pingW-2, 8)

	if len(runs) == 0 {
		body = append(body, fillLine(innerW, bg, fg(t.Muted, false).Render("No runs yet — finish a test or press s.")))
	} else {
		ulab := unit.short()
		body = append(body, fillLine(innerW, bg,
			fg(t.Muted, true).Render("  "+padRight("when", whenW)),
			fg(t.Muted, true).Render(padRight("name", nameW)),
			fg(t.Muted, true).Render(padLeft("↓"+ulab, rateW)),
			fg(t.Muted, true).Render(padLeft("↑"+ulab, rateW)),
			fg(t.Muted, true).Render(padLeft("ping", pingW)),
		))
		for i, r := range runs {
			if i >= historyLimit {
				break
			}
			marker := "  "
			if i == 0 {
				marker = "▸ "
			}
			when := padRight(db.FormatWhen(r.CreatedAt), whenW)
			name := padRight(truncate(r.Name, nameW-1), nameW)
			dl := padLeft(unit.formatCompact(r.DownloadMbps), rateW)
			ul := padLeft(unit.formatCompact(r.UploadMbps), rateW)
			pg := padLeft(fmt.Sprintf("%.0f", r.PingMs), pingW)
			body = append(body, fillLine(innerW, bg,
				fg(t.AccentDL, i == 0).Render(marker),
				fg(t.Muted, false).Render(when),
				fg(t.Foreground, i == 0).Render(name),
				fg(t.Download, i == 0).Render(dl),
				fg(t.Upload, i == 0).Render(ul),
				fg(t.Latency, false).Render(pg),
			))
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

func averageBlock(t apptheme.Theme, avg db.Averages, unit unitMode, width int) string {
	width = max(width, 32)
	bg := t.Surface()
	ink := t.InkColor()
	innerW := max(width-4, 26)

	fg := func(c lipgloss.TerminalColor, bold bool) lipgloss.Style {
		s := lipgloss.NewStyle().Foreground(c).Background(bg)
		if bold {
			s = s.Bold(true)
		}
		return s
	}
	sp := lipgloss.NewStyle().Background(bg).Render(" ")

	var body []string
	body = append(body, fillLine(innerW, bg, chip(t.AccentHL, ink, "Average"), sp, fg(t.Muted, false).Render("all saved runs")))
	body = append(body, fillLine(innerW, bg, fg(t.Border, false).Render(strings.Repeat("─", innerW))))

	if avg.Count == 0 {
		body = append(body, fillLine(innerW, bg, fg(t.Muted, false).Render("Complete a test to track your baseline.")))
	} else {
		dl := unit.formatCompact(avg.DownloadMbps)
		ul := unit.formatCompact(avg.UploadMbps)
		pg := fmt.Sprintf("%.0f ms", avg.PingMs)
		sep := fg(t.Border, false).Render("  ·  ")
		body = append(body, fillLine(innerW, bg,
			fg(t.Download, true).Render("↓ "+dl),
			sep,
			fg(t.Upload, true).Render("↑ "+ul),
			sep,
			fg(t.Latency, true).Render("◷ "+pg),
		))
		body = append(body, fillLine(innerW, bg, fg(t.Muted, false).Render(
			fmt.Sprintf("across %d run%s (%s)", avg.Count, plural(avg.Count), unit.label()),
		)))
	}

	return lipgloss.NewStyle().
		Border(lipgloss.RoundedBorder()).
		BorderForeground(t.Border).
		Background(bg).
		Padding(0, 1).
		Width(width).
		Render(strings.Join(body, "\n"))
}

func qualityBlock(t apptheme.Theme, dl, ul, ping float64, hasData bool, width int) string {
	width = max(width, 32)
	bg := t.Surface()
	ink := t.InkColor()
	innerW := max(width-4, 26)

	fg := func(c lipgloss.TerminalColor, bold bool) lipgloss.Style {
		s := lipgloss.NewStyle().Foreground(c).Background(bg)
		if bold {
			s = s.Bold(true)
		}
		return s
	}
	sp := lipgloss.NewStyle().Background(bg).Render(" ")

	var body []string
	body = append(body, fillLine(innerW, bg, chip(t.AccentLat, ink, "Good for"), sp, fg(t.Muted, false).Render("real-world readiness")))
	body = append(body, fillLine(innerW, bg, fg(t.Border, false).Render(strings.Repeat("─", innerW))))

	if !hasData {
		body = append(body, fillLine(innerW, bg, fg(t.Muted, false).Render("Finish a test to grade activities.")))
		return lipgloss.NewStyle().
			Border(lipgloss.RoundedBorder()).
			BorderForeground(t.Border).
			Background(bg).
			Padding(0, 1).
			Width(width).
			Render(strings.Join(body, "\n"))
	}

	nameW := max(innerW-11, 10)
	for _, a := range []string{"gaming", "4k", "2k", "1080p", "calls"} {
		label, col := gradeActivity(t, dl, ul, ping, a)
		sym := "✗"
		switch label {
		case "Perfect", "Good":
			sym = "✓"
		case "Fair":
			sym = "~"
		}
		body = append(body, fillLine(innerW, bg,
			fg(col, true).Render(sym+" "),
			fg(t.Foreground, false).Render(padRight(activityLabel(a), nameW)),
			fg(col, true).Render(padLeft(label, 9)),
		))
	}

	body = append(body, fillLine(innerW, bg, fg(t.Border, false).Render(strings.Repeat("─", innerW))))
	body = append(body, fillLine(innerW, bg, fg(t.Muted, true).Render("Estimated transfer times")))

	labelW := max(innerW-13, 10)
	type est struct {
		dir   string
		label string
		gb    float64
		speed float64
		col   lipgloss.TerminalColor
	}
	for _, e := range []est{
		{"↓", "100 GB game", 100, dl, t.Download},
		{"↓", "25 GB 4K movie", 25, dl, t.Download},
		{"↑", "1 GB file", 1, ul, t.Upload},
		{"↑", "10 GB backup", 10, ul, t.Upload},
	} {
		if e.speed <= 0 {
			continue
		}
		body = append(body, fillLine(innerW, bg,
			fg(e.col, true).Render(e.dir+" "),
			fg(t.Foreground, false).Render(padRight(e.label, labelW)),
			fg(t.Muted, false).Render(padLeft("≈ "+estimateDuration(e.gb, e.speed), 11)),
		))
	}

	return lipgloss.NewStyle().
		Border(lipgloss.RoundedBorder()).
		BorderForeground(t.Border).
		Background(bg).
		Padding(0, 1).
		Width(width).
		Render(strings.Join(body, "\n"))
}

func plural(n int) string {
	if n == 1 {
		return ""
	}
	return "s"
}

func estimateDuration(gb, mbps float64) string {
	if mbps <= 0 {
		return "—"
	}
	secs := (gb * 1e9) / (mbps * 125_000)
	switch {
	case secs < 1:
		return "<1s"
	case secs < 60:
		return fmt.Sprintf("%.0fs", secs)
	case secs < 3600:
		m, s := int(secs)/60, int(secs)%60
		if s == 0 {
			return fmt.Sprintf("%dm", m)
		}
		return fmt.Sprintf("%dm %ds", m, s)
	case secs < 86400:
		h, m := int(secs)/3600, (int(secs)/60)%60
		if m == 0 {
			return fmt.Sprintf("%dh", h)
		}
		return fmt.Sprintf("%dh %dm", h, m)
	default:
		d, h := int(secs)/86400, (int(secs)/3600)%24
		if h == 0 {
			return fmt.Sprintf("%dd", d)
		}
		return fmt.Sprintf("%dd %dh", d, h)
	}
}

func activityLabel(a string) string {
	switch a {
	case "gaming":
		return "Gaming"
	case "4k":
		return "4K video"
	case "2k":
		return "2K video"
	case "1080p":
		return "1080p video"
	case "calls":
		return "Video calls"
	default:
		return a
	}
}

func gradeActivity(t apptheme.Theme, dl, ul, ping float64, kind string) (string, lipgloss.TerminalColor) {
	bad := t.DangerColor()
	switch kind {
	case "gaming":
		switch {
		case ping <= 20 && dl >= 10:
			return "Perfect", t.Highlight
		case ping <= 50 && dl >= 10:
			return "Good", t.Download
		case ping <= 100:
			return "Fair", t.Upload
		default:
			return "Bad", bad
		}
	case "4k":
		switch {
		case dl >= 50:
			return "Perfect", t.Highlight
		case dl >= 25:
			return "Good", t.Download
		case dl >= 15:
			return "Fair", t.Upload
		default:
			return "Bad", bad
		}
	case "2k":
		switch {
		case dl >= 30:
			return "Perfect", t.Highlight
		case dl >= 15:
			return "Good", t.Download
		case dl >= 8:
			return "Fair", t.Upload
		default:
			return "Bad", bad
		}
	case "1080p":
		switch {
		case dl >= 15:
			return "Perfect", t.Highlight
		case dl >= 8:
			return "Good", t.Download
		case dl >= 4:
			return "Fair", t.Upload
		default:
			return "Bad", bad
		}
	case "calls":
		switch {
		case ul >= 10 && dl >= 10:
			return "Perfect", t.Highlight
		case ul >= 4 && dl >= 4:
			return "Good", t.Download
		case ul >= 2 && dl >= 2:
			return "Fair", t.Upload
		default:
			return "Bad", bad
		}
	}
	return "—", t.Muted
}

// saveRunMsg requests saving a new run (or renaming an existing one when renameID > 0).
type saveRunMsg struct {
	renameID int64
	run      db.TestRun
}

type savePromptModel struct {
	theme                        apptheme.Theme
	width                        int
	height                       int
	input                        textinput.Model
	kind                         string
	renameID                     int64
	dl, ul, ping, dlPeak, ulPeak float64
	server                       string
	active                       bool
}

func newSavePrompt(theme apptheme.Theme, kind string) savePromptModel {
	ti := textinput.New()
	ti.Placeholder = "Name this run…"
	ti.CharLimit = 48
	ti.Width = 40
	ti.Prompt = "› "
	return savePromptModel{theme: theme, input: ti, kind: kind}
}

func (s *savePromptModel) styleInput() {
	bg := s.theme.Surface()
	s.input.PromptStyle = lipgloss.NewStyle().Foreground(s.theme.AccentHL).Background(bg).Bold(true)
	s.input.TextStyle = lipgloss.NewStyle().Foreground(s.theme.Foreground).Background(bg)
	s.input.PlaceholderStyle = lipgloss.NewStyle().Foreground(s.theme.Muted).Background(bg)
	s.input.Cursor.Style = lipgloss.NewStyle().Foreground(s.theme.Download).Background(bg)
	s.input.Cursor.TextStyle = lipgloss.NewStyle().Foreground(s.theme.Foreground).Background(bg)
}

func (s *savePromptModel) open(renameID int64, dl, ul, ping, dlPeak, ulPeak float64, server string) {
	s.renameID = renameID
	s.dl, s.ul, s.ping = dl, ul, ping
	s.dlPeak, s.ulPeak = dlPeak, ulPeak
	s.server = server
	s.styleInput()
	s.input.SetValue(db.AutoName(s.kind, time.Now()))
	s.input.CursorEnd()
	s.input.Focus()
	s.active = true
}

func (s *savePromptModel) close() {
	s.active = false
	s.input.Blur()
}

func (s *savePromptModel) Update(msg tea.Msg) tea.Cmd {
	if !s.active {
		return nil
	}
	if key, ok := msg.(tea.KeyMsg); ok {
		switch key.String() {
		case "esc":
			s.close()
			return nil
		case "enter":
			name := strings.TrimSpace(s.input.Value())
			if name == "" {
				name = db.AutoName(s.kind, time.Now())
			}
			run := db.TestRun{
				Name:         name,
				Kind:         s.kind,
				DownloadMbps: s.dl,
				UploadMbps:   s.ul,
				PingMs:       s.ping,
				DownloadPeak: s.dlPeak,
				UploadPeak:   s.ulPeak,
				Server:       s.server,
				CreatedAt:    time.Now(),
			}
			id := s.renameID
			s.close()
			return func() tea.Msg { return saveRunMsg{renameID: id, run: run} }
		}
	}
	var cmd tea.Cmd
	s.input, cmd = s.input.Update(msg)
	return cmd
}

func (s *savePromptModel) View() string {
	if !s.active {
		return ""
	}
	s.styleInput()

	bg := s.theme.Surface()
	ink := s.theme.InkColor()
	const innerW = 46

	fg := func(c lipgloss.TerminalColor, bold bool) lipgloss.Style {
		st := lipgloss.NewStyle().Foreground(c).Background(bg)
		if bold {
			st = st.Bold(true)
		}
		return st
	}

	heading := "Save test run"
	if s.renameID > 0 {
		heading = "Rename test run"
	}

	s.input.Width = innerW - 4
	inputView := lipgloss.NewStyle().Background(bg).Render(s.input.View())
	inputLine := lipgloss.PlaceHorizontal(innerW, lipgloss.Left, inputView, lipgloss.WithWhitespaceBackground(bg))

	body := []string{
		fillLine(innerW, bg, chip(s.theme.AccentHL, ink, heading)),
		fillLine(innerW, bg, ""),
		fillLine(innerW, bg,
			fg(s.theme.Download, true).Render("↓ "+unitAuto.formatCompact(s.dl)+" Mbps"),
			fg(s.theme.Muted, false).Render("   "),
			fg(s.theme.Upload, true).Render("↑ "+unitAuto.formatCompact(s.ul)+" Mbps"),
			fg(s.theme.Muted, false).Render("   "),
			fg(s.theme.Latency, true).Render(fmt.Sprintf("◷ %.0f ms", s.ping)),
		),
		fillLine(innerW, bg, ""),
		inputLine,
		fillLine(innerW, bg, ""),
		fillLine(innerW, bg, fg(s.theme.Muted, false).Render("enter confirm  ·  esc cancel")),
	}

	panel := lipgloss.NewStyle().
		Border(lipgloss.RoundedBorder()).
		BorderForeground(s.theme.AccentHL).
		Background(bg).
		Padding(1, 2).
		Width(innerW + 4).
		Render(strings.Join(body, "\n"))

	return apptheme.PaintScreen(s.theme, s.width, s.height, panel)
}
