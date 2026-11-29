package ui

import (
	"fmt"
	"os"
	"strings"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/Foxemsx/riptide/internal/db"
	apptheme "github.com/Foxemsx/riptide/internal/theme"
)

// Mode identifies the initial screen when launching Riptide.
type Mode string

const (
	ModeMenu     Mode = "menu"
	ModeSpeed    Mode = "speed"
	ModeMonitor  Mode = "monitor"
	ModeSettings Mode = "settings"
)

// ParseMode parses a CLI mode name, returning an error on unknown values.
func ParseMode(s string) (Mode, error) {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case "", "menu":
		return ModeMenu, nil
	case "speed", "test", "speedtest":
		return ModeSpeed, nil
	case "monitor", "bandwidth", "bw":
		return ModeMonitor, nil
	case "settings", "config":
		return ModeSettings, nil
	default:
		return "", fmt.Errorf("unknown mode %q (expected menu, speed, monitor, or settings)", s)
	}
}

// App is the top-level Bubble Tea model and screen router.
type App struct {
	theme       apptheme.Theme
	compact     bool
	store       *db.Store
	version     string
	startScreen screenID
	isTTY       bool

	width  int
	height int

	screen   screenID
	menu     *menuModel
	test     *speedModel
	monitor  *monitorModel
	settings *settingsModel

	history []db.TestRun
}

// NewApp creates the root Riptide model starting at the main menu.
func NewApp(t apptheme.Theme, compact bool, store *db.Store, version string) *App {
	return NewAppWithMode(t, compact, store, version, ModeMenu)
}

// NewAppWithMode creates the root Riptide model starting at the requested mode.
func NewAppWithMode(t apptheme.Theme, compact bool, store *db.Store, version string, mode Mode) *App {
	if version == "" {
		version = "dev"
	}
	start := screenMenu
	switch mode {
	case ModeSpeed:
		start = screenTest
	case ModeMonitor:
		start = screenMonitor
	case ModeSettings:
		start = screenSettings
	}
	a := &App{
		theme:       t,
		compact:     compact,
		store:       store,
		version:     version,
		startScreen: start,
		isTTY:       stdoutIsTTY(),
		screen:      screenMenu,
		menu:        newMenuModel(t, compact, version),
	}
	a.reloadHistory()
	return a
}

func stdoutIsTTY() bool {
	fi, err := os.Stdout.Stat()
	if err != nil {
		return false
	}
	return fi.Mode()&os.ModeCharDevice != 0
}

func (a *App) Init() tea.Cmd {
	menuCmd := a.menu.Init()
	if a.startScreen != screenMenu {
		return tea.Batch(menuCmd, a.enter(a.startScreen))
	}
	return menuCmd
}

func (a *App) reloadHistory() {
	if a.store == nil {
		a.history = nil
		return
	}
	runs, err := a.store.LatestRuns(historyLimit)
	if err != nil {
		a.history = nil
		return
	}
	a.history = runs
}

func (a *App) enter(s screenID) tea.Cmd {
	a.cancelActive()

	switch s {
	case screenTest:
		cs := newCardState(a.theme, a.compact)
		a.test = newSpeedModel(cs, a.store)
		a.test.width = a.width
		a.test.height = a.height
		a.test.history = a.history
		a.test.syncLayout()
		a.screen = screenTest
		return a.test.Start()
	case screenMonitor:
		cs := newCardState(a.theme, a.compact)
		a.monitor = newMonitorModel(cs)
		a.monitor.width = a.width
		a.monitor.height = a.height
		a.monitor.syncLayout()
		a.screen = screenMonitor
		return a.monitor.Start()
	case screenSettings:
		a.settings = newSettingsModel(a.theme, a.compact, a.store, a.version)
		a.settings.width = a.width
		a.settings.height = a.height
		a.screen = screenSettings
		return a.settings.Init()
	default:
		a.screen = screenMenu
		return nil
	}
}

func (a *App) applyTheme(name string) {
	t := apptheme.Get(name)
	a.theme = t
	if a.isTTY {
		fmt.Fprint(os.Stdout, "\x1b]11;"+t.HexBG()+"\a\x1b]10;"+t.HexFG()+"\a")
	}
	if a.menu != nil {
		a.menu.applyTheme(t)
	}
	if a.settings != nil {
		a.settings.applyTheme(t)
	}
	if a.test != nil {
		a.test.setTheme(t)
	}
	if a.monitor != nil {
		a.monitor.setTheme(t)
	}
}

