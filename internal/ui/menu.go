package ui

import (
	"context"
	"fmt"
	"math"
	"strings"
	"time"

	"github.com/charmbracelet/bubbles/spinner"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"

	apptheme "github.com/Foxemsx/riptide/internal/theme"
	"github.com/Foxemsx/riptide/internal/update"
)

const (
	menuGridMinWidth = 82
	menuTickInterval = 60 * time.Millisecond
)

type screenID int

const (
	screenMenu screenID = iota
	screenTest
	screenMonitor
	screenSettings
	screenExit
)

type menuItem struct {
	title    string
	subtitle string
	screen   screenID
	hotkey   string
	features []string
	badge    string
}

type updateCheckMsg struct{ result update.Result }
type menuTickMsg struct{ generation uint64 }

type updateStatus int

const (
	updateChecking updateStatus = iota
	updateReady
	updateFailed
)

type boxRect struct{ x, y, w, h int }

type menuModel struct {
	theme   apptheme.Theme
	compact bool
	width   int
	height  int
	cursor  int
	hovered int
	phase   float64
	spinner spinner.Model
	items   []menuItem

	version       string
	updateStatus  updateStatus
	updateRes     update.Result
	chipHover     bool
	checked       bool
	generation    uint64
	browserFailed bool

	// Cached hitboxes from the last render so mouse interaction matches visual layout.
	cardRects  []boxRect
	updateRect boxRect
}

func newMenuModel(theme apptheme.Theme, compact bool, version string) *menuModel {
	s := spinner.New()
	s.Spinner = spinner.MiniDot
	s.Style = lipgloss.NewStyle().Foreground(theme.Highlight)
	if version == "" {
		version = "dev"
	}
	return &menuModel{
		theme:        theme,
		compact:      compact,
		cursor:       0,
		hovered:      -1,
		spinner:      s,
		version:      version,
		updateStatus: updateChecking,
		updateRes: update.Result{
			Current: version,
			OpenURL: update.RepoURL,
		},
		items: []menuItem{
			{
				title:    "Speed Test",
				subtitle: "Download, upload & latency",
				screen:   screenTest,
				hotkey:   "1",
				features: []string{"Parallel multi-stream phases", "Auto-saved history & averages", "Streaming & gaming verdict"},
				badge:    "ONE-SHOT",
			},
			{
				title:    "Bandwidth",
				subtitle: "Live OS traffic monitor",
				screen:   screenMonitor,
				hotkey:   "2",
				features: []string{"Real interface throughput", "Session peaks, totals & ping", "Active network apps view"},
				badge:    "LIVE",
			},
			{
				title:    "Settings",
				subtitle: "Themes, data & project info",
				screen:   screenSettings,
				hotkey:   "3",
				features: []string{fmt.Sprintf("%d built-in color themes", len(apptheme.All)), "Live theme preview & search", "Reset history & uninstall info"},
				badge:    "CONFIG",
			},
			{
				title:    "Exit",
				subtitle: "Quit riptide cleanly",
				screen:   screenExit,
				hotkey:   "4",
				features: []string{"Stops active probes cleanly", "Restores terminal palette", "See you next wave"},
				badge:    "QUIT",
			},
		},
	}
}

func (m *menuModel) Init() tea.Cmd {
	return m.resume()
}

func (m *menuModel) resume() tea.Cmd {
	m.generation++
	return tea.Batch(m.spinner.Tick, m.tickCmd(), m.ensureUpdateCheck())
}

func (m *menuModel) ensureUpdateCheck() tea.Cmd {
	if m.checked {
		return nil
	}
	m.checked = true
	return m.checkUpdateCmd()
}

func (m *menuModel) checkUpdateCmd() tea.Cmd {
	ver := m.version
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), 6*time.Second)
		defer cancel()
		return updateCheckMsg{result: update.Check(ctx, ver)}
	}
}

func (m *menuModel) tickCmd() tea.Cmd {
	gen := m.generation
	return tea.Tick(menuTickInterval, func(time.Time) tea.Msg { return menuTickMsg{gen} })
}

