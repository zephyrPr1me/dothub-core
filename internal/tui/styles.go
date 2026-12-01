// Package tui implements the interactive terminal user interface for DotHub.
package tui

import (
	"charm.land/lipgloss/v2"
)

// palette defines the dark-terminal colour scheme.
var (
	colBase    = lipgloss.Color("#1e1e2e") // dark background
	colSurface = lipgloss.Color("#313244") // panel surface
	colBorder  = lipgloss.Color("#45475a") // border / muted
	colText    = lipgloss.Color("#cdd6f4") // primary text
	colSubtext = lipgloss.Color("#a6adc8") // secondary text
	colGreen   = lipgloss.Color("#a6e3a1") // success
	colYellow  = lipgloss.Color("#f9e2af") // warning
	colRed     = lipgloss.Color("#f38ba8") // error
	colCyan    = lipgloss.Color("#89dceb") // info / accent
	colBlue    = lipgloss.Color("#89b4fa") // links / headers
	colPurple  = lipgloss.Color("#cba6f7") // title accent
)

// styles bundles all pre-computed lipgloss styles.
type styles struct {
	title     lipgloss.Style
	subtitle  lipgloss.Style
	panel     lipgloss.Style
	activeTab lipgloss.Style
	tab       lipgloss.Style
	tabBar    lipgloss.Style
	footer    lipgloss.Style
	label     lipgloss.Style
	value     lipgloss.Style
	good      lipgloss.Style
	warn      lipgloss.Style
	bad       lipgloss.Style
	info      lipgloss.Style
	selected  lipgloss.Style
	normal    lipgloss.Style
	dimmed    lipgloss.Style
	separator lipgloss.Style
	keyHint   lipgloss.Style
}

func newStyles() styles {
	s := styles{}

	s.title = lipgloss.NewStyle().
		Foreground(colPurple).
		Bold(true)

	s.subtitle = lipgloss.NewStyle().
		Foreground(colSubtext)

	s.panel = lipgloss.NewStyle().
		Border(lipgloss.RoundedBorder()).
		BorderForeground(colBorder).
		Padding(0, 1)

	s.activeTab = lipgloss.NewStyle().
		Foreground(colBlue).
		Bold(true)

	s.tab = lipgloss.NewStyle().
		Foreground(colSubtext)

	s.tabBar = lipgloss.NewStyle().
		BorderBottom(true).
		BorderStyle(lipgloss.NormalBorder()).
		BorderForeground(colBorder).
		Padding(0, 0, 0, 1)

	s.footer = lipgloss.NewStyle().
		Foreground(colSubtext).
		BorderTop(true).
		BorderStyle(lipgloss.NormalBorder()).
		BorderForeground(colBorder).
		Padding(0, 1)

	s.label = lipgloss.NewStyle().
		Foreground(colSubtext)

	s.value = lipgloss.NewStyle().
		Foreground(colText)

	s.good = lipgloss.NewStyle().
		Foreground(colGreen)

	s.warn = lipgloss.NewStyle().
		Foreground(colYellow)

	s.bad = lipgloss.NewStyle().
		Foreground(colRed)

	s.info = lipgloss.NewStyle().
		Foreground(colCyan)

	s.selected = lipgloss.NewStyle().
		Foreground(colBlue).
		Bold(true)

	s.normal = lipgloss.NewStyle().
		Foreground(colText)

	s.dimmed = lipgloss.NewStyle().
		Foreground(colBorder)

	s.separator = lipgloss.NewStyle().
		Foreground(colBorder)

	s.keyHint = lipgloss.NewStyle().
		Foreground(colCyan)

	return s
}
