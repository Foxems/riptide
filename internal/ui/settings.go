package ui

import (
	"fmt"
	"strings"

	"github.com/charmbracelet/bubbles/textinput"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"

	"github.com/Foxemsx/riptide/internal/db"
	apptheme "github.com/Foxemsx/riptide/internal/theme"
)

type settingsFocus int

const (
	focusSearch settingsFocus = iota
	focusThemes
	focusReset
	focusUninstall
	focusAbout
)

const (
	aboutGitHubURL = "https://github.com/Foxems/riptide"
	aboutBMCURL    = "https://buymeacoffee.com/foxemsx"
)

type themeChangedMsg struct {
	owner *settingsModel
	name  string
}
type dbResetMsg struct{ owner *settingsModel }

type settingsModel struct {
	theme   apptheme.Theme
	compact bool
	width   int
	height  int
	store   *db.Store
	version string

	search textinput.Model
	focus  settingsFocus

	themeNames []string
	themeIdx   int
	filtered   []int

	confirmReset bool
	resetCursor  int
	flash        string
	flashOK      bool

	dbPath   string
	runCount int
	avg      db.Averages

	aboutCursor int // 1 = GitHub, 2 = Buy me a coffee
}

func newSettingsModel(theme apptheme.Theme, compact bool, store *db.Store, version string) *settingsModel {
	ti := textinput.New()
	ti.Placeholder = "Search themes, reset, uninstall, about…"
	ti.CharLimit = 40
	ti.Width = 48
	ti.Prompt = ""

	names := apptheme.Names()
	idx := 0
	for i, n := range names {
		if n == theme.Name {
			idx = i
			break
		}
	}
	if version == "" {
		version = "dev"
	}

	m := &settingsModel{
		theme:       theme,
		compact:     compact,
		store:       store,
		version:     version,
		search:      ti,
		focus:       focusThemes,
		themeNames:  names,
		themeIdx:    idx,
		aboutCursor: 1,
	}
	m.refreshStats()
	m.styleSearch()
	m.refilter()
	return m
}

func (m *settingsModel) refreshStats() {
	if m.store == nil {
		return
	}
	m.dbPath = m.store.Path()
	var err error
	m.runCount, err = m.store.CountRuns()
	if err == nil {
		m.avg, err = m.store.Averages("speed")
	}
	if err != nil {
		m.flash = "Database statistics unavailable: " + err.Error()
		m.flashOK = false
	}
}

func (m *settingsModel) styleSearch() {
	bg := m.theme.Surface()
	m.search.TextStyle = lipgloss.NewStyle().Foreground(m.theme.Foreground).Background(bg)
	m.search.PlaceholderStyle = lipgloss.NewStyle().Foreground(m.theme.Muted).Background(bg)
	m.search.PromptStyle = lipgloss.NewStyle().Background(bg)
	m.search.Cursor.Style = lipgloss.NewStyle().Foreground(m.theme.Download).Background(bg)
	m.search.Cursor.TextStyle = lipgloss.NewStyle().Foreground(m.theme.Foreground).Background(bg)
}

func (m *settingsModel) Init() tea.Cmd {
	return nil
}

func (m *settingsModel) query() string {
	return strings.ToLower(strings.TrimSpace(m.search.Value()))
}

func (m *settingsModel) refilter() {
	q := m.query()
	m.filtered = m.filtered[:0]
	for i, name := range m.themeNames {
		t := apptheme.Get(name)
		hay := strings.ToLower(t.Name + " " + t.Display + " " + t.Tagline + " theme")
		if q == "" || strings.Contains(hay, q) {
			m.filtered = append(m.filtered, i)
		}
	}
	if q != "" && len(m.filtered) > 0 && !m.isSectionQuery() {
		found := false
		for _, fi := range m.filtered {
			if fi == m.themeIdx {
				found = true
				break
			}
		}
		if !found {
			m.themeIdx = m.filtered[0]
		}
	}
}

func tokenMatch(q string, keys ...string) bool {
	if q == "" {
		return true
	}
	for _, k := range keys {
		k = strings.ToLower(k)
		if strings.Contains(k, q) || strings.Contains(q, k) {
			return true
		}
	}
	return false
}

func (m *settingsModel) isSectionQuery() bool {
	q := m.query()
	if q == "" {
		return false
	}
	return tokenMatch(q, "theme", "themes", "color", "palette", "look",
		"reset", "database", "db", "wipe", "clear", "history", "runs", "data",
		"uninstall", "remove", "install", "linux", "macos", "windows", "manual",
		"about", "support", "donate", "coffee", "github", "version", "info")
}