func (m *menuModel) Update(msg tea.Msg) (tea.Cmd, bool) {
	switch msg := msg.(type) {
	case tea.KeyMsg:
		switch msg.String() {
		case "q", "ctrl+c", "esc":
			return tea.Quit, true
		case "left", "h":
			m.move(-1)
		case "right", "l":
			m.move(1)
		case "up", "k":
			m.moveVertical(-1)
		case "down", "j":
			m.moveVertical(1)
		case "1", "2", "3", "4":
			for i, it := range m.items {
				if it.hotkey == msg.String() {
					m.cursor = i
					return m.selectCurrent()
				}
			}
		case "enter", " ":
			return m.selectCurrent()
		case "g":
			return m.openUpdateLink(), false
		}
	case tea.WindowSizeMsg:
		m.width = msg.Width
		m.height = msg.Height
	case spinner.TickMsg:
		var cmd tea.Cmd
		m.spinner, cmd = m.spinner.Update(msg)
		return cmd, false
	case menuTickMsg:
		if msg.generation != m.generation {
			return nil, false
		}
		m.phase += 0.025
		if m.phase >= 1 {
			m.phase -= 1
		}
		return m.tickCmd(), false
	case updateCheckMsg:
		m.updateRes = msg.result
		if msg.result.Err != nil && msg.result.Latest == "" {
			m.updateStatus = updateFailed
		} else {
			m.updateStatus = updateReady
		}
		if m.updateRes.OpenURL == "" {
			m.updateRes.OpenURL = update.RepoURL
		}
	case browserDone:
		if msg.owner == m {
			m.browserFailed = msg.err != nil
		}
	case tea.MouseMsg:
		switch {
		case msg.Action == tea.MouseActionMotion:
			m.chipHover = pointInRect(msg.X, msg.Y, m.updateRect)
			hit := -1
			for i, r := range m.cardRects {
				if pointInRect(msg.X, msg.Y, r) {
					hit = i
					break
				}
			}
			m.hovered = hit
		case msg.Button == tea.MouseButtonLeft && msg.Action == tea.MouseActionPress:
			if pointInRect(msg.X, msg.Y, m.updateRect) {
				return m.openUpdateLink(), false
			}
			for i, r := range m.cardRects {
				if pointInRect(msg.X, msg.Y, r) {
					m.cursor = i
					m.hovered = -1
					return m.selectCurrent()
				}
			}
		}
	}
	return nil, false
}

func pointInRect(x, y int, r boxRect) bool {
	return r.w > 0 && r.h > 0 && x >= r.x && x < r.x+r.w && y >= r.y && y < r.y+r.h
}

func (m *menuModel) openUpdateLink() tea.Cmd {
	url := m.updateRes.OpenURL
	if url == "" {
		url = update.RepoURL
	}
	return func() tea.Msg {
		return browserDone{m, openURL(url)}
	}
}

func (m *menuModel) move(delta int) {
	m.cursor = (m.cursor + delta + len(m.items)) % len(m.items)
	m.hovered = -1
}

func (m *menuModel) moveVertical(dir int) {
	if m.isGrid() {
		next := m.cursor + dir*2
		if next < 0 {
			next += len(m.items)
		} else if next >= len(m.items) {
			next -= len(m.items)
		}
		m.cursor = next
	} else {
		m.move(dir)
	}
	m.hovered = -1
}

func (m *menuModel) selectCurrent() (tea.Cmd, bool) {
	switch m.items[m.cursor].screen {
	case screenTest:
		return menuSelectCmd(screenTest), false
	case screenMonitor:
		return menuSelectCmd(screenMonitor), false
	case screenSettings:
		return menuSelectCmd(screenSettings), false
	default:
		return tea.Quit, true
	}
}

func (m *menuModel) isGrid() bool {
	w := m.width
	if w <= 0 {
		w = 100
	}
	return w >= menuGridMinWidth
}

func (m *menuModel) useCompactLayout() bool {
	return m.compact || (m.height > 0 && m.height < 33)
}

