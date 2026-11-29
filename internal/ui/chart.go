package ui

import (
	"math"
	"strings"

	"github.com/charmbracelet/lipgloss"

	apptheme "github.com/Foxemsx/riptide/internal/theme"
)

var barRamp = []rune{' ', '▁', '▂', '▃', '▄', '▅', '▆', '▇', '█'}

// graph renders a live high-resolution vertical area chart with eighth-block
// precision, theme-aware shading, horizontal gridlines, and a peak spark.
type graph struct {
	width  int
	height int
	data   []float64
	bottom lipgloss.Color
	top    lipgloss.Color
	bg     lipgloss.Color
}

func newGraph(width, height int, bottom, top, bg lipgloss.Color) *graph {
	return &graph{
		width:  width,
		height: height,
		bottom: bottom,
		top:    top,
		bg:     bg,
	}
}

func (g *graph) setPalette(bottom, top, bg lipgloss.Color) {
	g.bottom = bottom
	g.top = top
	g.bg = bg
}

func (g *graph) push(v float64) {
	if v < 0 {
		v = 0
	}
	g.data = append(g.data, v)
	if len(g.data) > g.width {
		g.data = g.data[len(g.data)-g.width:]
	}
}

func (g *graph) setWidth(w int) {
	if w < 1 {
		w = 1
	}
	g.width = w
	if len(g.data) > g.width {
		g.data = g.data[len(g.data)-g.width:]
	}
}

func (g *graph) clear() {
	g.data = nil
}

// ScaleMax returns the current Y-axis ceiling used for rendering (0 when empty).
func (g *graph) ScaleMax() float64 {
	var mx float64
	for _, v := range g.data {
		if v > mx {
			mx = v
		}
	}
	if mx < 1e-9 {
		return 0
	}
	return mx * 1.12
}

func (g *graph) canvasBg() lipgloss.Color {
	if g.bg != "" {
		return g.bg
	}
	return lipgloss.Color("#191a1b")
}

func (g *graph) View() string {
	if g.width <= 0 || g.height <= 0 {
		return ""
	}
	scale := g.ScaleMax()
	if scale <= 0 {
		return g.renderEmpty()
	}

	var mx float64
	peakIdx := 0
	for i, v := range g.data {
		if v > mx {
			mx = v
			peakIdx = i
		}
	}

	bg := g.canvasBg()
	offset := max(g.width-len(g.data), 0)
	totalEighths := g.height * 8

	levels := make([]int, g.width)
	peakCol := -1
	liveCol := -1
	for col := range g.width {
		di := col - offset
		if di < 0 || di >= len(g.data) {
			continue
		}
		liveCol = col
		v := g.data[di]
		if v <= 0 {
			continue
		}
		lv := int(math.Round(v / scale * float64(totalEighths)))
		lv = max(1, min(lv, totalEighths))
		levels[col] = lv
		if di == peakIdx {
			peakCol = col
		}
	}

	gridRow := g.gridRows()
	peakRow := -1
	if peakCol >= 0 && levels[peakCol] > 0 {
		fromBottom := (levels[peakCol] - 1) / 8
		peakRow = g.height - 1 - fromBottom
	}

	gridStyle := lipgloss.NewStyle().Foreground(apptheme.DimToBg(g.bottom, bg, 0.30)).Background(bg)
	peakLineStyle := lipgloss.NewStyle().Foreground(apptheme.DimToBg(g.top, bg, 0.38)).Background(bg)
	blankStyle := lipgloss.NewStyle().Background(bg)

	rows := make([]string, g.height)
	for row := range g.height {
		rowBase := (g.height - 1 - row) * 8
		t := easeOutQuad(float64(g.height-row) / float64(g.height))
		rowColor := apptheme.Blend(g.bottom, g.top, t)

		var b strings.Builder
		b.Grow(g.width * 24)
		for col := range g.width {
			lv := levels[col]
			age := g.ageFactor(col)

			switch {
			case lv >= rowBase+8:
				c := apptheme.DimToBg(rowColor, bg, age)
				if col == peakCol && row == peakRow {
					c = peakSpark(g.top)
				} else if col == liveCol {
					c = apptheme.Blend(c, g.top, 0.25)
				}
				b.WriteString(lipgloss.NewStyle().Foreground(c).Background(bg).Render("█"))

			case lv > rowBase:
				partial := min(lv-rowBase, 8)
				c := apptheme.DimToBg(rowColor, bg, age)
				if col == peakCol || col == liveCol {
					c = peakSpark(g.top)
				} else {
					c = apptheme.DimToBg(apptheme.Blend(c, g.top, 0.35), bg, age)
				}
				b.WriteString(lipgloss.NewStyle().Foreground(c).Background(bg).Render(string(barRamp[partial])))

			default:
				switch {
				case row == peakRow && col%2 == 1:
					b.WriteString(peakLineStyle.Render("·"))
				case gridRow[row] && col%3 == 0:
					b.WriteString(gridStyle.Render("·"))
				default:
					b.WriteString(blankStyle.Render(" "))
				}
			}
		}
		rows[row] = b.String()
	}
	return strings.Join(rows, "\n")
}

func (g *graph) renderEmpty() string {
	bg := g.canvasBg()
	gridStyle := lipgloss.NewStyle().Foreground(apptheme.DimToBg(g.bottom, bg, 0.24)).Background(bg)
	blank := lipgloss.NewStyle().Background(bg).Render(" ")
	gridRow := g.gridRows()

	rows := make([]string, g.height)
	for row := range g.height {
		if !gridRow[row] {
			rows[row] = lipgloss.NewStyle().Background(bg).Render(strings.Repeat(" ", g.width))
			continue
		}
		var b strings.Builder
		for col := range g.width {
			if col%3 == 0 {
				b.WriteString(gridStyle.Render("·"))
			} else {
				b.WriteString(blank)
			}
		}
		rows[row] = b.String()
	}
	return strings.Join(rows, "\n")
}

func (g *graph) gridRows() []bool {
	rows := make([]bool, g.height)
	for _, frac := range []float64{0.25, 0.5, 0.75} {
		fromBottom := int(math.Round(frac * float64(g.height-1)))
		row := g.height - 1 - fromBottom
		if row >= 0 && row < g.height {
			rows[row] = true
		}
	}
	return rows
}

func (g *graph) ageFactor(col int) float64 {
	if g.width <= 1 {
		return 1
	}
	t := float64(col) / float64(g.width-1)
	return 0.52 + 0.48*t
}

func peakSpark(top lipgloss.Color) lipgloss.Color {
	return apptheme.Blend(top, lipgloss.Color("#f0f6fc"), 0.55)
}

func easeOutQuad(t float64) float64 {
	t = clamp01(t)
	return 1 - (1-t)*(1-t)
}
