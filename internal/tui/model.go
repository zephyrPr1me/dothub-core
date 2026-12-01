package tui

import (
	"github.com/zephyrPr1me/dothub-core/internal/config"
	"github.com/zephyrPr1me/dothub-core/internal/environment"
	"github.com/zephyrPr1me/dothub-core/internal/git"
	"github.com/zephyrPr1me/dothub-core/internal/scanner"
)

// Screen identifies which view is active.
type Screen int

const (
	ScreenDashboard Screen = iota
	ScreenConfigs
	ScreenHistory
	ScreenChanges
)

// dashboardData holds everything the dashboard screen displays.
type dashboardData struct {
	env          environment.Info
	repoInit     bool
	trackedCount int
	recentCommit git.LogEntry
	hasCommit    bool
	hasChanges   bool
	scanResults  []scanner.Result
}

// configData holds the data for the configurations screen.
type configData struct {
	scanResults []scanner.Result
	manifest    config.Manifest
	cursor      int
}

// historyData holds the data for the git history screen.
type historyData struct {
	entries []git.LogEntry
	cursor  int
}

// changesData holds the data for the changes screen.
type changesData struct {
	diff   string
	cursor int
}

// loadError records a non-fatal error that occurred while loading data.
type loadError struct {
	context string
	err     error
}

// Model is the root Bubble Tea model.
type Model struct {
	// layout
	width  int
	height int

	// navigation
	screen Screen

	// data
	dashboard dashboardData
	configs   configData
	history   historyData
	changes   changesData

	// non-fatal load errors shown in the UI
	loadErrors []loadError

	// shared paths resolved once
	paths config.Paths

	// styles, computed once
	st styles

	// version string injected by the caller
	version string

	// ready is true once the first WindowSizeMsg has been received
	ready bool
}

// New constructs the initial model. version is the string from ldflags.
// Data loading is deferred to Init/Update via Cmd.
func New(version string) Model {
	return Model{
		version: version,
		screen:  ScreenDashboard,
		st:      newStyles(),
	}
}
