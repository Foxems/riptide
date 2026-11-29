package ui

import (
	"database/sql"
	"errors"
	"fmt"
	"os"
	"strings"
	"sync"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/x/term"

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

	history    []db.TestRun
	historyErr error
	writeBusy  bool // at most one asynchronous database mutation across all screens
	writes     sync.WaitGroup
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
	return a
}

func stdoutIsTTY() bool {
	return term.IsTerminal(os.Stdout.Fd())
}

func (a *App) Init() tea.Cmd {
	if a.startScreen != screenMenu {
		return a.enter(a.startScreen)
	}
	return a.menu.Init()
}

func (a *App) reloadHistory() {
	if a.store == nil {
		a.history = nil
		return
	}
	runs, err := a.store.LatestRuns(historyLimit)
	a.historyErr = err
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
		a.reloadHistory()
		cs := newCardState(a.theme, a.compact)
		a.test = newSpeedModel(cs, a.store)
		a.test.width = a.width
		a.test.height = a.height
		a.test.history = a.history
		if a.historyErr != nil {
			a.test.setToast("History unavailable: " + a.historyErr.Error())
		}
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
	if event, ok := msg.(sessionMsg); ok {
		if !a.activeCard(event.owner) {
			return a, nil
		}
		msg = event.msg
		if batch, ok := msg.(tea.BatchMsg); ok {
			cmds := make([]tea.Cmd, 0, len(batch))
			for _, cmd := range batch {
				cmds = append(cmds, event.owner.scoped(cmd))
			}
			return a, tea.Batch(cmds...)
		}
	}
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
		if a.screen != screenMenu {
			return a, nil
		}
		return a, a.enter(msg.screen)

	case backToMenuMsg:
		a.backToMenu()
		return a, a.menu.resume()

	case themeChangedMsg:
		if a.screen != screenSettings || msg.owner != a.settings {
			return a, nil
		}
		store := a.store
		return a, a.write(writeDone{settings: msg.owner, theme: msg.name}, func() (int64, error) {
			if store == nil {
				return 0, fmt.Errorf("database unavailable")
			}
			return 0, store.SetSetting("theme", msg.name)
		})

	case dbResetMsg:
		if a.screen != screenSettings || msg.owner != a.settings {
			return a, nil
		}
		store := a.store
		return a, a.write(writeDone{settings: msg.owner}, func() (int64, error) { return 0, store.Reset(false) })

	case saveRunMsg:
		if a.screen != screenTest || a.test == nil {
			return a, nil
		}
		if !a.test.gotResult {
			a.test.pendingName = msg.name
			a.test.saving = false
			a.test.setToast("Will save when the test completes")
			return a, nil
		}
		if !a.test.validResult() {
			a.test.saving = false
			return a, nil
		}
		if msg.renameID != a.test.lastSavedID {
			a.test.saving = false
			a.test.setToast("The saved run changed; reopen the save prompt")
			return a, nil
		}
		store := a.store
		a.test.saving = true
		run := a.test.completedRun(msg.name)
		return a, a.write(writeDone{card: a.test.cardState, name: msg.name}, func() (int64, error) {
			if msg.renameID > 0 {
				return msg.renameID, store.RenameRun(msg.renameID, msg.name)
			}
			return store.SaveTestRun(run)
		})
	case writeDone:
		a.writeBusy = false
		a.finishWrite(msg)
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
	a.screen = screenMenu
}

func (a *App) activeCard(c *cardState) bool {
	return c != nil && c.ctx.Err() == nil && ((a.screen == screenTest && a.test != nil && a.test.cardState == c) ||
		(a.screen == screenMonitor && a.monitor != nil && a.monitor.cardState == c))
}

type writeDone struct {
	card        *cardState
	settings    *settingsModel
	theme, name string
	id          int64
	err         error
}

func (a *App) write(result writeDone, action func() (int64, error)) tea.Cmd {
	if a.writeBusy {
		result.err = fmt.Errorf("another database write is pending; retry")
		a.finishWrite(result)
		return nil
	}
	a.writeBusy = true
	done := make(chan writeDone, 1)
	a.writes.Add(1)
	go func() {
		defer a.writes.Done()
		result.id, result.err = action()
		done <- result
	}()
	return func() tea.Msg { return <-done }
}
func (a *App) finishWrite(r writeDone) {
	if a.activeCard(r.card) && a.screen == screenTest {
		m := a.test
		m.saving = false
		if r.err != nil {
			if errors.Is(r.err, sql.ErrNoRows) {
				m.lastSavedID = 0
				m.autoSaved = false
			}
			m.setToast("Save failed: " + r.err.Error())
			return
		}
		m.autoSaved, m.lastSavedID = true, r.id
		if m.savePrompt.active {
			// Completion while typing turns confirmation into a rename of
			// this confirmed row, without replacing the user's input.
			m.savePrompt.renameID = r.id
		}
		a.reloadHistory()
		m.history = a.history
		m.loadAverages()
		if a.historyErr != nil {
			m.setToast("Saved; history unavailable: " + a.historyErr.Error())
		} else {
			m.setToast("Saved · " + r.name)
		}
	}
	if r.settings != nil && a.screen == screenSettings && a.settings == r.settings {
		m := a.settings
		m.flashOK = r.err == nil
		switch {
		case r.err != nil:
			m.flash = "Database write failed: " + r.err.Error()
		case r.theme != "":
			a.applyTheme(r.theme)
			m.flash = "Theme set to " + m.theme.Display
		default:
			m.flash = "Saved history cleared (theme kept)"
			m.refreshStats()
		}
	}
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
	a.writes.Wait()
	if a.store != nil {
		_ = a.store.Close()
	}
}
