package ui

import (
	"context"
	"database/sql"
	"errors"
	"math"
	"path/filepath"
	"strings"
	"testing"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"

	"github.com/Foxemsx/riptide/internal/db"
	"github.com/Foxemsx/riptide/internal/engine"
	apptheme "github.com/Foxemsx/riptide/internal/theme"
)

func TestUnitFormatting(t *testing.T) {
	num, unit := unitAuto.formatValue(1250)
	if strings.TrimSpace(num) != "1.25" || unit != "Gbps" {
		t.Fatalf("auto 1250 Mbps = %q %q", num, unit)
	}
	num, unit = unitMB.formatValue(80)
	if strings.TrimSpace(num) != "10.00" || unit != "MB/s" {
		t.Fatalf("MB/s 80 Mbps = %q %q", num, unit)
	}
	if got := formatBytes(1536 * 1024); got != "1.5 MB" {
		t.Fatalf("formatBytes = %q, want 1.5 MB", got)
	}
}

func TestRetiredSessionCannotMutateOrRearm(t *testing.T) {
	app := NewApp(apptheme.DefaultTheme, false, nil, "dev")
	defer app.Close()
	app.enter(screenTest)
	old := app.test.cardState
	app.test.reset() // Commands are deliberately not started.
	for _, msg := range []tea.Msg{tickMsg{}, phaseMsg{engine.PhaseUpload}, sampleMsg{}, resultMsg{}, saveRunMsg{}, backToMenuMsg{}} {
		if _, cmd := app.Update(sessionMsg{old, msg}); cmd != nil {
			t.Fatalf("stale %T rearmed", msg)
		}
	}
	if app.test.gotResult || app.test.phase != engine.PhaseInit || app.screen != screenTest {
		t.Fatal("retired run altered new session")
	}
	app.enter(screenMonitor)
	old = app.monitor.cardState
	app.monitor.reset()
	for _, msg := range []tea.Msg{pingMsg{9}, appsSnapMsg{}, appsPollTickMsg{}, tickMsg{}} {
		if _, cmd := app.Update(sessionMsg{old, msg}); cmd != nil {
			t.Fatalf("stale monitor %T rearmed", msg)
		}
	}
	if app.monitor.pingDone {
		t.Fatal("stale ping accepted")
	}
}

func TestModalDoesNotStopCadenceOrNavigate(t *testing.T) {
	m := newSpeedModel(newCardState(apptheme.DefaultTheme, false), nil)
	defer m.cancel()
	m.savePrompt.open(0, 1, 1, 1)
	for _, msg := range []tea.Msg{tickMsg{}, phaseMsg{engine.PhaseUpload}, sampleMsg{engine.Sample{Rate: 100, Phase: engine.PhaseUpload}}} {
		if cmd, _ := m.Update(msg); cmd == nil {
			t.Fatalf("modal swallowed %T", msg)
		}
	}
	if cmd, _ := m.Update(tea.KeyMsg{Type: tea.KeyEsc}); cmd != nil || m.savePrompt.active {
		t.Fatal("Esc did not exclusively dismiss the modal")
	}
}

func TestNameDuringRunUsesCompletedMetrics(t *testing.T) {
	store, err := db.OpenPath(filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatal(err)
	}
	app := NewApp(apptheme.DefaultTheme, false, store, "dev")
	defer app.Close()
	app.enter(screenTest)
	m := app.test
	m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'s'}})
	if !m.savePrompt.active {
		t.Fatal("could not name a live run")
	}
	m.savePrompt.input.SetValue("My connection")
	request, _ := m.Update(tea.KeyMsg{Type: tea.KeyEnter})
	if _, write := app.Update(request()); write != nil {
		t.Fatal("persisted incomplete sample")
	}
	request, _ = m.Update(resultMsg{engine.Result{DownloadMbps: 30, UploadMbps: 10, PingMs: 5}})
	_, write := app.Update(request())
	app.Update(write())
	runs, err := store.LatestRuns(2)
	if err != nil || len(runs) != 1 || runs[0].Name != "My connection" || runs[0].UploadMbps != 10 || !m.autoSaved {
		t.Fatalf("saved runs: %+v err=%v", runs, err)
	}
}