func (m *settingsModel) showThemes() bool {
	q := m.query()
	if q == "" || tokenMatch(q, "theme", "themes", "color", "palette", "look") {
		return true
	}
	return len(m.filtered) > 0 && !tokenMatch(q, "reset", "database", "db", "wipe", "clear",
		"uninstall", "remove", "install", "linux", "macos", "windows", "about", "support",
		"donate", "coffee", "github", "info")
}

func (m *settingsModel) showReset() bool {
	return tokenMatch(m.query(), "reset", "database", "db", "wipe", "clear", "delete", "history", "runs", "data")
}

func (m *settingsModel) showUninstall() bool {
	return tokenMatch(m.query(), "uninstall", "remove", "install", "linux", "macos", "windows", "manual")
}

func (m *settingsModel) showAbout() bool {
	q := m.query()
	if q == "" {
		return true
	}
	return tokenMatch(q, "about", "support", "donate", "coffee", "github", "version", "info", "buymeacoffee", "star")
}

func (m *settingsModel) themeList() []int {
	q := m.query()
	if q == "" || tokenMatch(q, "theme", "themes", "color", "palette", "look") {
		list := make([]int, len(m.themeNames))
		for i := range m.themeNames {
			list[i] = i
		}
		return list
	}
	return m.filtered
}

func (m *settingsModel) jumpFromSearch() tea.Cmd {
	q := m.query()
	m.search.Blur()

	if q != "" && len(m.filtered) > 0 && !tokenMatch(q, "theme", "themes", "reset", "database",
		"uninstall", "remove", "install", "about", "support", "donate", "coffee", "github") {
		m.themeIdx = m.filtered[0]
		m.focus = focusThemes
		return m.applyThemeCmd()
	}
	switch {
	case m.showAbout() && !m.showThemes() && !m.showReset() && !m.showUninstall():
		m.focus = focusAbout
	case m.showReset() && !m.showThemes() && !m.showUninstall() && !m.showAbout():
		m.focus = focusReset
	case m.showUninstall() && !m.showThemes() && !m.showReset() && !m.showAbout():
		m.focus = focusUninstall
	case m.showThemes():
		m.focus = focusThemes
		list := m.themeList()
		if len(list) > 0 && !containsInt(list, m.themeIdx) {
			m.themeIdx = list[0]
		}
	case m.showReset():
		m.focus = focusReset
	case m.showUninstall():
		m.focus = focusUninstall
	case m.showAbout():
		m.focus = focusAbout
	default:
		m.search.Focus()
		m.focus = focusSearch
		return textinput.Blink
	}
	return nil
}

func containsInt(s []int, v int) bool {
	for _, x := range s {
		if x == v {
			return true
		}
	}
	return false
}

func (m *settingsModel) Update(msg tea.Msg) tea.Cmd {
	switch msg := msg.(type) {
	case browserDone:
		if msg.owner == m && msg.err != nil {
			m.flash = "Could not launch browser"
			m.flashOK = false
		}
		return nil
	case tea.WindowSizeMsg:
		m.width = msg.Width
		m.height = msg.Height
		return nil

	case tea.KeyMsg:
		if m.confirmReset {
			return m.updateConfirm(msg)
		}
		key := msg.String()

		if m.focus == focusSearch {
			switch key {
			case "esc":
				if m.search.Value() != "" {
					m.search.SetValue("")
					m.refilter()
					return nil
				}
				m.search.Blur()
				m.focus = focusThemes
				return nil
			case "ctrl+c":
				return tea.Quit
			case "tab", "down":
				m.search.Blur()
				m.focus = m.nextSection(focusSearch)
				return nil
			case "shift+tab":
				m.search.Blur()
				m.focus = m.prevSection(focusSearch)
				return nil
			case "enter":
				return m.jumpFromSearch()
			}
			var cmd tea.Cmd
			m.search, cmd = m.search.Update(msg)
			m.refilter()
			return cmd
		}

		switch key {
		case "esc", "m":
			return backToMenuCmd()
		case "q":
			return tea.Quit
		case "/":
			m.focus = focusSearch
			m.search.Focus()
			return textinput.Blink
		case "tab":
			m.focus = m.nextSection(m.focus)
			if m.focus == focusSearch {
				m.search.Focus()
				return textinput.Blink
			}
		case "shift+tab":
			m.focus = m.prevSection(m.focus)
			if m.focus == focusSearch {
				m.search.Focus()
				return textinput.Blink
			}
		case "left", "h":
			m.focus = m.prevTab(m.focus)
		case "right", "l":
			m.focus = m.nextTab(m.focus)
		case "down", "j":
			switch m.focus {
			case focusThemes:
				m.moveTheme(1)
			case focusAbout:
				m.aboutCursor = 2
			}
		case "up", "k":
			switch m.focus {
			case focusThemes:
				m.moveTheme(-1)
			case focusAbout:
				m.aboutCursor = 1
			}
		case "enter", " ":
			switch m.focus {
			case focusThemes:
				return m.applyThemeCmd()
			case focusReset:
				m.confirmReset = true
				m.resetCursor = 0
			case focusAbout:
				return m.openAboutCmd(m.aboutCursor)
			}
		case "1":
			if m.showThemes() {
				m.focus = focusThemes
			}
		case "2":
			if m.showReset() {
				m.focus = focusReset
			}
		case "3":
			if m.showUninstall() {
				m.focus = focusUninstall
			}
		case "4":
			if m.showAbout() {
				m.focus = focusAbout
			}
		case "g":
			if m.showAbout() {
				m.focus = focusAbout
				m.aboutCursor = 1
				return m.openAboutCmd(1)
			}
		case "b":
			if m.showAbout() {
				m.focus = focusAbout
				m.aboutCursor = 2
				return m.openAboutCmd(2)
			}
		case "r":
			if m.showReset() {
				m.focus = focusReset
				m.confirmReset = true
				m.resetCursor = 0
			}
		}
	}
	return nil
}

