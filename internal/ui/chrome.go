package ui

import (
	"fmt"
	"math"
	"strings"
	"unicode"

	"github.com/charmbracelet/lipgloss"

	apptheme "github.com/Foxemsx/riptide/internal/theme"
)

// unitMode selects how speed values are formatted.
type unitMode int

const (
	unitAuto unitMode = iota // Mbps (or Gbps >= 1000)
	unitKB
	unitMB
	unitGB
)

func (u unitMode) label() string {
	switch u {
	case unitKB:
		return "KB/s"
	case unitMB:
		return "MB/s"
	case unitGB:
		return "GB/s"
	default:
		return "Mbps"
	}
}

func (u unitMode) short() string {
	switch u {
	case unitKB:
		return "KB"
	case unitMB:
		return "MB"
	case unitGB:
		return "GB"
	default:
		return "Mb"
	}
}

func (u unitMode) formatValue(mbps float64) (string, string) {
	switch u {
	case unitKB:
		return fmt.Sprintf("%7.1f", mbps*125), "KB/s"
	case unitMB:
		return fmt.Sprintf("%7.2f", mbps*0.125), "MB/s"
	case unitGB:
		return fmt.Sprintf("%7.3f", mbps*0.000125), "GB/s"
	default:
		if mbps >= 1000 {
			return fmt.Sprintf("%6.2f", mbps/1000.0), "Gbps"
		}
		return fmt.Sprintf("%6.1f", mbps), "Mbps"
	}
}

func (u unitMode) formatPeak(mbps float64) string {
	num, suf := u.formatValue(mbps)
	return strings.TrimSpace(num) + " " + suf
}

func (u unitMode) formatCompact(mbps float64) string {
	if mbps <= 0 {
		return "—"
	}
	switch u {
	case unitKB:
		v := mbps * 125
		if v >= 10000 {
			return fmt.Sprintf("%.0fk", v/1000)
		}
		return fmt.Sprintf("%.0f", v)
	case unitMB:
		v := mbps * 0.125
		if v >= 100 {
			return fmt.Sprintf("%.0f", v)
		}
		if v >= 10 {
			return fmt.Sprintf("%.1f", v)
		}
		return fmt.Sprintf("%.2f", v)
	case unitGB:
		v := mbps * 0.000125
		if v >= 1 {
			return fmt.Sprintf("%.2f", v)
		}
		return fmt.Sprintf("%.3f", v)
	default:
		if mbps >= 1000 {
			return fmt.Sprintf("%.1fG", mbps/1000)
		}
		if mbps >= 100 {
			return fmt.Sprintf("%.0f", mbps)
		}
		return fmt.Sprintf("%.1f", mbps)
	}
}

func formatBytes(n uint64) string {
	const (
		kb = 1024.0
		mb = kb * 1024
		gb = mb * 1024
	)
	v := float64(n)
	switch {
	case v >= gb:
		return fmt.Sprintf("%.2f GB", v/gb)
	case v >= mb:
		return fmt.Sprintf("%.1f MB", v/mb)
	case v >= kb:
		return fmt.Sprintf("%.0f KB", v/kb)
	default:
		return fmt.Sprintf("%d B", n)
	}
}

// fillLine joins parts on a continuous single-line background of exact width.
func fillLine(width int, bg lipgloss.TerminalColor, parts ...string) string {
	return lipgloss.NewStyle().
		Width(width).
		Background(bg).
		Inline(true).
		Render(strings.Join(parts, ""))
}

func chip(bg, fg lipgloss.TerminalColor, text string) string {
	return lipgloss.NewStyle().
		Foreground(fg).
		Background(bg).
		Bold(true).
		Padding(0, 1).
		Render(text)
}

func subtleChip(surface, fg lipgloss.TerminalColor, text string) string {
	return lipgloss.NewStyle().
		Foreground(fg).
		Background(surface).
		Bold(true).
		Padding(0, 1).
		Render(text)
}

type keyHint struct {
	key   string
	label string
}

func renderKeyBar(t apptheme.Theme, items ...keyHint) string {
	bg := t.AppBg
	sp := lipgloss.NewStyle().Background(bg).Render("  ")
	sep := lipgloss.NewStyle().Foreground(t.Border).Background(bg).Render("·")
	keyStyle := lipgloss.NewStyle().Foreground(t.Highlight).Background(bg).Bold(true)
	lblStyle := lipgloss.NewStyle().Foreground(t.Muted).Background(bg)

	parts := make([]string, 0, len(items)*2)
	for i, it := range items {
		if i > 0 {
			parts = append(parts, sp+sep+sp)
		}
		parts = append(parts, keyStyle.Render(it.key)+lipgloss.NewStyle().Background(bg).Render(" ")+lblStyle.Render(it.label))
	}
	return strings.Join(parts, "")
}