func TestAutosaveIndependentOfNaming(t *testing.T) {
	for _, timing := range []string{"before open", "during edit", "after escape", "rename after insert"} {
		t.Run(timing, func(t *testing.T) {
			store, err := db.OpenPath(filepath.Join(t.TempDir(), "test.db"))
			if err != nil {
				t.Fatal(err)
			}
			app := NewApp(apptheme.DefaultTheme, false, store, "dev")
			defer app.Close()
			app.enter(screenTest)
			m := app.test
			result := func() tea.Cmd {
				request, _ := m.Update(resultMsg{engine.Result{DownloadMbps: 30, UploadMbps: 10, PingMs: 5}})
				if request == nil {
					t.Fatal("completion failed to schedule automatic history")
				}
				_, ack := app.Update(request())
				return ack
			}
			var ack tea.Cmd
			if timing == "before open" {
				app.Update(result()())
			}
			m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'s'}})
			m.savePrompt.input.SetValue("edited name")
			if timing == "during edit" || timing == "rename after insert" {
				ack = result()
				if cmd, _ := m.Update(tea.KeyMsg{Type: tea.KeyEnter}); cmd != nil || !m.savePrompt.active {
					t.Fatal("in-flight insertion should retain draft, not start another write")
				}
			}
			if timing == "rename after insert" {
				app.Update(ack())
				id := m.lastSavedID
				request, _ := m.Update(tea.KeyMsg{Type: tea.KeyEnter})
				_, rename := app.Update(request())
				app.Update(rename())
				if id == 0 || id != m.lastSavedID {
					t.Fatal("confirmation did not rename the confirmed row")
				}
			} else {
				_, cmd := app.Update(tea.KeyMsg{Type: tea.KeyEsc})
				if cmd != nil || m.savePrompt.active || app.screen != screenTest {
					t.Fatal("Esc did more than close naming prompt")
				}
				if ack != nil {
					app.Update(ack())
				} else if timing == "after escape" {
					app.Update(result()())
				}
			}
			runs, err := store.LatestRuns(2)
			if err != nil || len(runs) != 1 || (runs[0].Name == "edited name") != (timing == "rename after insert") {
				t.Fatalf("unexpected history: %+v, %v", runs, err)
			}
		})
	}
}

func TestAppsPollAndFailedPing(t *testing.T) {
	m := newMonitorModel(newCardState(apptheme.DefaultTheme, false))
	defer m.cancel()
	toggle := tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'a'}}
	cmd, _ := m.Update(toggle)
	if cmd == nil || !m.appsLoading {
		t.Fatal("first scan not scheduled")
	}
	m.Update(appsSnapMsg{map[string]int{"fixture": 1}})
	m.Update(toggle)
	if cmd, _ = m.Update(toggle); cmd != nil || !m.appsScheduled {
		t.Fatal("duplicate poll after toggling panel")
	}
	m.Update(pingMsg{12})
	m.Update(pingMsg{-1})
	if m.pingDone {
		t.Fatal("failed ping retained previous reading")
	}
}