func (m *settingsModel) updateConfirm(msg tea.KeyMsg) tea.Cmd {
	switch msg.String() {
	case "esc", "n", "q":
		m.confirmReset = false
	case "left", "h", "right", "l", "tab":
		m.resetCursor = 1 - m.resetCursor
	case "enter", " ":
		if m.resetCursor == 1 {
			return m.doReset()
		}
		m.confirmReset = false
	case "y":
		return m.doReset()
	}
	return nil
}

func (m *settingsModel) doReset() tea.Cmd {
	m.confirmReset = false
	if m.store == nil {
		m.flash = "No database open"
		m.flashOK = false
		return nil
	}
	return func() tea.Msg { return dbResetMsg{m} }
}

func (m *settingsModel) applyThemeCmd() tea.Cmd {
	if len(m.themeNames) == 0 {
		return nil
	}
	list := m.themeList()
	if len(list) > 0 && !containsInt(list, m.themeIdx) {
		m.themeIdx = list[0]
	}
	if m.themeIdx < 0 || m.themeIdx >= len(m.themeNames) {
		m.themeIdx = 0
	}
	name := m.themeNames[m.themeIdx]
	return func() tea.Msg { return themeChangedMsg{owner: m, name: name} }
}

func (m *settingsModel) moveTheme(delta int) {
	list := m.themeList()
	if len(list) == 0 {
		return
	}
	pos := 0
	for i, fi := range list {
		if fi == m.themeIdx {
			pos = i
			break
		}
	}
	pos = (pos + delta + len(list)) % len(list)
	m.themeIdx = list[pos]
}

func (m *settingsModel) visibleSections() []settingsFocus {
	out := []settingsFocus{focusSearch}
	if m.showThemes() {
		out = append(out, focusThemes)
	}
	if m.showReset() {
		out = append(out, focusReset)
	}
	if m.showUninstall() {
		out = append(out, focusUninstall)
	}
	if m.showAbout() {
		out = append(out, focusAbout)
	}
	return out
}

func (m *settingsModel) visibleTabs() []settingsFocus {
	var out []settingsFocus
	if m.showThemes() {
		out = append(out, focusThemes)
	}
	if m.showReset() {
		out = append(out, focusReset)
	}
	if m.showUninstall() {
		out = append(out, focusUninstall)
	}
	if m.showAbout() {
		out = append(out, focusAbout)
	}
	return out
}

func (m *settingsModel) nextSection(cur settingsFocus) settingsFocus {
	secs := m.visibleSections()
	for i, s := range secs {
		if s == cur {
			return secs[(i+1)%len(secs)]
		}
	}
	return focusSearch
}

func (m *settingsModel) prevSection(cur settingsFocus) settingsFocus {
	secs := m.visibleSections()
	for i, s := range secs {
		if s == cur {
			return secs[(i-1+len(secs))%len(secs)]
		}
	}
	return focusSearch
}

func (m *settingsModel) nextTab(cur settingsFocus) settingsFocus {
	tabs := m.visibleTabs()
	if len(tabs) == 0 {
		return focusSearch
	}
	for i, t := range tabs {
		if t == cur {
			return tabs[(i+1)%len(tabs)]
		}
	}
	return tabs[0]
}

func (m *settingsModel) prevTab(cur settingsFocus) settingsFocus {
	tabs := m.visibleTabs()
	if len(tabs) == 0 {
		return focusSearch
	}
	for i, t := range tabs {
		if t == cur {
			return tabs[(i-1+len(tabs))%len(tabs)]
		}
	}
	return tabs[len(tabs)-1]
}

