package tui

import (
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/zephyrPr1me/dothub-core/internal/config"
	"github.com/zephyrPr1me/dothub-core/internal/environment"
	"github.com/zephyrPr1me/dothub-core/internal/git"
	"github.com/zephyrPr1me/dothub-core/internal/scanner"
)

// windowMsg returns a WindowSizeMsg that marks the model as ready.
func windowMsg() tea.WindowSizeMsg { return tea.WindowSizeMsg{Width: 120, Height: 35} }

// applyWindow applies a WindowSizeMsg to a model and returns the updated model.
func applyWindow(m Model) Model {
	next, _ := m.Update(windowMsg())
	return next.(Model)
}

// sampleData builds a minimal dataLoadedMsg for testing.
func sampleData() dataLoadedMsg {
	return dataLoadedMsg{
		paths: config.Paths{
			DataDir:  "/tmp/dothub-test",
			RepoDir:  "/tmp/dothub-test/repo",
			HomeDir:  "/tmp/dothub-test/repo/home",
			Manifest: "/tmp/dothub-test/repo/manifest.json",
		},
		env: environment.Info{
			Distro:  "Test Linux 1.0",
			Shell:   "/bin/bash",
			Home:    "/home/test",
			GitPath: "/usr/bin/git",
		},
		scanResults: []scanner.Result{
			{RelPath: ".bashrc", AbsPath: "/home/test/.bashrc", Found: true},
			{RelPath: ".zshrc", AbsPath: "/home/test/.zshrc", Found: false},
		},
		manifest: config.Manifest{
			Version: "1",
			Files: map[string]config.FileEntry{
				".bashrc": {
					OriginalPath: "/home/test/.bashrc",
					RepoPath:     "home/.bashrc",
					SHA256:       "abc123",
					UpdatedAt:    "2026-12-01T00:00:00Z",
				},
			},
		},
		logEntries: []git.LogEntry{
			{Hash: "abc1234567890", Date: "2026-12-01 10:00", Message: "initial save"},
			{Hash: "def4567890123", Date: "2026-11-30 09:00", Message: "add zshrc"},
		},
		diff:       "",
		repoInit:   true,
		hasChanges: false,
		loadErrors: nil,
	}
}

// ── Initial state ─────────────────────────────────────────────────────────────

func TestInitialState(t *testing.T) {
	m := New("v0.1.0")

	if m.screen != ScreenDashboard {
		t.Errorf("initial screen = %d, want %d (Dashboard)", m.screen, ScreenDashboard)
	}
	if m.ready {
		t.Error("model should not be ready before receiving WindowSizeMsg")
	}
	if m.version != "v0.1.0" {
		t.Errorf("version = %q, want %q", m.version, "v0.1.0")
	}
}

func TestReadyAfterWindowSizeMsg(t *testing.T) {
	m := New("dev")
	m = applyWindow(m)

	if !m.ready {
		t.Error("model should be ready after WindowSizeMsg")
	}
	if m.width != 120 {
		t.Errorf("width = %d, want 120", m.width)
	}
	if m.height != 35 {
		t.Errorf("height = %d, want 35", m.height)
	}
}

// ── Screen switching ──────────────────────────────────────────────────────────

func TestScreenSwitching(t *testing.T) {
	m := New("dev")
	m = applyWindow(m)

	keys := []struct {
		key    string
		screen Screen
	}{
		{"2", ScreenConfigs},
		{"3", ScreenHistory},
		{"4", ScreenChanges},
		{"1", ScreenDashboard},
	}

	for _, tc := range keys {
		next, _ := m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune(tc.key)})
		m = next.(Model)
		if m.screen != tc.screen {
			t.Errorf("after key %q: screen = %d, want %d", tc.key, m.screen, tc.screen)
		}
	}
}

func TestEscGoesToDashboard(t *testing.T) {
	m := New("dev")
	m = applyWindow(m)

	// Navigate away first.
	next, _ := m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("3")})
	m = next.(Model)
	if m.screen != ScreenHistory {
		t.Fatalf("expected History screen, got %d", m.screen)
	}

	// Esc should return to Dashboard.
	next, _ = m.Update(tea.KeyMsg{Type: tea.KeyEsc})
	m = next.(Model)
	if m.screen != ScreenDashboard {
		t.Errorf("after Esc: screen = %d, want Dashboard", m.screen)
	}
}

// ── Keyboard navigation in lists ─────────────────────────────────────────────

func TestConfigsNavigation(t *testing.T) {
	m := New("dev")
	m = applyWindow(m)

	// Load data with two scan results.
	next, _ := m.Update(sampleData())
	m = next.(Model)

	// Switch to configs screen.
	next, _ = m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("2")})
	m = next.(Model)

	if m.configs.cursor != 0 {
		t.Errorf("initial cursor = %d, want 0", m.configs.cursor)
	}

	// Move down.
	next, _ = m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("j")})
	m = next.(Model)
	if m.configs.cursor != 1 {
		t.Errorf("after j: cursor = %d, want 1", m.configs.cursor)
	}

	// Move down past end — cursor should stay.
	next, _ = m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("j")})
	m = next.(Model)
	if m.configs.cursor != 1 {
		t.Errorf("after j at end: cursor = %d, want 1", m.configs.cursor)
	}

	// Move up.
	next, _ = m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("k")})
	m = next.(Model)
	if m.configs.cursor != 0 {
		t.Errorf("after k: cursor = %d, want 0", m.configs.cursor)
	}

	// Move up past beginning — cursor should stay.
	next, _ = m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("k")})
	m = next.(Model)
	if m.configs.cursor != 0 {
		t.Errorf("after k at start: cursor = %d, want 0", m.configs.cursor)
	}
}