func (m *menuModel) View() string {
	w, h := m.width, m.height
	if w <= 0 {
		w = 100
	}
	if h <= 0 {
		h = 32
	}
	if w < 50 || h < 16 {
		m.cardRects, m.updateRect = nil, boxRect{}
		items := []string{"Riptide"}
		for i, item := range m.items {
			mark := "  "
			if i == m.cursor {
				mark = "> "
			}
			items = append(items, mark+item.hotkey+" "+item.title)
		}
		return apptheme.PaintScreen(m.theme, w, h, strings.Join(items, "\n"))
	}

	grid := m.isGrid()
	shortCards := h < 27
	gap := 2

	var cardW int
	if grid {
		cardW = min((w-8-gap)/2, 38)
		cardW = max(cardW, 30)
	} else {
		cardW = min(w-6, 52)
		cardW = max(cardW, 30)
	}

	var header string
	if m.useCompactLayout() {
		header = renderCompactBar(m.theme, "", "Measure & monitor your network")
	} else {
		header = renderBrandHeader(m.theme, "Measure & monitor your network from the terminal", m.phase)
	}

	boxes := make([]string, len(m.items))
	for i, it := range m.items {
		boxes[i] = m.renderCard(i, it, cardW, shortCards)
	}

	var cards string
	if grid {
		rowGap := lipgloss.NewStyle().Background(m.theme.AppBg).Width(gap).Render(strings.Repeat(" ", gap))
		row0 := lipgloss.JoinHorizontal(lipgloss.Top, boxes[0], rowGap, boxes[1])
		row1 := lipgloss.JoinHorizontal(lipgloss.Top, boxes[2], rowGap, boxes[3])
		cards = lipgloss.JoinVertical(lipgloss.Center, row0, row1)
	} else {
		cards = lipgloss.JoinVertical(lipgloss.Center, boxes...)
	}

	statusStrip := m.renderStatusStrip(lipgloss.Width(cards))

	hint := renderKeyBar(m.theme,
		keyHint{"←→↑↓", "move"},
		keyHint{"1–4", "pick"},
		keyHint{"enter", "open"},
		keyHint{"g", "github"},
		keyHint{"t", "compact"},
		keyHint{"q", "quit"},
	)

	stack := lipgloss.JoinVertical(lipgloss.Center,
		header,
		"",
		cards,
		"",
		statusStrip,
		"",
		hint,
	)

	// Recompute exact hitboxes from measured dimensions so clicks align accurately.
	m.updateHitboxes(w, h, header, cards, boxes, statusStrip, stack, grid, gap)

	return apptheme.PaintScreen(m.theme, w, h, stack)
}

func (m *menuModel) updateHitboxes(w, h int, header, cards string, boxes []string, statusStrip, stack string, grid bool, gap int) {
	stackH := lipgloss.Height(stack)
	topY := max((h-stackH)/2, 0)
	headerH := lipgloss.Height(header)
	cardsY := topY + headerH + 1 // +1 for blank spacer row
	cardsW := lipgloss.Width(cards)
	cardsX := max((w-cardsW)/2, 0)

	m.cardRects = make([]boxRect, len(boxes))
	if grid && len(boxes) == 4 {
		bw0 := lipgloss.Width(boxes[0])
		bh0 := lipgloss.Height(boxes[0])
		bw1 := lipgloss.Width(boxes[1])
		bw2 := lipgloss.Width(boxes[2])
		bh2 := lipgloss.Height(boxes[2])
		bw3 := lipgloss.Width(boxes[3])
		m.cardRects[0] = boxRect{x: cardsX, y: cardsY, w: bw0, h: bh0}
		m.cardRects[1] = boxRect{x: cardsX + bw0 + gap, y: cardsY, w: bw1, h: bh0}
		m.cardRects[2] = boxRect{x: cardsX, y: cardsY + bh0, w: bw2, h: bh2}
		m.cardRects[3] = boxRect{x: cardsX + bw2 + gap, y: cardsY + bh0, w: bw3, h: bh2}
	} else {
		y := cardsY
		for i, b := range boxes {
			bw, bh := lipgloss.Width(b), lipgloss.Height(b)
			bx := max((w-bw)/2, 0)
			m.cardRects[i] = boxRect{x: bx, y: y, w: bw, h: bh}
			y += bh
		}
	}

	stripW := lipgloss.Width(statusStrip)
	stripH := lipgloss.Height(statusStrip)
	stripY := cardsY + lipgloss.Height(cards) + 1
	stripX := max((w-stripW)/2, 0)
	m.updateRect = boxRect{x: stripX, y: stripY, w: stripW, h: stripH}
}

