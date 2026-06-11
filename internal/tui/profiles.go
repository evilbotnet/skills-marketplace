package tui

import (
	"fmt"
	"strings"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/evilbotnet/skills-marketplace/internal/app"
	"github.com/evilbotnet/skills-marketplace/internal/profile"
)

type profilesModel struct {
	profiles []profile.Profile
	cursor   int
}

func newProfilesModel() profilesModel { return profilesModel{} }

type profilesLoadedMsg struct{ profiles []profile.Profile }

func (pm profilesModel) load(env app.Env) tea.Cmd {
	return func() tea.Msg {
		profiles, err := env.Profiles.Load()
		if err != nil {
			return errMsg{err}
		}
		return profilesLoadedMsg{profiles}
	}
}

func (m Model) updateProfiles(msg tea.Msg) (tea.Model, tea.Cmd) {
	pm := &m.profiles
	switch msg := msg.(type) {
	case profilesLoadedMsg:
		pm.profiles = msg.profiles
		if pm.cursor >= len(pm.profiles) {
			pm.cursor = 0
		}
		return m, nil
	case tea.KeyMsg:
		switch msg.String() {
		case "ctrl+c":
			return m, tea.Quit
		case "q", "esc":
			m.screen = screenBrowse
			return m, nil
		case "up", "k":
			if pm.cursor > 0 {
				pm.cursor--
			}
		case "down", "j":
			if pm.cursor < len(pm.profiles)-1 {
				pm.cursor++
			}
		case "n":
			m.form = newFormModel(profile.Profile{}, false)
			m.screen = screenProfileForm
			return m, m.form.focusCmd()
		case "enter", "e":
			if len(pm.profiles) > 0 {
				m.form = newFormModel(pm.profiles[pm.cursor], true)
				m.screen = screenProfileForm
				return m, m.form.focusCmd()
			}
		case "d":
			if len(pm.profiles) > 0 {
				name := pm.profiles[pm.cursor].Name
				if err := m.env.Profiles.Delete(name); err != nil {
					m.errMsg = err.Error()
					return m, nil
				}
				return m, pm.load(m.env)
			}
		}
	}
	return m, nil
}

func (pm profilesModel) view() string {
	var b strings.Builder
	b.WriteString(titleStyle.Render("model profiles") + "\n\n")
	if len(pm.profiles) == 0 {
		b.WriteString(dimStyle.Render("no profiles yet — press n to create one") + "\n")
	}
	for i, p := range pm.profiles {
		cursor := cursorOff.String()
		if i == pm.cursor {
			cursor = selectedStyle.String()
		}
		extra := ""
		if p.BaseURL != "" {
			extra = dimStyle.Render(" @ " + p.BaseURL)
		}
		key := ""
		if p.APIKeyEnv != "" {
			key = dimStyle.Render(" key:$" + p.APIKeyEnv)
		}
		fmt.Fprintf(&b, "%s%-20s %-14s %s%s%s\n", cursor, p.Name, p.Kind, p.Model, extra, key)
	}
	b.WriteString(helpStyle.Render("n new · enter edit · d delete · esc back"))
	return b.String()
}
