package tui

import (
	"context"
	"fmt"
	"strings"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/evilbotnet/skills-marketplace/internal/adapter"
	"github.com/evilbotnet/skills-marketplace/internal/app"
	"github.com/evilbotnet/skills-marketplace/internal/launch"
	"github.com/evilbotnet/skills-marketplace/internal/profile"
)

type launcherStep int

const (
	pickTool launcherStep = iota
	pickProfile
	preview
)

type launcherModel struct {
	step     launcherStep
	tools    []toolChoice
	profiles []profile.Profile
	cursor   int
	tool     adapter.Adapter
	profile  *profile.Profile
	plan     adapter.Launch
	planText string
	errText  string
}

func newLauncherModel() launcherModel { return launcherModel{} }

type launcherReadyMsg struct {
	tools    []toolChoice
	profiles []profile.Profile
}

func (lm launcherModel) load(env app.Env) tea.Cmd {
	return func() tea.Msg {
		var tools []toolChoice
		for _, a := range adapter.All() {
			found, version := adapter.DetectInstalled(context.Background(), a)
			tools = append(tools, toolChoice{adapter: a, installed: found, version: version})
		}
		profiles, err := env.Profiles.Load()
		if err != nil {
			return errMsg{err}
		}
		return launcherReadyMsg{tools: tools, profiles: profiles}
	}
}

func (m Model) updateLauncher(msg tea.Msg) (tea.Model, tea.Cmd) {
	lm := &m.launcher
	switch msg := msg.(type) {
	case launcherReadyMsg:
		lm.tools = msg.tools
		lm.profiles = msg.profiles
		return m, nil
	case tea.KeyMsg:
		switch msg.String() {
		case "ctrl+c":
			return m, tea.Quit
		case "q", "esc":
			if lm.step == pickTool {
				m.screen = screenBrowse
				return m, nil
			}
			lm.step--
			lm.cursor = 0
			lm.errText = ""
			return m, nil
		case "up", "k":
			if lm.cursor > 0 {
				lm.cursor--
			}
		case "down", "j":
			limit := 0
			switch lm.step {
			case pickTool:
				limit = len(lm.tools) - 1
			case pickProfile:
				limit = len(lm.profiles) // extra row = "no profile"
			}
			if lm.cursor < limit {
				lm.cursor++
			}
		case "enter":
			switch lm.step {
			case pickTool:
				if len(lm.tools) == 0 {
					return m, nil
				}
				choice := lm.tools[lm.cursor]
				if !choice.installed {
					lm.errText = choice.adapter.DisplayName() + " is not on PATH"
					return m, nil
				}
				lm.tool = choice.adapter
				lm.step = pickProfile
				lm.cursor = 0
				lm.errText = ""
			case pickProfile:
				if lm.cursor < len(lm.profiles) {
					p := lm.profiles[lm.cursor]
					lm.profile = &p
					plan, err := lm.tool.ApplyProfile(m.env.Dirs, p)
					if err != nil {
						lm.errText = err.Error()
						return m, nil
					}
					lm.plan = plan
				} else {
					lm.profile = nil
					lm.plan = adapter.Launch{Argv: []string{lm.tool.Binary()}}
				}
				lm.planText = launch.PrintPlan(lm.plan)
				lm.step = preview
				lm.errText = ""
			case preview:
				m.Pending = &PendingLaunch{Launch: lm.plan}
				return m, tea.Quit
			}
		}
	}
	return m, nil
}

func (lm launcherModel) view() string {
	var b strings.Builder
	b.WriteString(titleStyle.Render("launch") + "\n\n")
	switch lm.step {
	case pickTool:
		b.WriteString("choose a tool:\n\n")
		for i, t := range lm.tools {
			cursor := cursorOff.String()
			if i == lm.cursor {
				cursor = selectedStyle.String()
			}
			status := dimStyle.Render("not detected")
			if t.installed {
				status = goodStyle.Render("detected")
			}
			fmt.Fprintf(&b, "%s%-14s %s\n", cursor, t.adapter.DisplayName(), status)
		}
	case pickProfile:
		fmt.Fprintf(&b, "tool: %s — choose a profile:\n\n", lm.tool.DisplayName())
		for i, p := range lm.profiles {
			cursor := cursorOff.String()
			if i == lm.cursor {
				cursor = selectedStyle.String()
			}
			extra := ""
			if p.BaseURL != "" {
				extra = dimStyle.Render(" @ " + p.BaseURL)
			}
			fmt.Fprintf(&b, "%s%-20s %-14s %s%s\n", cursor, p.Name, p.Kind, p.Model, extra)
		}
		cursor := cursorOff.String()
		if lm.cursor == len(lm.profiles) {
			cursor = selectedStyle.String()
		}
		b.WriteString(cursor + dimStyle.Render("(no profile — tool defaults)") + "\n")
	case preview:
		profileName := "none (tool defaults)"
		if lm.profile != nil {
			profileName = lm.profile.Name
		}
		fmt.Fprintf(&b, "tool:    %s\nprofile: %s\n\n", lm.tool.DisplayName(), profileName)
		b.WriteString(lm.planText)
		if len(lm.plan.ConfigWrites) > 0 {
			b.WriteString(dimStyle.Render("\nconfig changes above are additive, namespaced, and backed up first\n"))
		}
		b.WriteString("\npress enter to launch — quiver hands this terminal to the tool\n")
	}
	if lm.errText != "" {
		b.WriteString("\n" + errStyle.Render(lm.errText) + "\n")
	}
	b.WriteString(helpStyle.Render("enter select · esc back"))
	return b.String()
}
