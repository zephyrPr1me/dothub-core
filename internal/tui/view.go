package tui

import (
	"fmt"
	"strings"

	"charm.land/lipgloss/v2"
	"github.com/zephyrPr1me/dothub-core/internal/git"
)

const (
	tabDashboard = "1 Dashboard"
	tabConfigs   = "2 Configs"
	tabHistory   = "3 History"
	tabChanges   = "4 Changes"
)

var tabNames = []string{tabDashboard, tabConfigs, tabHistory, tabChanges}

// View returns the full frame as a string for Bubble Tea to render.
func (m Model) View() string {
	if !m.ready {
		return "  Loading…\n"
	}

	// Reserve rows: 3 (header) + 2 (tab bar) + 1 (footer) = 6 overhead.
	const overhead = 6
	contentH := m.height - overhead
	if contentH < 4 {
		contentH = 4
	}
	contentW := m.width
	if contentW < 40 {
		contentW = 40
	}

	header := m.renderHeader(contentW)
	tabs := m.renderTabs(contentW)
	body := m.renderBody(contentW, contentH)
	footer := m.renderFooter(contentW)

	return lipgloss.JoinVertical(lipgloss.Left, header, tabs, body, footer)
}

// ── Header ───────────────────────────────────────────────────────────────────

func (m Model) renderHeader(w int) string {
	title := m.st.title.Render("  DotHub Core")
	ver := m.st.subtitle.Render("  v" + m.version)
	right := m.st.dimmed.Render("dotfile manager · Kiroween 2026  ")

	leftPart := title + "  " + ver
	rightPart := right

	leftW := lipgloss.Width(leftPart)
	rightW := lipgloss.Width(rightPart)
	pad := w - leftW - rightW
	if pad < 0 {
		pad = 0
	}

	return leftPart + strings.Repeat(" ", pad) + rightPart
}

// ── Tabs ─────────────────────────────────────────────────────────────────────

func (m Model) renderTabs(w int) string {
	var parts []string
	for i, name := range tabNames {
		s := Screen(i)
		if s == m.screen {
			parts = append(parts, m.st.activeTab.Render(" "+name+" "))
		} else {
			parts = append(parts, m.st.tab.Render(" "+name+" "))
		}
	}

	bar := strings.Join(parts, m.st.separator.Render(" │ "))
	line := lipgloss.NewStyle().
		BorderBottom(true).
		BorderStyle(lipgloss.NormalBorder()).
		BorderForeground(colBorder).
		Width(w).
		Render(bar)
	return line
}

// ── Body ─────────────────────────────────────────────────────────────────────

func (m Model) renderBody(w, h int) string {
	switch m.screen {
	case ScreenDashboard:
		return m.renderDashboard(w, h)
	case ScreenConfigs:
		return m.renderConfigs(w, h)
	case ScreenHistory:
		return m.renderHistory(w, h)
	case ScreenChanges:
		return m.renderChanges(w, h)
	}
	return ""
}

// ── Footer ───────────────────────────────────────────────────────────────────

func (m Model) renderFooter(w int) string {
	hints := []string{
		m.st.keyHint.Render("↑/k") + " up",
		m.st.keyHint.Render("↓/j") + " down",
		m.st.keyHint.Render("1-4") + " screens",
		m.st.keyHint.Render("esc") + " dashboard",
		m.st.keyHint.Render("q") + " quit",
	}
	content := strings.Join(hints, "  ")
	return lipgloss.NewStyle().
		BorderTop(true).
		BorderStyle(lipgloss.NormalBorder()).
		BorderForeground(colBorder).
		Foreground(colSubtext).
		Width(w).
		Padding(0, 1).
		Render(content)
}

// ── Dashboard screen ─────────────────────────────────────────────────────────

