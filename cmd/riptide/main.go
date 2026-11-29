package main

import (
	"flag"
	"fmt"
	"os"
	"strings"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"

	"github.com/Foxemsx/riptide/internal/db"
	"github.com/Foxemsx/riptide/internal/theme"
	"github.com/Foxemsx/riptide/internal/ui"
)

var version = "dev"

func main() {
	var (
		themeFlag      = flag.String("theme", "", "color theme (overrides saved preference)")
		modeFlag       = flag.String("mode", "menu", "start directly in a view: menu, speed, monitor, settings")
		compactFlag    = flag.Bool("compact", false, "use compact single-line header")
		listThemesFlag = flag.Bool("list-themes", false, "list available color themes and exit")
		versionFlag    = flag.Bool("v", false, "print version and exit")
		versionLong    = flag.Bool("version", false, "print version and exit")
	)

	flag.Usage = func() {
		fmt.Fprintf(os.Stderr, "riptide %s — terminal speed test & live bandwidth monitor\n\n", version)
		fmt.Fprintf(os.Stderr, "Usage:\n  riptide [flags]\n\nFlags:\n")
		flag.PrintDefaults()
		fmt.Fprintf(os.Stderr, "\nExamples:\n")
		fmt.Fprintf(os.Stderr, "  riptide\n")
		fmt.Fprintf(os.Stderr, "  riptide --mode speed\n")
		fmt.Fprintf(os.Stderr, "  riptide --mode monitor --compact\n")
		fmt.Fprintf(os.Stderr, "  riptide --theme tokyo\n")
	}
	flag.Parse()

	if *versionFlag || *versionLong {
		fmt.Printf("riptide %s\n", version)
		return
	}

	if *listThemesFlag {
		for _, t := range theme.All {
			fmt.Printf("%-12s %s\n", t.Name, t.Tagline)
		}
		return
	}

	mode, err := ui.ParseMode(*modeFlag)
	if err != nil {
		fmt.Fprintf(os.Stderr, "riptide: %v\n", err)
		os.Exit(2)
	}

	store, err := db.Open()
	if err != nil {
		fmt.Fprintf(os.Stderr, "riptide: database unavailable (%v); continuing without history\n", err)
		store = nil
	}

	themeName := "default"
	if store != nil {
		themeName = store.GetSetting("theme", "default")
	}
	if *themeFlag != "" {
		if !isKnownTheme(*themeFlag) {
			fmt.Fprintf(os.Stderr, "riptide: unknown theme %q (run --list-themes to see options)\n", *themeFlag)
			if store != nil {
				_ = store.Close()
			}
			os.Exit(2)
		}
		themeName = strings.ToLower(strings.TrimSpace(*themeFlag))
		if store != nil {
			_ = store.SetSetting("theme", themeName)
		}
	}
	t := theme.Get(themeName)

	lipgloss.SetHasDarkBackground(true)

	if isTerminal(os.Stdout) {
		fmt.Fprint(os.Stdout, "\x1b]11;"+t.HexBG()+"\a\x1b]10;"+t.HexFG()+"\a")
		defer fmt.Fprint(os.Stdout, "\x1b]111\a\x1b]110\a")
	}

	app := ui.NewAppWithMode(t, *compactFlag, store, version, mode)
	defer app.Close()

	p := tea.NewProgram(app, tea.WithAltScreen(), tea.WithMouseCellMotion())
	if _, err := p.Run(); err != nil {
		fmt.Fprintf(os.Stderr, "riptide: %v\n", err)
		os.Exit(1)
	}
}

func isKnownTheme(name string) bool {
	want := strings.ToLower(strings.TrimSpace(name))
	for _, n := range theme.Names() {
		if n == want {
			return true
		}
	}
	return false
}

func isTerminal(f *os.File) bool {
	fi, err := f.Stat()
	if err != nil {
		return false
	}
	return fi.Mode()&os.ModeCharDevice != 0
}