func TestSaveRequiresConfirmedValidResult(t *testing.T) {
	path := filepath.Join(t.TempDir(), "riptide.db")
	s, err := db.OpenPath(path)
	if err != nil {
		t.Fatal(err)
	}
	app := NewApp(apptheme.DefaultTheme, false, s, "dev")
	defer app.Close()
	app.enter(screenTest)
	m := app.test
	for _, r := range []engine.Result{
		{DownloadMbps: 1, UploadMbps: 2, PingMs: 3, Err: errors.New("probe failed")},
		{DownloadMbps: 1, Err: context.Canceled},
		{DownloadMbps: math.NaN(), UploadMbps: 2, PingMs: 3},
	} {
		m.err = nil
		if cmd, _ := m.Update(resultMsg{r}); cmd != nil || m.autoSaved {
			t.Fatalf("invalid result saved: %+v", r)
		}
	}
	m.err = nil
	valid := engine.Result{DownloadMbps: 40, UploadMbps: 20, PingMs: 10}
	lock, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatal(err)
	}
	defer lock.Close()
	lock.SetMaxOpenConns(1)
	if _, err = lock.Exec("BEGIN IMMEDIATE"); err != nil {
		t.Fatal(err)
	}
	request, _ := m.Update(resultMsg{valid})
	if request == nil || m.autoSaved {
		t.Fatal("invalid pending state")
	}
	_, persist := app.Update(request())
	if persist == nil {
		t.Fatal("write not scheduled")
	}
	app.Update(persist())
	if m.saving || m.lastSavedID != 0 || m.autoSaved || !strings.Contains(m.toastText, "failed") {
		t.Fatalf("busy write falsely confirmed: %q", m.toastText)
	}
	if _, err = lock.Exec("ROLLBACK"); err != nil {
		t.Fatal(err)
	}
	m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'s'}})
	if cmd, _ := m.Update(tea.KeyMsg{Type: tea.KeyEsc}); cmd != nil || m.saving {
		t.Fatal("Esc retried a failed save")
	}
	if n, err := s.CountRuns(); err != nil || n != 0 {
		t.Fatalf("unexpected history after cancel: %d %v", n, err)
	}
	_, persist = app.Update(m.autoSaveCmd()())
	done := persist()
	m.reset()
	app.Update(done)
	if m.lastSavedID != 0 || m.autoSaved {
		t.Fatal("old write completion changed a new run")
	}
	if n, err := s.CountRuns(); err != nil || n != 1 {
		t.Fatalf("confirmed writes: %d %v", n, err)
	}
}

func TestSmallScreenBounds(t *testing.T) {
	app := NewApp(apptheme.DefaultTheme, false, nil, "dev")
	defer app.Close()
	for _, screen := range []screenID{screenMenu, screenSettings, screenMonitor, screenTest} {
		app.enter(screen)
		app.Update(tea.WindowSizeMsg{Width: 32, Height: 10})
		v := app.View()
		if lipgloss.Width(v) > 32 || lipgloss.Height(v) > 10 {
			t.Fatalf("screen %d exceeded bounds: %dx%d", screen, lipgloss.Width(v), lipgloss.Height(v))
		}
	}
}

func TestDisplayAndBrowserBoundaries(t *testing.T) {
	if allowedLink("https://example.org/") || hyperlink("not a project URL", "label") != "label" {
		t.Fatal("untrusted clickable link")
	}
	if !allowedLink(aboutGitHubURL) || !allowedLink(aboutBMCURL) {
		t.Fatal("missing trusted link")
	}
	if got := plainText("one\ntwo\tthree"); got != "onetwothree" {
		t.Fatalf("control characters in label: %q", got)
	}
}

func TestActivityGradingAndDuration(t *testing.T) {
	th := apptheme.DefaultTheme
	if lbl, _ := gradeActivity(th, 120, 40, 12, "gaming"); lbl != "Perfect" {
		t.Fatalf("gaming grade = %q, want Perfect", lbl)
	}
	if lbl, _ := gradeActivity(th, 10, 2, 150, "gaming"); lbl != "Bad" {
		t.Fatalf("gaming bad grade = %q, want Bad", lbl)
	}
	if lbl, _ := gradeActivity(th, 30, 10, 20, "4k"); lbl != "Good" {
		t.Fatalf("4k grade = %q, want Good", lbl)
	}
	if got := estimateDuration(1, 80); got != "1m 40s" {
		t.Fatalf("estimateDuration(1GB, 80Mbps) = %q, want 1m 40s", got)
	}
}