func (m *menuModel) renderCard(i int, it menuItem, cardWidth int, compactCard bool) string {
	selected := i == m.cursor || (m.hovered >= 0 && i == m.hovered)

	accent := m.theme.AccentDL
	fill := m.theme.MenuSelectDL
	switch it.screen {
	case screenMonitor:
		accent = m.theme.AccentUL
		fill = m.theme.MenuSelectUL
	case screenSettings:
		accent = m.theme.AccentLat
		fill = m.theme.MenuSelectSet
	case screenExit:
		accent = m.theme.AccentHL
		fill = m.theme.MenuSelectExit
	}

	bg := m.theme.Surface()
	if selected {
		bg = fill
	}

	innerW := max(cardWidth-4, 16)
	ink := m.theme.InkColor()
	sp := lipgloss.NewStyle().Background(bg).Render(" ")

	cell := func(fg lipgloss.TerminalColor, bold bool) lipgloss.Style {
		s := lipgloss.NewStyle().Foreground(fg).Background(bg)
		if bold {
			s = s.Bold(true)
		}
		return s
	}

	var keyPill, titleTxt, badgeTxt string
	if selected {
		keyPill = chip(accent, ink, it.hotkey)
		titleTxt = cell(m.theme.Foreground, true).Render(it.title)
		badgeTxt = chip(accent, ink, it.badge)
	} else {
		keyPill = subtleChip(apptheme.Blend(bg, accent, 0.14), accent, it.hotkey)
		titleTxt = cell(accent, true).Render(it.title)
		badgeTxt = cell(m.theme.Muted, false).Render(it.badge)
	}

	leftTitle := keyPill + sp + titleTxt
	gapW := max(innerW-lipgloss.Width(leftTitle)-lipgloss.Width(badgeTxt), 1)
	titleRow := fillLine(innerW, bg, leftTitle, lipgloss.NewStyle().Background(bg).Render(strings.Repeat(" ", gapW)), badgeTxt)

	subFG := m.theme.Muted
	if selected {
		subFG = m.theme.Foreground
	}
	subRow := fillLine(innerW, bg, cell(subFG, false).Render(truncate(it.subtitle, innerW)))

	divCh := "─"
	divCol := lipgloss.TerminalColor(m.theme.Border)
	if selected {
		divCh = "━"
		divCol = accent
	}
	divRow := fillLine(innerW, bg, cell(divCol, false).Render(strings.Repeat(divCh, innerW)))

	rows := []string{titleRow, subRow, divRow}
	maxFeats := 3
	if compactCard {
		maxFeats = 2
	}
	for j := range maxFeats {
		if j < len(it.features) {
			bullet := cell(m.theme.Border, false).Render("· ")
			txtCol := m.theme.Muted
			if selected {
				bullet = cell(accent, true).Render("› ")
				txtCol = m.theme.Foreground
			}
			rows = append(rows, fillLine(innerW, bg, bullet, cell(txtCol, false).Render(truncate(it.features[j], innerW-2))))
		} else {
			rows = append(rows, fillLine(innerW, bg, ""))
		}
	}

	borderCol := lipgloss.TerminalColor(m.theme.Border)
	if selected {
		borderCol = accent
	}

	box := lipgloss.NewStyle().
		Border(lipgloss.RoundedBorder()).
		BorderForeground(borderCol).
		Background(bg).
		Padding(0, 1).
		Width(cardWidth).
		Render(strings.Join(rows, "\n"))

	// Animated accent underline pulse beneath selected card.
	totalW := lipgloss.Width(box)
	if selected {
		pulse := 0.5 + 0.5*math.Sin(m.phase*2*math.Pi)
		gw := max(int(float64(totalW)*(0.62+0.30*pulse)), 6)
		gw = min(gw, totalW-2)
		padL := (totalW - gw) / 2
		padR := totalW - gw - padL
		bar := lipgloss.NewStyle().Background(m.theme.AppBg).Render(strings.Repeat(" ", padL)) +
			lipgloss.NewStyle().Foreground(accent).Background(m.theme.AppBg).Render(strings.Repeat("▀", gw)) +
			lipgloss.NewStyle().Background(m.theme.AppBg).Render(strings.Repeat(" ", padR))
		return lipgloss.JoinVertical(lipgloss.Left, box, bar)
	}
	blank := lipgloss.NewStyle().Background(m.theme.AppBg).Render(strings.Repeat(" ", totalW))
	return lipgloss.JoinVertical(lipgloss.Left, box, blank)
}

