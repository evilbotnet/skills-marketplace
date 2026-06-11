package tui

import "github.com/charmbracelet/lipgloss"

var (
	accent = lipgloss.Color("12")
	dim    = lipgloss.Color("8")
	good   = lipgloss.Color("10")
	bad    = lipgloss.Color("9")

	titleStyle = lipgloss.NewStyle().Bold(true).Foreground(accent)
	dimStyle   = lipgloss.NewStyle().Foreground(dim)
	goodStyle  = lipgloss.NewStyle().Foreground(good)
	errStyle   = lipgloss.NewStyle().Foreground(bad)
	kindStyle  = lipgloss.NewStyle().Foreground(lipgloss.Color("13"))

	selectedStyle = lipgloss.NewStyle().Bold(true).Foreground(accent).SetString("> ")
	cursorOff     = lipgloss.NewStyle().SetString("  ")

	paneStyle = lipgloss.NewStyle().Padding(0, 1)
	helpStyle = lipgloss.NewStyle().Foreground(dim).MarginTop(1)
)
