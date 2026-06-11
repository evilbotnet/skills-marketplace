package tui

import (
	"fmt"
	"strings"

	"github.com/charmbracelet/bubbles/textinput"
	tea "github.com/charmbracelet/bubbletea"

	"github.com/evilbotnet/skills-marketplace/internal/profile"
)

// formModel is the add/edit profile form: a fixed set of text inputs plus
// a kind selector cycled with left/right.
type formModel struct {
	editing bool
	kindIdx int
	inputs  []textinput.Model // name, model, base_url, small_model, api_key_env
	focus   int               // 0 = kind selector, 1..len(inputs) = inputs
	errText string
}

const formFields = 5

func newFormModel(p profile.Profile, editing bool) formModel {
	labels := []string{"name", "model", "base url", "small model", "api key env var NAME"}
	values := []string{p.Name, p.Model, p.BaseURL, p.SmallModel, p.APIKeyEnv}
	inputs := make([]textinput.Model, formFields)
	for i := range inputs {
		ti := textinput.New()
		ti.Placeholder = labels[i]
		ti.SetValue(values[i])
		ti.CharLimit = 128
		ti.Width = 48
		inputs[i] = ti
	}
	kindIdx := 0
	for i, k := range profile.Kinds {
		if k == p.Kind {
			kindIdx = i
		}
	}
	f := formModel{editing: editing, inputs: inputs, kindIdx: kindIdx, focus: 1}
	if editing {
		// name identifies the profile; lock it while editing
		f.inputs[0].Prompt = "  "
	}
	return f
}

func (f formModel) focusCmd() tea.Cmd {
	return f.inputs[0].Focus()
}

func (f formModel) toProfile() profile.Profile {
	return profile.Profile{
		Name:       strings.TrimSpace(f.inputs[0].Value()),
		Kind:       profile.Kinds[f.kindIdx],
		Model:      strings.TrimSpace(f.inputs[1].Value()),
		BaseURL:    strings.TrimSpace(f.inputs[2].Value()),
		SmallModel: strings.TrimSpace(f.inputs[3].Value()),
		APIKeyEnv:  strings.TrimSpace(f.inputs[4].Value()),
	}
}

func (m Model) updateForm(msg tea.Msg) (tea.Model, tea.Cmd) {
	f := &m.form
	if key, ok := msg.(tea.KeyMsg); ok {
		switch key.String() {
		case "ctrl+c":
			return m, tea.Quit
		case "esc":
			m.screen = screenProfiles
			return m, m.profiles.load(m.env)
		case "tab", "down":
			f.setFocus((f.focus + 1) % (formFields + 1))
			return m, nil
		case "shift+tab", "up":
			f.setFocus((f.focus + formFields) % (formFields + 1))
			return m, nil
		case "left", "right":
			if f.focus == 0 {
				if key.String() == "right" {
					f.kindIdx = (f.kindIdx + 1) % len(profile.Kinds)
				} else {
					f.kindIdx = (f.kindIdx + len(profile.Kinds) - 1) % len(profile.Kinds)
				}
				return m, nil
			}
		case "enter":
			p := f.toProfile()
			if err := m.env.Profiles.Upsert(p); err != nil {
				f.errText = err.Error()
				return m, nil
			}
			m.screen = screenProfiles
			m.status = "saved profile " + p.Name
			return m, m.profiles.load(m.env)
		}
	}
	if f.focus >= 1 {
		var cmd tea.Cmd
		f.inputs[f.focus-1], cmd = f.inputs[f.focus-1].Update(msg)
		return m, cmd
	}
	return m, nil
}

func (f *formModel) setFocus(focus int) {
	f.focus = focus
	for i := range f.inputs {
		if i == focus-1 {
			f.inputs[i].Focus()
		} else {
			f.inputs[i].Blur()
		}
	}
}

func (f formModel) view() string {
	var b strings.Builder
	title := "new profile"
	if f.editing {
		title = "edit profile"
	}
	b.WriteString(titleStyle.Render(title) + "\n\n")

	cursor := cursorOff.String()
	if f.focus == 0 {
		cursor = selectedStyle.String()
	}
	fmt.Fprintf(&b, "%skind: ", cursor)
	for i, k := range profile.Kinds {
		label := string(k)
		if i == f.kindIdx {
			label = goodStyle.Render("[" + label + "]")
		} else {
			label = dimStyle.Render(" " + label + " ")
		}
		b.WriteString(label + " ")
	}
	b.WriteString("\n\n")

	labels := []string{"name        ", "model       ", "base url    ", "small model ", "api key env "}
	for i := range f.inputs {
		cursor := cursorOff.String()
		if f.focus == i+1 {
			cursor = selectedStyle.String()
		}
		b.WriteString(cursor + labels[i] + f.inputs[i].View() + "\n")
	}
	if f.errText != "" {
		b.WriteString("\n" + errStyle.Render(f.errText) + "\n")
	}
	b.WriteString(helpStyle.Render("tab next field · ←/→ change kind · enter save · esc cancel\nsecrets: store the env var NAME (e.g. LITELLM_API_KEY), never the key itself"))
	return b.String()
}