func (m *settingsModel) cardWidth() int {
	w := 84
	if m.width > 0 && w > m.width-4 {
		w = m.width - 4
	}
	return max(w, 48)
}

func (m *settingsModel) themeMaxShow() int {
	h := m.height
	if h <= 0 {
		h = 30
	}
	return max(5, min(h-17, 11))
}

func (m *settingsModel) View() string {
	if (m.width > 0 && m.width < 55) || (m.height > 0 && m.height < 16) {
		label := "Settings · " + m.theme.Display
		if m.confirmReset {
			label = "Clear saved history? y / n"
		} else if m.flash != "" {
			label = plainText(m.flash)
		}
		return apptheme.PaintScreen(m.theme, m.width, m.height, label+"\nEnlarge for all controls · esc menu")
	}
	if m.confirmReset {
		return m.viewConfirm()
	}
	m.styleSearch()

	cardW := m.cardWidth()
	w, h := m.width, m.height
	if w <= 0 {
		w = 80
	}
	if h <= 0 {
		h = 26
	}

	header := renderCompactBar(m.theme, "Settings", "Customize themes, data & info")
	search := m.viewSearch(cardW)
	tabs := m.viewTabs(cardW)
	panel := m.viewActivePanel(cardW)

	parts := []string{header, "", search, tabs}
	if m.flash != "" {
		col := lipgloss.TerminalColor(m.theme.DangerColor())
		prefix := "✕ "
		if m.flashOK {
			col = m.theme.Highlight
			prefix = "✓ "
		}
		parts = append(parts, lipgloss.NewStyle().Foreground(col).Background(m.theme.AppBg).Bold(true).Render(prefix+plainText(m.flash)))
	}
	if panel != "" {
		parts = append(parts, panel)
	}

	hint := renderKeyBar(m.theme,
		keyHint{"/", "search"},
		keyHint{"1–4", "tabs"},
		keyHint{"↑↓", "browse"},
		keyHint{"enter", "apply"},
		keyHint{"esc", "menu"},
	)
	parts = append(parts, "", hint)

	stack := lipgloss.JoinVertical(lipgloss.Center, parts...)
	return apptheme.PaintScreen(m.theme, w, h, stack)
}

func (m *settingsModel) viewSearch(w int) string {
	focused := m.focus == focusSearch
	border := lipgloss.TerminalColor(m.theme.Border)
	if focused {
		border = m.theme.AccentLat
	}
	bg := m.theme.Surface()
	ink := m.theme.InkColor()
	innerW := max(w-4, 24)

	var label string
	if focused {
		label = chip(m.theme.AccentLat, ink, "/ Search")
	} else {
		label = subtleChip(apptheme.Blend(bg, m.theme.AccentLat, 0.14), m.theme.AccentLat, "/ Search")
	}

	m.search.Width = max(innerW-lipgloss.Width(label)-22, 12)
	iv := lipgloss.NewStyle().Background(bg).Render(m.search.View())

	meta := ""
	if q := m.query(); q != "" {
		n := 0
		if m.showThemes() {
			n += len(m.themeList())
		}
		if m.showReset() {
			n++
		}
		if m.showUninstall() {
			n++
		}
		if m.showAbout() {
			n++
		}
		meta = fmt.Sprintf("%d match%s", n, pluralEs(n))
	}
	metaStyled := lipgloss.NewStyle().Foreground(m.theme.Muted).Background(bg).Render(meta)
	sp := lipgloss.NewStyle().Background(bg).Render("  ")

	left := label + sp + iv
	pad := max(innerW-lipgloss.Width(left)-lipgloss.Width(metaStyled), 1)
	row := fillLine(innerW, bg, left, lipgloss.NewStyle().Background(bg).Render(strings.Repeat(" ", pad)), metaStyled)

	return lipgloss.NewStyle().
		Border(lipgloss.RoundedBorder()).
		BorderForeground(border).
		Background(bg).
		Padding(0, 1).
		Width(w).
		Render(row)
}

func pluralEs(n int) string {
	if n == 1 {
		return ""
	}
	return "es"
}