func (m Model) renderDashboard(w, h int) string {
	d := m.dashboard

	// Left column: environment info.
	leftLines := []string{
		m.st.info.Bold(true).Render("Environment"),
		m.st.separator.Render(strings.Repeat("─", 24)),
		m.renderKV("Distro", orUnknown(d.env.Distro)),
		m.renderKV("Shell", orUnknown(d.env.Shell)),
		m.renderKV("Home", orUnknown(d.env.Home)),
		m.renderKV("Git", m.gitStatus(d.env.GitPath)),
		"",
		m.st.info.Bold(true).Render("Repository"),
		m.st.separator.Render(strings.Repeat("─", 24)),
		m.renderKV("Initialised", m.boolStatus(d.repoInit, "yes", "no — run dothub init")),
		m.renderKV("Tracked files", fmt.Sprintf("%d", d.trackedCount)),
		m.renderKV("Uncommitted changes", m.boolStatus(d.hasChanges, "yes", "none")),
	}
	if d.hasCommit {
		leftLines = append(leftLines,
			m.renderKV("Last commit", git.ShortHash(d.recentCommit.Hash)+" — "+d.recentCommit.Message),
			m.renderKV("Commit date", d.recentCommit.Date),
		)
	} else {
		leftLines = append(leftLines,
			m.renderKV("Last commit", m.st.dimmed.Render("none yet")),
		)
	}

	left := m.st.panel.
		Width(w/2 - 2).
		Height(h - 2).
		Render(strings.Join(leftLines, "\n"))

	// Right column: scan summary.
	rightLines := []string{
		m.st.info.Bold(true).Render("Config File Scan"),
		m.st.separator.Render(strings.Repeat("─", 24)),
	}
	if len(d.scanResults) == 0 {
		rightLines = append(rightLines, m.st.dimmed.Render("  no results"))
	} else {
		for _, r := range d.scanResults {
			if r.Found {
				rightLines = append(rightLines, m.st.good.Render("  ✓ ")+m.st.normal.Render(r.RelPath))
			} else {
				rightLines = append(rightLines, m.st.dimmed.Render("  ✗ ")+m.st.dimmed.Render(r.RelPath))
			}
		}
	}

	// Load errors, if any.
	if len(m.loadErrors) > 0 {
		rightLines = append(rightLines, "", m.st.warn.Render("Warnings"))
		for _, e := range m.loadErrors {
			rightLines = append(rightLines, m.st.warn.Render("  ! "+e.context+": "+e.err.Error()))
		}
	}

	right := m.st.panel.
		Width(w - w/2 - 2).
		Height(h - 2).
		Render(strings.Join(rightLines, "\n"))

	return lipgloss.JoinHorizontal(lipgloss.Top, left, right)
}

func (m Model) renderKV(label, value string) string {
	l := m.st.label.Render(fmt.Sprintf("  %-22s", label))
	return l + " " + m.st.value.Render(value)
}

func (m Model) gitStatus(path string) string {
	if path == "" {
		return m.st.bad.Render("not found")
	}
	return m.st.good.Render("✓ " + path)
}

func (m Model) boolStatus(ok bool, good, bad string) string {
	if ok {
		return m.st.good.Render(good)
	}
	return m.st.warn.Render(bad)
}

// ── Configs screen ───────────────────────────────────────────────────────────

func (m Model) renderConfigs(w, h int) string {
	c := m.configs
	manifest := c.manifest

	lines := []string{
		m.st.info.Bold(true).Render("Configuration Files"),
		m.st.separator.Render(strings.Repeat("─", w-6)),
		fmt.Sprintf("  %s%-32s  %s  %s",
			m.st.label.Render(""),
			m.st.label.Render("Path"),
			m.st.label.Render("On Disk"),
			m.st.label.Render("Tracked")),
		m.st.separator.Render(strings.Repeat("─", w-6)),
	}

	for i, r := range c.scanResults {
		_, tracked := manifest.Files[r.RelPath]
		onDiskStr := m.st.dimmed.Render("✗")
		if r.Found {
			onDiskStr = m.st.good.Render("✓")
		}
		trackedStr := m.st.dimmed.Render("—")
		if tracked {
			trackedStr = m.st.good.Render("✓")
		}

		cursor := "  "
		pathStyle := m.st.normal
		if i == c.cursor {
			cursor = m.st.selected.Render("▶ ")
			pathStyle = m.st.selected
		}

		line := fmt.Sprintf("%s%-32s  %-10s  %s",
			cursor,
			pathStyle.Render(r.RelPath),
			onDiskStr,
			trackedStr,
		)
		lines = append(lines, line)
	}

	if len(c.scanResults) == 0 {
		lines = append(lines, "", m.st.dimmed.Render("  No configuration files found."))
	}

	return m.st.panel.Width(w - 2).Height(h - 2).Render(strings.Join(lines, "\n"))
}

