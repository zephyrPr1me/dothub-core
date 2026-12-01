package tui

import (
	"os"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/zephyrPr1me/dothub-core/internal/config"
	"github.com/zephyrPr1me/dothub-core/internal/environment"
	"github.com/zephyrPr1me/dothub-core/internal/git"
	"github.com/zephyrPr1me/dothub-core/internal/scanner"
)

// ── messages ─────────────────────────────────────────────────────────────────

// dataLoadedMsg carries the full data payload loaded on startup.
type dataLoadedMsg struct {
	paths       config.Paths
	env         environment.Info
	scanResults []scanner.Result
	manifest    config.Manifest
	logEntries  []git.LogEntry
	diff        string
	repoInit    bool
	hasChanges  bool
	loadErrors  []loadError
}

// ── Init ─────────────────────────────────────────────────────────────────────

// Init runs the initial data-load command.
func (m Model) Init() tea.Cmd {
	return tea.Batch(
		loadData(),
		tea.WindowSize(),
	)
}

// loadData collects all data from existing packages and returns it as a Cmd.
// It never crashes; every failure is captured as a loadError.
func loadData() tea.Cmd {
	return func() tea.Msg {
		msg := dataLoadedMsg{}
		errs := []loadError{}

		// Resolve storage paths.
		paths, err := config.Resolve()
		if err != nil {
			errs = append(errs, loadError{"resolve paths", err})
			msg.loadErrors = errs
			return msg
		}
		msg.paths = paths

		// Environment detection.
		env, err := environment.Detect()
		if err != nil {
			errs = append(errs, loadError{"environment", err})
		}
		msg.env = env

		// Scanner.
		results, err := scanner.Scan()
		if err != nil {
			errs = append(errs, loadError{"scanner", err})
		}
		msg.scanResults = results

		// Repository initialisation check.
		if _, statErr := os.Stat(paths.Manifest); statErr == nil {
			msg.repoInit = true
		}

		// Manifest.
		if msg.repoInit {
			m, mErr := config.Load(paths.Manifest)
			if mErr != nil {
				errs = append(errs, loadError{"manifest", mErr})
				m = config.Manifest{Files: make(map[string]config.FileEntry)}
			}
			msg.manifest = m

			// Git log.
			entries, logErr := git.Log(paths.RepoDir)
			if logErr != nil {
				errs = append(errs, loadError{"git log", logErr})
			}
			msg.logEntries = entries

			// Git diff (staged + unstaged).
			diff, diffErr := git.Diff(paths.RepoDir)
			if diffErr != nil {
				errs = append(errs, loadError{"git diff", diffErr})
			}
			msg.diff = diff
			msg.hasChanges = diff != ""
		} else {
			msg.manifest = config.Manifest{Files: make(map[string]config.FileEntry)}
		}

		msg.loadErrors = errs
		return msg
	}
}

// ── Update ───────────────────────────────────────────────────────────────────

// Update handles all incoming messages.
func (m Model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {

	case tea.WindowSizeMsg:
		m.width = msg.Width
		m.height = msg.Height
		m.ready = true
		return m, nil

	case dataLoadedMsg:
		return m.applyLoadedData(msg), nil

	case tea.KeyMsg:
		return m.handleKey(msg)
	}

	return m, nil
}

// applyLoadedData populates the model from a completed data load.
func (m Model) applyLoadedData(msg dataLoadedMsg) Model {
	m.paths = msg.paths
	m.loadErrors = msg.loadErrors

	// Populate dashboard data.
	m.dashboard.env = msg.env
	m.dashboard.repoInit = msg.repoInit
	m.dashboard.trackedCount = len(msg.manifest.Files)
	m.dashboard.scanResults = msg.scanResults
	m.dashboard.hasChanges = msg.hasChanges
	if len(msg.logEntries) > 0 {
		m.dashboard.recentCommit = msg.logEntries[0]
		m.dashboard.hasCommit = true
	}

	// Populate configs screen.
	m.configs.scanResults = msg.scanResults
	m.configs.manifest = msg.manifest
	m.configs.cursor = 0

	// Populate history screen.
	m.history.entries = msg.logEntries
	m.history.cursor = 0

	// Populate changes screen.
	m.changes.diff = msg.diff
	m.changes.cursor = 0

	return m
}

// handleKey dispatches keyboard input to screen-specific or global handlers.
func (m Model) handleKey(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	// Global shortcuts work on every screen.
	switch msg.String() {
	case "q", "ctrl+c":
		return m, tea.Quit
	case "1":
		m.screen = ScreenDashboard
		return m, nil
	case "2":
		m.screen = ScreenConfigs
		return m, nil
	case "3":
		m.screen = ScreenHistory
		return m, nil
	case "4":
		m.screen = ScreenChanges
		return m, nil
	case "esc":
		m.screen = ScreenDashboard
		return m, nil
	}

	// Screen-local navigation.
	switch m.screen {
	case ScreenConfigs:
		m.configs = handleListNav(msg, m.configs, len(m.configs.scanResults))
	case ScreenHistory:
		m.history = handleHistoryNav(msg, m.history)
	case ScreenChanges:
		m.changes = handleChangesNav(msg, m.changes)
	}

	return m, nil
}

// handleListNav moves the cursor in the configs list.
func handleListNav(msg tea.KeyMsg, c configData, total int) configData {
	if total == 0 {
		return c
	}
	switch msg.String() {
	case "up", "k":
		if c.cursor > 0 {
			c.cursor--
		}
	case "down", "j":
		if c.cursor < total-1 {
			c.cursor++
		}
	}
	return c
}

// handleHistoryNav moves the cursor in the history list.
func handleHistoryNav(msg tea.KeyMsg, h historyData) historyData {
	if len(h.entries) == 0 {
		return h
	}
	switch msg.String() {
	case "up", "k":
		if h.cursor > 0 {
			h.cursor--
		}
	case "down", "j":
		if h.cursor < len(h.entries)-1 {
			h.cursor++
		}
	}
	return h
}

// handleChangesNav scrolls the diff view.
func handleChangesNav(msg tea.KeyMsg, c changesData) changesData {
	switch msg.String() {
	case "up", "k":
		if c.cursor > 0 {
			c.cursor--
		}
	case "down", "j":
		c.cursor++
	}
	return c
}