func (m *settingsModel) viewTabs(w int) string {
	bg := m.theme.Surface()
	ink := m.theme.InkColor()

	type tab struct {
		focus  settingsFocus
		label  string
		key    string
		accent lipgloss.Color
		show   bool
	}
	tabs := []tab{
		{focusThemes, "Themes", "1", m.theme.AccentDL, m.showThemes()},
		{focusReset, "Data", "2", m.theme.AccentUL, m.showReset()},
		{focusUninstall, "Uninstall", "3", m.theme.AccentHL, m.showUninstall()},
		{focusAbout, "About", "4", m.theme.AccentLat, m.showAbout()},
	}

	var chips []string
	for _, t := range tabs {
		if !t.show {
			continue
		}
		if m.focus == t.focus {
			chips = append(chips, chip(t.accent, ink, t.key+" "+t.label))
		} else {
			chips = append(chips, subtleChip(bg, t.accent, t.key+" "+t.label))
		}
	}
	if len(chips) == 0 {
		return ""
	}

	row := strings.Join(chips, lipgloss.NewStyle().Background(bg).Render("  "))
	inner := lipgloss.PlaceHorizontal(w-4, lipgloss.Left, row, lipgloss.WithWhitespaceBackground(bg))
	return lipgloss.NewStyle().
		Border(lipgloss.RoundedBorder()).
		BorderForeground(m.theme.Border).
		Background(bg).
		Padding(0, 1).
		Width(w).
		Render(inner)
}

func (m *settingsModel) viewActivePanel(w int) string {
	switch {
	case m.focus == focusThemes && m.showThemes():
		return m.viewThemes(w)
	case m.focus == focusReset && m.showReset():
		return m.viewReset(w)
	case m.focus == focusUninstall && m.showUninstall():
		return m.viewUninstall(w)
	case m.focus == focusAbout && m.showAbout():
		return m.viewAbout(w)
	case m.focus == focusSearch:
		if m.showThemes() {
			return m.viewThemes(w)
		}
		if m.showReset() {
			return m.viewReset(w)
		}
		if m.showUninstall() {
			return m.viewUninstall(w)
		}
		if m.showAbout() {
			return m.viewAbout(w)
		}
		bg := m.theme.Surface()
		return lipgloss.NewStyle().
			Border(lipgloss.RoundedBorder()).
			BorderForeground(m.theme.Border).
			Background(bg).
			Foreground(m.theme.Muted).
			Padding(1, 2).
			Width(w).
			Render("No settings match “" + m.search.Value() + "”  ·  press esc to clear")
	}
	return ""
}

func (m *settingsModel) viewThemes(w int) string {
	border := lipgloss.TerminalColor(m.theme.Border)
	if m.focus == focusThemes {
		border = m.theme.AccentDL
	}
	bg := m.theme.Surface()
	ink := m.theme.InkColor()
	innerW := max(w-4, 30)

	showPreview := innerW >= 68
	listW := innerW
	previewOuterW := 0
	if showPreview {
		previewOuterW = 30
		listW = innerW - previewOuterW - 2
	}

	title := chip(m.theme.AccentDL, ink, "Themes")
	sub := lipgloss.NewStyle().Foreground(m.theme.Muted).Background(bg).
		Render(fmt.Sprintf("  %d palettes  ·  active: %s", len(m.themeNames), m.theme.Display))

	list := m.themeList()
	maxShow := min(m.themeMaxShow(), len(list))
	selPos := 0
	for i, fi := range list {
		if fi == m.themeIdx {
			selPos = i
			break
		}
	}
	start := 0
	if len(list) > maxShow {
		start = clampInt(selPos-maxShow/2, 0, len(list)-maxShow)
	}

	var listRows []string
	if len(list) == 0 {
		listRows = append(listRows, fillLine(listW, bg, lipgloss.NewStyle().Foreground(m.theme.Muted).Background(bg).Render("No themes match.")))
	} else {
		if start > 0 {
			listRows = append(listRows, fillLine(listW, bg,
				lipgloss.NewStyle().Foreground(m.theme.Muted).Background(bg).Render(fmt.Sprintf("  ↑ %d more", start)),
			))
		}
		for i := start; i < start+maxShow && i < len(list); i++ {
			fi := list[i]
			t := apptheme.Get(m.themeNames[fi])
			selected := fi == m.themeIdx
			active := t.Name == m.theme.Name

			rowBG := bg
			marker := "  "
			if selected {
				rowBG = m.theme.MenuSelectSet
				marker = "▸ "
			}
			name := t.Display
			if active {
				name += " ✓"
			}

			swatches := lipgloss.NewStyle().Foreground(t.AccentDL).Background(rowBG).Render("●") +
				lipgloss.NewStyle().Foreground(t.AccentUL).Background(rowBG).Render("●") +
				lipgloss.NewStyle().Foreground(t.AccentLat).Background(rowBG).Render("●") +
				lipgloss.NewStyle().Foreground(t.AccentHL).Background(rowBG).Render("●")

			nameW := 15
			tagW := max(listW-nameW-9, 0)
			tagPart := ""
			if tagW >= 8 {
				tagPart = lipgloss.NewStyle().Foreground(m.theme.Muted).Background(rowBG).Render("  " + truncate(t.Tagline, tagW-2))
			}

			row := fillLine(listW, rowBG,
				lipgloss.NewStyle().Foreground(t.AccentDL).Background(rowBG).Bold(selected).Render(marker),
				lipgloss.NewStyle().Foreground(t.AccentDL).Background(rowBG).Bold(selected).Render(padRight(name, nameW)),
				swatches,
				tagPart,
			)
			listRows = append(listRows, row)
		}
		if end := start + maxShow; end < len(list) {
			listRows = append(listRows, fillLine(listW, bg,
				lipgloss.NewStyle().Foreground(m.theme.Muted).Background(bg).Render(fmt.Sprintf("  ↓ %d more", len(list)-end)),
			))
		}
	}

	leftCol := strings.Join(listRows, "\n")
	var content string
	if showPreview && m.themeIdx >= 0 && m.themeIdx < len(m.themeNames) {
		pt := apptheme.Get(m.themeNames[m.themeIdx])
		preview := renderThemePreview(pt, previewOuterW)
		gap := lipgloss.NewStyle().Background(bg).Width(2).Render("  ")
		content = lipgloss.JoinHorizontal(lipgloss.Top, leftCol, gap, preview)
	} else {
		content = leftCol
	}

	body := strings.Join([]string{
		fillLine(innerW, bg, title, sub),
		fillLine(innerW, bg, lipgloss.NewStyle().Foreground(m.theme.Border).Background(bg).Render(strings.Repeat("─", innerW))),
		content,
	}, "\n")

	return lipgloss.NewStyle().
		Border(lipgloss.RoundedBorder()).
		BorderForeground(border).
		Background(bg).
		Padding(1, 1).
		Width(w).
		Render(body)
}