func (m *menuModel) renderStatusStrip(targetW int) string {
	bg := m.theme.Surface()
	ink := m.theme.InkColor()
	sp := lipgloss.NewStyle().Background(bg).Render("  ")
	sep := lipgloss.NewStyle().Foreground(m.theme.Border).Background(bg).Render("│")

	themeSwatch := lipgloss.NewStyle().Foreground(m.theme.AccentDL).Background(bg).Render("●") +
		lipgloss.NewStyle().Foreground(m.theme.AccentUL).Background(bg).Render("●") +
		lipgloss.NewStyle().Foreground(m.theme.Muted).Background(bg).Render(" "+m.theme.Display)

	verTxt := lipgloss.NewStyle().Foreground(m.theme.Muted).Background(bg).Render(displayVer(m.version))

	var statusPart string
	url := m.updateRes.OpenURL
	if url == "" {
		url = update.RepoURL
	}

	switch m.updateStatus {
	case updateChecking:
		statusPart = lipgloss.NewStyle().Foreground(m.theme.Muted).Background(bg).Render(m.spinner.View() + " checking updates")
	case updateFailed:
		statusPart = hyperlink(update.RepoURL, lipgloss.NewStyle().Foreground(m.theme.Muted).Background(bg).Render("· update check unavailable · github"))
	default:
		if m.updateRes.UpdateAvailable {
			lbl := fmt.Sprintf("↑ %s available", displayVer(m.updateRes.Latest))
			statusPart = hyperlink(url, chip(m.theme.AccentUL, ink, lbl))
		} else {
			lbl := "✓ up to date"
			st := lipgloss.NewStyle().Foreground(m.theme.Highlight).Background(bg).Bold(true)
			if m.chipHover {
				st = st.Underline(true)
			}
			statusPart = hyperlink(url, st.Render(lbl))
		}
	}
	if m.browserFailed {
		statusPart = "Could not launch browser"
	}

	content := themeSwatch + sp + sep + sp + verTxt + sp + sep + sp + statusPart
	borderCol := lipgloss.TerminalColor(m.theme.Border)
	if m.chipHover {
		borderCol = m.theme.AccentDL
	} else if m.updateStatus == updateReady && m.updateRes.UpdateAvailable {
		borderCol = m.theme.AccentUL
	}

	boxW := max(lipgloss.Width(content)+4, min(targetW, 56))
	centered := lipgloss.PlaceHorizontal(boxW-4, lipgloss.Center, content, lipgloss.WithWhitespaceBackground(bg))

	return lipgloss.NewStyle().
		Border(lipgloss.RoundedBorder()).
		BorderForeground(borderCol).
		Background(bg).
		Padding(0, 1).
		Width(boxW).
		Render(centered)
}

func (m *menuModel) applyTheme(t apptheme.Theme) {
	m.theme = t
	m.spinner.Style = lipgloss.NewStyle().Foreground(t.Highlight)
}