func displayVer(v string) string {
	v = strings.TrimSpace(plainText(v))
	if v == "" {
		return "dev"
	}
	if !strings.HasPrefix(v, "v") && v != "dev" {
		return "v" + v
	}
	return v
}

// hyperlink wraps text in an OSC 8 clickable terminal link.
func hyperlink(url, text string) string {
	if !allowedLink(url) {
		return text
	}
	return "\x1b]8;;" + url + "\x1b\\" + text + "\x1b]8;;\x1b\\"
}

func center(s string, w int) string {
	if w <= 0 {
		return s
	}
	lines := strings.Split(s, "\n")
	out := make([]string, len(lines))
	for i, l := range lines {
		vis := lipgloss.Width(l)
		if vis >= w {
			out[i] = l
			continue
		}
		pad := (w - vis) / 2
		out[i] = strings.Repeat(" ", pad) + l
	}
	return strings.Join(out, "\n")
}

func truncate(s string, w int) string {
	s = plainText(s)
	if w <= 1 {
		return ""
	}
	if lipgloss.Width(s) <= w {
		return s
	}
	r := []rune(s)
	for len(r) > 0 {
		cand := string(r) + "…"
		if lipgloss.Width(cand) <= w {
			return cand
		}
		r = r[:len(r)-1]
	}
	return "…"
}

// Network, process, filesystem and persisted labels are data, not terminal
// markup. Bound before width calculations (including for legacy databases).
func plainText(s string) string {
	var b strings.Builder
	for _, r := range s {
		if b.Len() >= 512 {
			break
		}
		if unicode.IsPrint(r) {
			b.WriteRune(r)
		}
	}
	return b.String()
}

func padRight(s string, w int) string {
	vis := lipgloss.Width(s)
	if vis >= w {
		return truncate(s, w)
	}
	return s + strings.Repeat(" ", w-vis)
}

func padLeft(s string, w int) string {
	vis := lipgloss.Width(s)
	if vis >= w {
		return truncate(s, w)
	}
	return strings.Repeat(" ", w-vis) + s
}

var logoLines = []string{
	"██████╗ ██╗██████╗ ████████╗██╗██████╗ ███████╗",
	"██╔══██╗██║██╔══██╗╚══██╔══╝██║██╔══██╗██╔════╝",
	"██████╔╝██║██████╔╝   ██║   ██║██║  ██║█████╗  ",
	"██╔══██╗██║██╔═══╝    ██║   ██║██║  ██║██╔══╝  ",
	"██║  ██║██║██║        ██║   ██║██████╔╝███████╗",
	"╚═╝  ╚═╝╚═╝╚═╝        ╚═╝   ╚═╝╚═════╝ ╚══════╝",
}

// renderBrandHeader draws the themed RIPTIDE wordmark with a subtle wave shimmer
// and gradient rule underneath.
func renderBrandHeader(t apptheme.Theme, tagline string, phase float64) string {
	bg := t.AppBg
	low := t.GraphDownBottom
	mid := t.AccentDL
	high := apptheme.Blend(t.AccentDL, lipgloss.Color("#ffffff"), 0.55)

	rows := make([]string, len(logoLines))
	for i, line := range logoLines {
		rowFrac := float64(i) / float64(len(logoLines)-1)
		// Gentle traveling wave shimmer across the vertical gradient.
		shimmer := 0.08 * math.Sin(phase*2*math.Pi+rowFrac*2.2)
		pos := clamp01(rowFrac + shimmer)

		var col lipgloss.Color
		if pos < 0.55 {
			col = apptheme.Blend(low, mid, pos/0.55)
		} else {
			col = apptheme.Blend(mid, high, (pos-0.55)/0.45)
		}
		rows[i] = lipgloss.NewStyle().Foreground(col).Background(bg).Bold(true).Render(line)
	}
	logo := lipgloss.JoinVertical(lipgloss.Left, rows...)

	wave := renderWaveDivider(t, 42, phase)
	tag := lipgloss.NewStyle().Foreground(t.Muted).Background(bg).Render(tagline)

	return lipgloss.JoinVertical(lipgloss.Center, logo, wave, tag)
}

