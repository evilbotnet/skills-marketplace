package main

import (
	"fmt"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/evilbotnet/skills-marketplace/internal/app"
	"github.com/evilbotnet/skills-marketplace/internal/launch"
	"github.com/evilbotnet/skills-marketplace/internal/tui"
)

func runTUI() error {
	env, err := app.New()
	if err != nil {
		return err
	}
	program := tea.NewProgram(tui.New(env), tea.WithAltScreen())
	final, err := program.Run()
	if err != nil {
		return err
	}
	model, ok := final.(tui.Model)
	if !ok || model.Pending == nil {
		return nil
	}
	// Exec after bubbletea has fully restored the terminal.
	l := model.Pending.Launch
	if err := launch.CheckBinary(l); err != nil {
		return err
	}
	resolved, err := launch.ResolveEnv(l)
	if err != nil {
		return err
	}
	if err := launch.ApplyConfigWrites(l, env.BackupDir); err != nil {
		return err
	}
	fmt.Println("launching", l.Argv[0], "…")
	return launch.Exec(l, resolved)
}