// renderThemePreview draws a miniature card rendered in the candidate theme's
// own colors so users can preview before pressing Enter. outerWidth is the
// exact total width including border.
func renderThemePreview(pt apptheme.Theme, outerWidth int) string {
	bg := pt.AppBg
	ink := pt.InkColor()
	boxW := max(outerWidth-2, 20) // lipgloss Width excludes the 2 border columns
	innerW := max(boxW-2, 18)     // Padding(0, 1) takes 2 columns

	bars := []string{"▁", "▃", "▅", "▆", "█", "▇", "▅", "▆", "█", "▇", "▆", "█"}
	var dlWave, ulWave strings.Builder
	for i, ch := range bars {
		frac := float64(i) / float64(len(bars)-1)
		dlCol := apptheme.Blend(pt.GraphDownBottom, pt.GraphDownTop, frac)
		ulCol := apptheme.Blend(pt.GraphUpBottom, pt.GraphUpTop, frac)
		dlWave.WriteString(lipgloss.NewStyle().Foreground(dlCol).Background(bg).Render(ch))
		ulWave.WriteString(lipgloss.NewStyle().Foreground(ulCol).Background(bg).Render(ch))
	}

	rows := []string{
		fillLine(innerW, bg, chip(pt.AccentDL, ink, pt.Display)),
		fillLine(innerW, bg, lipgloss.NewStyle().Foreground(pt.Muted).Background(bg).Render(truncate(pt.Tagline, innerW))),
		fillLine(innerW, bg, lipgloss.NewStyle().Foreground(pt.Border).Background(bg).Render(strings.Repeat("─", innerW))),
		fillLine(innerW, bg,
			lipgloss.NewStyle().Foreground(pt.Download).Background(bg).Bold(true).Render("↓ 248.4"),
			lipgloss.NewStyle().Foreground(pt.Muted).Background(bg).Render(" Mbps"),
		),
		fillLine(innerW, bg, dlWave.String()),
		fillLine(innerW, bg,
			lipgloss.NewStyle().Foreground(pt.Upload).Background(bg).Bold(true).Render("↑  42.1"),
			lipgloss.NewStyle().Foreground(pt.Muted).Background(bg).Render(" Mbps"),
		),
		fillLine(innerW, bg, ulWave.String()),
		fillLine(innerW, bg,
			lipgloss.NewStyle().Foreground(pt.Latency).Background(bg).Bold(true).Render("ping 11 ms"),
			lipgloss.NewStyle().Background(bg).Render("  "),
			lipgloss.NewStyle().Foreground(pt.Highlight).Background(bg).Bold(true).Render("✓ ready"),
		),
	}

	return lipgloss.NewStyle().
		Border(lipgloss.RoundedBorder()).
		BorderForeground(pt.AccentDL).
		Background(bg).
		Padding(0, 1).
		Width(boxW).
		Render(strings.Join(rows, "\n"))
}

