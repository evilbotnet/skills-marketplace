package tui

import "github.com/charmbracelet/bubbles/key"

var browseKeyHints = []key.Binding{
	key.NewBinding(key.WithKeys("enter"), key.WithHelp("enter", "details")),
	key.NewBinding(key.WithKeys("i"), key.WithHelp("i", "install")),
	key.NewBinding(key.WithKeys("p"), key.WithHelp("p", "profiles")),
	key.NewBinding(key.WithKeys("L"), key.WithHelp("L", "launch")),
	key.NewBinding(key.WithKeys("r"), key.WithHelp("r", "re-sync")),
}
