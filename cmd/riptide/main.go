package main

import (
	"flag"
	"fmt"
	"os"
	"runtime/debug"
	"strings"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/term"

	"github.com/Foxemsx/riptide/internal/db"
	"github.com/Foxemsx/riptide/internal/theme"
	"github.com/Foxemsx/riptide/internal/ui"
)

var version = "dev"

func main() { os.Exit(run()) }

func run() int {
	ver := resolveVersion(version)

	var (
		themeFlag      = flag.String("theme", "", "color theme (overrides saved preference)")
		modeFlag       = flag.String("mode", "menu", "start directly in a view: menu, speed, monitor, settings")
		compactFlag    = flag.Bool("compact", false, "use compact single-line header")
		listThemesFlag = flag.Bool("list-themes", false, "list available color themes and exit")
		versionFlag    = flag.Bool("v", false, "print version and exit")
		versionLong    = flag.Bool("version", false, "print version and exit")
	)

	flag.Usage = func() {
		fmt.Fprintf(os.Stderr, "riptide %s — terminal speed test & live bandwidth monitor\n\n", ver)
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
		fmt.Printf("riptide %s\n", ver)
		return 0
	}

	if *listThemesFlag {
		for _, t := range theme.All {
			fmt.Printf("%-12s %s\n", t.Name, t.Tagline)
		}
		return 0
	}

	mode, err := ui.ParseMode(*modeFlag)
	if err != nil {
		fmt.Fprintf(os.Stderr, "riptide: %v\n", err)
		return 2
	}

	if !isTerminal(os.Stdin) || !isTerminal(os.Stdout) {
		fmt.Fprintln(os.Stderr, "riptide: interactive input and output terminals required (see --help)")
		return 2
	}
	if *themeFlag != "" && !isKnownTheme(*themeFlag) {
		fmt.Fprintf(os.Stderr, "riptide: unknown theme %q (see --list-themes)\n", *themeFlag)
		return 2
	}
	store, err := db.Open()
	if err != nil {
		fmt.Fprintf(os.Stderr, "riptide: database unavailable (%v); continuing without history\n", err)
		store = nil
	}

	themeName := "default"
	if store != nil {
		themeName, err = store.LookupSetting("theme", "default")
		if err != nil {
			fmt.Fprintf(os.Stderr, "riptide: could not read saved theme: %v\n", err)
		}
	}
	if *themeFlag != "" {
		themeName = strings.ToLower(strings.TrimSpace(*themeFlag))
		if store != nil {
			if err := store.SetSetting("theme", themeName); err != nil {
				fmt.Fprintf(os.Stderr, "riptide: could not save theme: %v\n", err)
				_ = store.Close()
				return 1
			}
		}
	}
	t := theme.Get(themeName)

	lipgloss.SetHasDarkBackground(true)

	if isTerminal(os.Stdout) {
		fmt.Fprint(os.Stdout, "\x1b]11;"+t.HexBG()+"\a\x1b]10;"+t.HexFG()+"\a")
		defer fmt.Fprint(os.Stdout, "\x1b]111\a\x1b]110\a")
	}

	app := ui.NewAppWithMode(t, *compactFlag, store, ver, mode)
	defer app.Close()

	p := tea.NewProgram(app, tea.WithAltScreen(), tea.WithMouseCellMotion())
	if _, err := p.Run(); err != nil {
		fmt.Fprintf(os.Stderr, "riptide: %v\n", err)
		return 1
	}
	return 0
}

func resolveVersion(ldflagsVersion string) string {
	return resolveVersionFromInfo(ldflagsVersion, debug.ReadBuildInfo)
}

func resolveVersionFromInfo(ldflagsVersion string, read func() (*debug.BuildInfo, bool)) string {
	v := strings.TrimSpace(ldflagsVersion)
	if v != "" && v != "dev" {
		return v
	}
	info, ok := read()
	if !ok || info == nil {
		return "dev"
	}
	if mv := strings.TrimSpace(info.Main.Version); mv != "" && mv != "(devel)" {
		return mv
	}
	var rev string
	var dirty bool
	for _, s := range info.Settings {
		switch s.Key {
		case "vcs.revision":
			rev = s.Value
		case "vcs.modified":
			dirty = s.Value == "true"
		}
	}
	if rev != "" {
		if len(rev) > 7 {
			rev = rev[:7]
		}
		if dirty {
			return "dev-" + rev + "-dirty"
		}
		return "dev-" + rev
	}
	return "dev"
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
	return term.IsTerminal(f.Fd())
}