func (m *settingsModel) viewReset(w int) string {
	border := lipgloss.TerminalColor(m.theme.Border)
	if m.focus == focusReset {
		border = m.theme.AccentUL
	}
	bg := m.theme.Surface()
	ink := m.theme.InkColor()
	innerW := max(w-4, 30)

	fg := func(c lipgloss.TerminalColor, bold bool) lipgloss.Style {
		s := lipgloss.NewStyle().Foreground(c).Background(bg)
		if bold {
			s = s.Bold(true)
		}
		return s
	}

	avgLine := "No saved runs yet"
	if m.avg.Count > 0 {
		avgLine = fmt.Sprintf("↓ %.1f Mbps  ·  ↑ %.1f Mbps  ·  ping %.0f ms", m.avg.DownloadMbps, m.avg.UploadMbps, m.avg.PingMs)
	}

	var btn string
	if m.focus == focusReset {
		btn = chip(m.theme.AccentUL, ink, "Reset saved history  ↵")
	} else {
		btn = subtleChip(apptheme.Blend(bg, m.theme.AccentUL, 0.14), m.theme.AccentUL, "Reset saved history")
	}

	lines := []string{
		fillLine(innerW, bg, chip(m.theme.AccentUL, ink, "Data & History")),
		fillLine(innerW, bg, fg(m.theme.Border, false).Render(strings.Repeat("─", innerW))),
		fillLine(innerW, bg, fg(m.theme.Muted, false).Render("Database   "), fg(m.theme.Foreground, false).Render(truncate(m.dbPath, innerW-12))),
		fillLine(innerW, bg, fg(m.theme.Muted, false).Render("Saved runs "), fg(m.theme.Foreground, true).Render(fmt.Sprintf("%d", m.runCount))),
		fillLine(innerW, bg, fg(m.theme.Muted, false).Render("Average    "), fg(m.theme.Download, false).Render(avgLine)),
		fillLine(innerW, bg, ""),
		fillLine(innerW, bg, fg(m.theme.Muted, false).Render("Wipes all saved runs while keeping your selected theme.")),
		fillLine(innerW, bg, ""),
		fillLine(innerW, bg, btn),
	}

	return lipgloss.NewStyle().
		Border(lipgloss.RoundedBorder()).
		BorderForeground(border).
		Background(bg).
		Padding(1, 1).
		Width(w).
		Render(strings.Join(lines, "\n"))
}

func (m *settingsModel) viewUninstall(w int) string {
	border := lipgloss.TerminalColor(m.theme.Border)
	if m.focus == focusUninstall {
		border = m.theme.AccentHL
	}
	bg := m.theme.Surface()
	ink := m.theme.InkColor()
	innerW := max(w-4, 30)

	fg := func(c lipgloss.TerminalColor, bold bool) lipgloss.Style {
		s := lipgloss.NewStyle().Foreground(c).Background(bg)
		if bold {
			s = s.Bold(true)
		}
		return s
	}

	lines := []string{
		fillLine(innerW, bg, chip(m.theme.AccentHL, ink, "Uninstall")),
		fillLine(innerW, bg, fg(m.theme.Border, false).Render(strings.Repeat("─", innerW))),
		fillLine(innerW, bg, fg(m.theme.Foreground, true).Render("Linux / macOS")),
		fillLine(innerW, bg, fg(m.theme.Download, true).Render("  sh uninstall.sh [--dir DIR] [--purge]")),
		fillLine(innerW, bg, ""),
		fillLine(innerW, bg, fg(m.theme.Foreground, true).Render("Windows (PowerShell)")),
		fillLine(innerW, bg, fg(m.theme.Download, true).Render(`  .\uninstall.ps1 [-InstallDir DIR] [-Purge]`)),
		fillLine(innerW, bg, ""),
		fillLine(innerW, bg, fg(m.theme.Muted, false).Render("Download scripts from github.com/Foxems/riptide; run locally.")),
		fillLine(innerW, bg, fg(m.theme.Muted, false).Render("Go: check go env GOBIN; else bin under the first go env GOPATH entry.")),
		fillLine(innerW, bg, fg(m.theme.Muted, false).Render("Manual: remove your exact binary. Packages: use the package manager.")),
		fillLine(innerW, bg, fg(m.theme.Muted, false).Render("Purge removes only riptide.db and its SQLite sidecars.")),
	}

	return lipgloss.NewStyle().
		Border(lipgloss.RoundedBorder()).
		BorderForeground(border).
		Background(bg).
		Padding(1, 1).
		Width(w).
		Render(strings.Join(lines, "\n"))
}