func TestHistoryNavigation(t *testing.T) {
	m := New("dev")
	m = applyWindow(m)

	next, _ := m.Update(sampleData())
	m = next.(Model)

	next, _ = m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("3")})
	m = next.(Model)

	next, _ = m.Update(tea.KeyMsg{Type: tea.KeyDown})
	m = next.(Model)
	if m.history.cursor != 1 {
		t.Errorf("after down: cursor = %d, want 1", m.history.cursor)
	}

	next, _ = m.Update(tea.KeyMsg{Type: tea.KeyUp})
	m = next.(Model)
	if m.history.cursor != 0 {
		t.Errorf("after up: cursor = %d, want 0", m.history.cursor)
	}
}

// ── Empty states ─────────────────────────────────────────────────────────────

func TestEmptyGitHistory(t *testing.T) {
	m := New("dev")
	m = applyWindow(m)

	msg := sampleData()
	msg.logEntries = nil // no commits
	msg.repoInit = true

	next, _ := m.Update(msg)
	m = next.(Model)

	if m.dashboard.hasCommit {
		t.Error("hasCommit should be false when logEntries is nil")
	}
	if len(m.history.entries) != 0 {
		t.Errorf("history entries = %d, want 0", len(m.history.entries))
	}

	// History screen should render without panic.
	next, _ = m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("3")})
	m = next.(Model)
	v := m.View()
	if v == "" {
		t.Error("View() returned empty string for empty history")
	}
}

func TestMissingRepository(t *testing.T) {
	m := New("dev")
	m = applyWindow(m)

	msg := sampleData()
	msg.repoInit = false
	msg.manifest = config.Manifest{Files: make(map[string]config.FileEntry)}
	msg.logEntries = nil

	next, _ := m.Update(msg)
	m = next.(Model)

	if m.dashboard.repoInit {
		t.Error("repoInit should be false")
	}
	if m.dashboard.trackedCount != 0 {
		t.Errorf("trackedCount = %d, want 0", m.dashboard.trackedCount)
	}

	// Dashboard should render without panic.
	v := m.View()
	if v == "" {
		t.Error("View() returned empty string for missing repo")
	}
}

func TestEmptyConfigList(t *testing.T) {
	m := New("dev")
	m = applyWindow(m)

	msg := sampleData()
	msg.scanResults = nil
	msg.manifest = config.Manifest{Files: make(map[string]config.FileEntry)}

	next, _ := m.Update(msg)
	m = next.(Model)

	next, _ = m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("2")})
	m = next.(Model)

	v := m.View()
	if v == "" {
		t.Error("View() returned empty string for empty config list")
	}

	// Navigation on empty list should not panic or change cursor.
	next, _ = m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("j")})
	m = next.(Model)
	if m.configs.cursor != 0 {
		t.Errorf("cursor = %d after j on empty list, want 0", m.configs.cursor)
	}
}

// ── View rendering ────────────────────────────────────────────────────────────

func TestViewNotReadyIsLoading(t *testing.T) {
	m := New("dev")
	v := m.View()
	if v == "" {
		t.Error("View() returned empty string before ready")
	}
}

func TestViewAllScreens(t *testing.T) {
	m := New("dev")
	m = applyWindow(m)

	next, _ := m.Update(sampleData())
	m = next.(Model)

	screens := []struct {
		key    string
		screen Screen
	}{
		{"1", ScreenDashboard},
		{"2", ScreenConfigs},
		{"3", ScreenHistory},
		{"4", ScreenChanges},
	}

	for _, tc := range screens {
		next, _ := m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune(tc.key)})
		m = next.(Model)
		v := m.View()
		if v == "" {
			t.Errorf("screen %d: View() returned empty string", tc.screen)
		}
	}
}

// ── Quit ─────────────────────────────────────────────────────────────────────

func TestQuitKey(t *testing.T) {
	m := New("dev")
	_, cmd := m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("q")})
	if cmd == nil {
		t.Fatal("expected quit cmd, got nil")
	}
	msg := cmd()
	if _, ok := msg.(tea.QuitMsg); !ok {
		t.Errorf("expected QuitMsg, got %T", msg)
	}
}

func TestCtrlCQuits(t *testing.T) {
	m := New("dev")
	_, cmd := m.Update(tea.KeyMsg{Type: tea.KeyCtrlC})
	if cmd == nil {
		t.Fatal("expected quit cmd, got nil")
	}
	msg := cmd()
	if _, ok := msg.(tea.QuitMsg); !ok {
		t.Errorf("expected QuitMsg, got %T", msg)
	}
}

// ── Small terminal ────────────────────────────────────────────────────────────

func TestSmallTerminal(t *testing.T) {
	m := New("dev")
	next, _ := m.Update(tea.WindowSizeMsg{Width: 40, Height: 10})
	m = next.(Model)

	next, _ = m.Update(sampleData())
	m = next.(Model)

	// Should not panic.
	v := m.View()
	if v == "" {
		t.Error("View() returned empty on small terminal")
	}
}

// ── Helpers ───────────────────────────────────────────────────────────────────

func TestOrUnknown(t *testing.T) {
	if orUnknown("") != "unknown" {
		t.Error("orUnknown(\"\") should return \"unknown\"")
	}
	if orUnknown("hello") != "hello" {
		t.Error("orUnknown(\"hello\") should return \"hello\"")
	}
}

func TestTruncate(t *testing.T) {
	if truncate("hello", 0) != "hello" {
		t.Error("truncate with max=0 should return original")
	}
	short := truncate("hello", 10)
	if short != "hello" {
		t.Errorf("truncate(\"hello\", 10) = %q, want \"hello\"", short)
	}
	long := truncate("hello world", 7)
	if len([]rune(long)) > 7 {
		t.Errorf("truncate result too long: %q", long)
	}
}