// ── History screen ───────────────────────────────────────────────────────────

func (m Model) renderHistory(w, h int) string {
	h2 := m.history

	lines := []string{
		m.st.info.Bold(true).Render("Git Commit History"),
		m.st.separator.Render(strings.Repeat("─", w-6)),
		fmt.Sprintf("  %s  %-18s  %s",
			m.st.label.Render("Hash   "),
			m.st.label.Render("Date             "),
			m.st.label.Render("Message")),
		m.st.separator.Render(strings.Repeat("─", w-6)),
	}

	if len(h2.entries) == 0 {
		lines = append(lines, "", m.st.dimmed.Render("  No commits yet — run 'dothub save -m \"message\"' first."))
	} else {
		for i, e := range h2.entries {
			cursor := "  "
			hashStyle := m.st.info
			msgStyle := m.st.normal
			dateStyle := m.st.label

			if i == h2.cursor {
				cursor = m.st.selected.Render("▶ ")
				hashStyle = m.st.selected
				msgStyle = m.st.selected
				dateStyle = m.st.selected
			}

			line := fmt.Sprintf("%s%s  %s  %s",
				cursor,
				hashStyle.Render(git.ShortHash(e.Hash)),
				dateStyle.Render(e.Date),
				msgStyle.Render(truncate(e.Message, w-50)),
			)
			lines = append(lines, line)
		}
	}

	return m.st.panel.Width(w - 2).Height(h - 2).Render(strings.Join(lines, "\n"))
}

// ── Changes screen ───────────────────────────────────────────────────────────

func (m Model) renderChanges(w, h int) string {
	c := m.changes

	header := []string{
		m.st.info.Bold(true).Render("Uncommitted Changes (git diff)"),
		m.st.separator.Render(strings.Repeat("─", w-6)),
	}

	var bodyLines []string
	if c.diff == "" {
		bodyLines = []string{
			"",
			m.st.good.Render("  ✓ No changes — dotfiles match the last save."),
		}
	} else {
		raw := strings.Split(c.diff, "\n")
		// Apply scroll offset.
		if c.cursor >= len(raw) {
			bodyLines = raw
		} else {
			bodyLines = raw[c.cursor:]
		}
		// Colourize diff lines simply.
		coloured := make([]string, len(bodyLines))
		for i, l := range bodyLines {
			switch {
			case strings.HasPrefix(l, "+++") || strings.HasPrefix(l, "---"):
				coloured[i] = m.st.info.Render(l)
			case strings.HasPrefix(l, "+"):
				coloured[i] = m.st.good.Render(l)
			case strings.HasPrefix(l, "-"):
				coloured[i] = m.st.bad.Render(l)
			case strings.HasPrefix(l, "@@"):
				coloured[i] = m.st.warn.Render(l)
			default:
				coloured[i] = m.st.normal.Render(l)
			}
		}
		bodyLines = coloured
	}

	all := append(header, bodyLines...)
	return m.st.panel.Width(w - 2).Height(h - 2).Render(strings.Join(all, "\n"))
}

// ── helpers ──────────────────────────────────────────────────────────────────

func orUnknown(s string) string {
	if s == "" {
		return "unknown"
	}
	return s
}

func truncate(s string, max int) string {
	if max <= 0 {
		return s
	}
	if len(s) <= max {
		return s
	}
	return s[:max-1] + "…"
}