func (a *App) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		a.width = msg.Width
		a.height = msg.Height
		if a.menu != nil {
			a.menu.width = msg.Width
			a.menu.height = msg.Height
		}
		if a.test != nil {
			a.test.width = msg.Width
			a.test.height = msg.Height
			a.test.syncLayout()
			a.test.savePrompt.width = msg.Width
			a.test.savePrompt.height = msg.Height
		}
		if a.monitor != nil {
			a.monitor.width = msg.Width
			a.monitor.height = msg.Height
			a.monitor.syncLayout()
		}
		if a.settings != nil {
			a.settings.width = msg.Width
			a.settings.height = msg.Height
		}
		return a, nil

	case tea.KeyMsg:
		if msg.String() == "ctrl+c" {
			a.cancelActive()
			return a, tea.Quit
		}
		if msg.String() == "t" && !a.isTypingInput() {
			a.compact = !a.compact
			if a.menu != nil {
				a.menu.compact = a.compact
			}
			if a.test != nil {
				a.test.compact = a.compact
			}
			if a.monitor != nil {
				a.monitor.compact = a.compact
			}
			if a.settings != nil {
				a.settings.compact = a.compact
			}
			return a, nil
		}

	case menuSelectMsg:
		return a, a.enter(msg.screen)

	case backToMenuMsg:
		a.backToMenu()
		return a, nil

	case themeChangedMsg:
		a.applyTheme(msg.name)
		return a, nil

	case dbResetMsg:
		a.reloadHistory()
		if a.test != nil {
			a.test.history = a.history
			a.test.loadAverages()
		}
		return a, nil

	case saveRunMsg:
		if a.store != nil {
			if msg.renameID > 0 {
				if err := a.store.RenameRun(msg.renameID, msg.run.Name); err == nil {
					a.reloadHistory()
					if a.test != nil {
						a.test.history = a.history
						a.test.loadAverages()
						a.test.setToast("Renamed · " + msg.run.Name)
					}
				}
			} else if id, err := a.store.SaveTestRun(msg.run); err == nil {
				a.reloadHistory()
				if a.test != nil {
					a.test.lastSavedID = id
					a.test.history = a.history
					a.test.loadAverages()
					a.test.setToast("Saved · " + msg.run.Name)
				}
			}
		}
		return a, nil

	case updateCheckMsg:
		if a.menu != nil {
			a.menu.Update(msg)
		}
		return a, nil
	}

	switch a.screen {
	case screenMenu:
		cmd, quit := a.menu.Update(msg)
		if quit {
			a.cancelActive()
			return a, tea.Quit
		}
		return a, cmd
	case screenTest:
		if a.test == nil {
			return a, nil
		}
		cmd, quit := a.test.Update(msg)
		if quit {
			a.cancelActive()
			return a, tea.Quit
		}
		return a, cmd
	case screenMonitor:
		if a.monitor == nil {
			return a, nil
		}
		cmd, quit := a.monitor.Update(msg)
		if quit {
			a.cancelActive()
			return a, tea.Quit
		}
		return a, cmd
	case screenSettings:
		if a.settings == nil {
			return a, nil
		}
		return a, a.settings.Update(msg)
	}
	return a, nil
}

func (a *App) isTypingInput() bool {
	if a.screen == screenSettings && a.settings != nil && a.settings.focus == focusSearch {
		return true
	}
	if a.screen == screenTest && a.test != nil && a.test.savePrompt.active {
		return true
	}
	return false
}

func (a *App) backToMenu() {
	a.cancelActive()
	a.reloadHistory()
	a.screen = screenMenu
}

func (a *App) cancelActive() {
	if a.test != nil && a.test.cancel != nil {
		a.test.cancel()
	}
	if a.monitor != nil && a.monitor.cancel != nil {
		a.monitor.cancel()
	}
}

func (a *App) View() string {
	switch a.screen {
	case screenTest:
		if a.test != nil {
			return a.test.View()
		}
	case screenMonitor:
		if a.monitor != nil {
			return a.monitor.View()
		}
	case screenSettings:
		if a.settings != nil {
			return a.settings.View()
		}
	}
	return a.menu.View()
}

// Close cancels background work and closes the SQLite handle.
func (a *App) Close() {
	a.cancelActive()
	if a.store != nil {
		_ = a.store.Close()
	}
}
