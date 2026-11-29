package ui

import (
	"path/filepath"
	"strings"
	"testing"
	"time"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/Foxemsx/riptide/internal/db"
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
		app.Update(cmd())
	}
	if app.theme.Name == "default" {
		t.Fatal("expected theme to change after moving down and applying")
	}

	// Render Speed Test and Bandwidth Monitor views directly without panicking.
	app.Update(menuSelectMsg{screen: screenTest})
	app.Update(tea.WindowSizeMsg{Width: 130, Height: 38})
	if v := app.View(); !strings.Contains(v, "download") {
		t.Fatal("expected Speed Test view to render download metric")
	}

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