func TestGraphRender(t *testing.T) {
	th := apptheme.DefaultTheme
	g := newGraph(24, 6, th.GraphDownBottom, th.GraphDownTop, th.AppBg)
	if empty := g.View(); empty == "" {
		t.Fatal("expected non-empty placeholder graph")
	}
	for _, v := range []float64{10, 50, 120, 95, 180, 140} {
		g.push(v)
	}
	out := g.View()
	if got := strings.Count(out, "\n") + 1; got != 6 {
		t.Fatalf("graph height = %d, want 6", got)
	}
	if g.ScaleMax() <= 180 {
		t.Fatalf("ScaleMax = %v, expected headroom above 180", g.ScaleMax())
	}
}

func TestParseMode(t *testing.T) {
	for _, tc := range []struct {
		in   string
		want Mode
	}{
		{"", ModeMenu},
		{"menu", ModeMenu},
		{"speed", ModeSpeed},
		{"monitor", ModeMonitor},
		{"settings", ModeSettings},
	} {
		got, err := ParseMode(tc.in)
		if err != nil || got != tc.want {
			t.Fatalf("ParseMode(%q) = (%q, %v), want %q", tc.in, got, err, tc.want)
		}
	}
	if _, err := ParseMode("invalid"); err == nil {
		t.Fatal("expected error for invalid mode")
	}
}

func TestAppNavigationAndViews(t *testing.T) {
	store, err := db.OpenPath(filepath.Join(t.TempDir(), "riptide.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()

	_, _ = store.SaveTestRun(db.TestRun{
		Name:         "Baseline",
		Kind:         "speed",
		DownloadMbps: 240,
		UploadMbps:   45,
		PingMs:       11,
		CreatedAt:    time.Now(),
	})

	app := NewApp(apptheme.DefaultTheme, false, store, "v2.0.0")
	app.isTTY = false
	defer app.Close()

	sizes := []tea.WindowSizeMsg{
		{Width: 140, Height: 42},
		{Width: 80, Height: 24},
		{Width: 60, Height: 22},
	}

	for _, sz := range sizes {
		app.Update(sz)
		if v := app.View(); v == "" {
			t.Fatalf("menu view empty at %dx%d", sz.Width, sz.Height)
		}
	}

	// Enter Settings, browse themes, apply one, and return to menu.
	app.Update(menuSelectMsg{screen: screenSettings})
	app.Update(tea.WindowSizeMsg{Width: 120, Height: 36})
	if v := app.View(); !strings.Contains(v, "Themes") {
		t.Fatal("expected Settings view to render Themes")
	}
	app.Update(tea.KeyMsg{Type: tea.KeyDown})
	cmd := app.settings.applyThemeCmd()
	if cmd != nil {
		_, persist := app.Update(cmd())
		if persist == nil {
			t.Fatal("theme persistence not scheduled")
		}
		app.Update(persist())
	}
	if app.theme.Name == "default" {
		t.Fatal("expected theme to change after moving down and applying")
	}

	// Render Speed Test and Bandwidth Monitor views directly without panicking.
	app.Update(backToMenuMsg{})
	app.Update(menuSelectMsg{screen: screenTest})
	app.Update(tea.WindowSizeMsg{Width: 130, Height: 38})
	if v := app.View(); !strings.Contains(v, "download") {
		t.Fatal("expected Speed Test view to render download metric")
	}

	app.Update(backToMenuMsg{})
	app.Update(menuSelectMsg{screen: screenMonitor})
	app.Update(tea.WindowSizeMsg{Width: 130, Height: 38})
	app.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'a'}})
	if v := app.View(); !strings.Contains(v, "Active apps") {
		t.Fatal("expected Bandwidth Monitor with apps panel open")
	}

	app.Update(backToMenuMsg{})
	if app.screen != screenMenu {
		t.Fatalf("expected return to menu, got screen %v", app.screen)
	}
}