func (m *settingsModel) viewAbout(w int) string {
	border := lipgloss.TerminalColor(m.theme.Border)
	if m.focus == focusAbout {
		border = m.theme.AccentLat
	}
	bg := m.theme.Surface()
	ink := m.theme.InkColor()
	innerW := max(w-4, 30)

	fg := func(c lipgloss.TerminalColor, bold bool) lipgloss.Style {
		s := lipgloss.NewStyle().Foreground(c).Background(bg)
		if bold {
			s = s.Bold(true)
		}
		return s
	}

	ghBtn := m.aboutLinkButton(1, "GitHub  ★ star repository", aboutGitHubURL, m.theme.AccentDL)
	bmcBtn := m.aboutLinkButton(2, "Buy me a coffee  ☕", aboutBMCURL, m.theme.AccentUL)

	lines := []string{
		fillLine(innerW, bg, chip(m.theme.AccentLat, ink, "About Riptide")),
		fillLine(innerW, bg, fg(m.theme.Border, false).Render(strings.Repeat("─", innerW))),
		fillLine(innerW, bg, fg(m.theme.Muted, false).Render("Version  "), fg(m.theme.Download, true).Render(displayVer(m.version))),
		fillLine(innerW, bg, fg(m.theme.Muted, false).Render("License  "), fg(m.theme.Foreground, false).Render("MIT · Free & open source")),
		fillLine(innerW, bg, ""),
		fillLine(innerW, bg, ghBtn),
		fillLine(innerW, bg, bmcBtn),
		fillLine(innerW, bg, ""),
		fillLine(innerW, bg, fg(m.theme.Muted, false).Render("↑↓ choose  ·  enter open  ·  g github  ·  b coffee")),
	}

	return lipgloss.NewStyle().
		Border(lipgloss.RoundedBorder()).
		BorderForeground(border).
		Background(bg).
		Padding(1, 1).
		Width(w).
		Render(strings.Join(lines, "\n"))
}

func (m *settingsModel) aboutLinkButton(slot int, label, url string, accent lipgloss.Color) string {
	bg := m.theme.Surface()
	ink := m.theme.InkColor()
	active := m.focus == focusAbout && m.aboutCursor == slot
	var btn string
	if active {
		btn = chip(accent, ink, "▸ "+label)
	} else {
		btn = subtleChip(bg, accent, "  "+label)
	}
	return hyperlink(url, btn)
}

func (m *settingsModel) openAboutCmd(slot int) tea.Cmd {
	url := aboutBMCURL
	if slot == 1 {
		url = aboutGitHubURL
	}
	return func() tea.Msg {
		return browserDone{m, openURL(url)}
	}
}

func (m *settingsModel) viewConfirm() string {
	bg := m.theme.Surface()
	ink := m.theme.InkColor()
	const innerW = 48

	fg := func(c lipgloss.TerminalColor, bold bool) lipgloss.Style {
		s := lipgloss.NewStyle().Foreground(c).Background(bg)
		if bold {
			s = s.Bold(true)
		}
		return s
	}

	var cancelBtn, confirmBtn string
	if m.resetCursor == 0 {
		cancelBtn = chip(m.theme.AccentHL, ink, "Cancel")
		confirmBtn = subtleChip(bg, m.theme.Muted, "Yes, wipe history")
	} else {
		cancelBtn = subtleChip(bg, m.theme.Muted, "Cancel")
		confirmBtn = chip(m.theme.DangerColor(), ink, "Yes, wipe history")
	}

	body := []string{
		fillLine(innerW, bg, chip(m.theme.DangerColor(), ink, "Confirm reset")),
		fillLine(innerW, bg, ""),
		fillLine(innerW, bg, fg(m.theme.Foreground, true).Render("Delete all saved speed-test runs?")),
		fillLine(innerW, bg, fg(m.theme.Muted, false).Render(fmt.Sprintf("%d saved run%s will be permanently removed.", m.runCount, plural(m.runCount)))),
		fillLine(innerW, bg, fg(m.theme.Muted, false).Render("Your active theme preference is preserved.")),
		fillLine(innerW, bg, ""),
		fillLine(innerW, bg, cancelBtn, lipgloss.NewStyle().Background(bg).Render("  "), confirmBtn),
		fillLine(innerW, bg, ""),
		fillLine(innerW, bg, fg(m.theme.Muted, false).Render("←/→ select  ·  y confirm  ·  n / esc cancel")),
	}

	panel := lipgloss.NewStyle().
		Border(lipgloss.RoundedBorder()).
		BorderForeground(m.theme.DangerColor()).
		Background(bg).
		Padding(1, 2).
		Width(innerW + 4).
		Render(strings.Join(body, "\n"))

	return apptheme.PaintScreen(m.theme, m.width, m.height, panel)
}

func (m *settingsModel) applyTheme(t apptheme.Theme) {
	m.theme = t
	m.styleSearch()
	for i, n := range m.themeNames {
		if n == t.Name {
			m.themeIdx = i
			break
		}
	}
}

func clampInt(v, lo, hi int) int {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}