func renderWaveDivider(t apptheme.Theme, width int, phase float64) string {
	bg := t.AppBg
	var b strings.Builder
	for i := range width {
		x := float64(i) / float64(max(width-1, 1))
		// Fade edges smoothly into the background.
		edge := math.Sin(x * math.Pi)
		crest := 0.5 + 0.5*math.Sin(x*4*math.Pi-phase*2*math.Pi)
		col := apptheme.DimToBg(apptheme.Blend(t.GraphDownBottom, t.AccentDL, crest), bg, 0.25+0.75*edge)
		ch := "─"
		if crest > 0.78 && edge > 0.4 {
			ch = "━"
		}
		b.WriteString(lipgloss.NewStyle().Foreground(col).Background(bg).Render(ch))
	}
	return b.String()
}

// renderCompactBar draws a sleek single-line top bar used in compact mode or
// short terminals.
func renderCompactBar(t apptheme.Theme, section, tagline string) string {
	bg := t.AppBg
	brand := chip(t.AccentDL, t.InkColor(), "≈ RIPTIDE")
	sp := lipgloss.NewStyle().Background(bg).Render("  ")

	var parts []string
	parts = append(parts, brand)
	if section != "" {
		parts = append(parts, sp, lipgloss.NewStyle().Foreground(t.Foreground).Background(bg).Bold(true).Render(section))
	}
	if tagline != "" {
		parts = append(parts, sp, lipgloss.NewStyle().Foreground(t.Muted).Background(bg).Render(tagline))
	}
	return strings.Join(parts, "")
}

func clamp01(v float64) float64 {
	if v < 0 {
		return 0
	}
	if v > 1 {
		return 1
	}
	return v
}

type helpBinding struct {
	keys   string
	action string
}

func renderHelpPanel(t apptheme.Theme, title string, bindings []helpBinding, width, height int) string {
	const (
		innerW = 46
		keyCol = 12
	)
	bg := t.Surface()
	ink := t.InkColor()

	plain := lipgloss.NewStyle().Background(bg)
	fg := func(c lipgloss.TerminalColor, bold bool) lipgloss.Style {
		s := lipgloss.NewStyle().Foreground(c).Background(bg)
		if bold {
			s = s.Bold(true)
		}
		return s
	}

	titleChip := chip(t.AccentHL, ink, title)
	row := func(keys, action string) string {
		k := chip(t.AccentDL, ink, keys)
		pad := max(keyCol-lipgloss.Width(k), 1)
		return fillLine(innerW, bg,
			k,
			plain.Render(strings.Repeat(" ", pad)),
			fg(t.Foreground, false).Render(action),
		)
	}

	var nav, controls []helpBinding
	for _, b := range bindings {
		k := strings.ToLower(b.keys)
		if strings.Contains(k, "esc") || k == "q" || k == "?" || k == "m" {
			nav = append(nav, b)
		} else {
			controls = append(controls, b)
		}
	}

	var body []string
	body = append(body, fillLine(innerW, bg, titleChip))
	body = append(body, fillLine(innerW, bg, ""))
	body = append(body, fillLine(innerW, bg, fg(t.Download, true).Render("Navigation")))
	body = append(body, fillLine(innerW, bg, fg(t.Border, false).Render(strings.Repeat("─", innerW))))
	for _, b := range nav {
		body = append(body, row(b.keys, b.action))
	}
	if len(controls) > 0 {
		body = append(body, fillLine(innerW, bg, ""))
		body = append(body, fillLine(innerW, bg, fg(t.Download, true).Render("Controls")))
		body = append(body, fillLine(innerW, bg, fg(t.Border, false).Render(strings.Repeat("─", innerW))))
		for _, b := range controls {
			body = append(body, row(b.keys, b.action))
		}
	}
	body = append(body, fillLine(innerW, bg, ""))
	body = append(body, fillLine(innerW, bg, fg(t.Muted, false).Render("Press ? or esc to close help  ·  m for menu")))

	panel := lipgloss.NewStyle().
		Border(lipgloss.RoundedBorder()).
		BorderForeground(t.AccentHL).
		Background(bg).
		Padding(1, 2).
		Width(innerW + 4).
		Render(strings.Join(body, "\n"))

	return apptheme.PaintScreen(t, width, height, panel)
}
