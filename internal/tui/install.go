package tui

import (
	"context"
	"fmt"
	"strings"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/evilbotnet/skills-marketplace/internal/adapter"
	"github.com/evilbotnet/skills-marketplace/internal/app"
)

type installStep int

const (
	stepTool installStep = iota
	stepScope
	stepConfirm
	stepDone
)

type toolChoice struct {
	adapter   adapter.Adapter
	installed bool
	version   string
}

type installModel struct {
	entry  entry
	step   installStep
	tools  []toolChoice
	cursor int
	scope  adapter.Scope
	tool   adapter.Adapter
	dest   string
	result string
	failed bool
}

func newInstallModel(env app.Env, e entry) installModel {
	var tools []toolChoice
	for _, a := range adapter.All() {
		if !a.Supports(e.item.Kind) || !e.item.SupportsTool(a.ID()) {
			continue
		}
		found, version := adapter.DetectInstalled(context.Background(), a)
		tools = append(tools, toolChoice{adapter: a, installed: found, version: version})
	}
	return installModel{entry: e, step: stepTool, tools: tools, scope: adapter.ScopeGlobal}
}

type installDoneMsg struct {
	result string
	failed bool
}

func doInstall(env app.Env, e entry, a adapter.Adapter, scope adapter.Scope) tea.Cmd {
	return func() tea.Msg {
		rec, err := adapter.InstallScoped(a, env.Dirs, e.item, e.mkt.Dir, e.mkt.URL, e.mkt.Commit, scope)
		if err != nil {
			return installDoneMsg{result: err.Error(), failed: true}
		}
		if err := env.State.AddInstall(rec); err != nil {
			return installDoneMsg{result: err.Error(), failed: true}
		}
		return installDoneMsg{result: fmt.Sprintf("installed %s v%s → %s", rec.ID, rec.Version, rec.Path)}
	}
}

func (m Model) updateInstall(msg tea.Msg) (tea.Model, tea.Cmd) {
	im := &m.install
	if done, ok := msg.(installDoneMsg); ok {
		im.result = done.result
		im.failed = done.failed
		im.step = stepDone
		return m, nil
	}
	key, ok := msg.(tea.KeyMsg)
	if !ok {
		return m, nil
	}
	switch key.String() {
	case "ctrl+c":
		return m, tea.Quit
	case "q", "esc":
		if im.step == stepDone || im.step == stepTool {
			m.screen = screenBrowse
			return m, nil
		}
		im.step--
		im.cursor = 0
		return m, nil
	case "up", "k":
		if im.cursor > 0 {
			im.cursor--
		}
	case "down", "j":
		limit := 0
		if im.step == stepTool {
			limit = len(im.tools) - 1
		} else if im.step == stepScope {
			limit = 1
		}
		if im.cursor < limit {
			im.cursor++
		}
	case "enter":
		switch im.step {
		case stepTool:
			if len(im.tools) == 0 {
				m.screen = screenBrowse
				return m, nil
			}
			im.tool = im.tools[im.cursor].adapter
			im.step = stepScope
			im.cursor = 0
		case stepScope:
			im.scope = adapter.ScopeGlobal
			if im.cursor == 1 {
				im.scope = adapter.ScopeProject
			}
			dest, err := im.tool.InstallPath(m.env.Dirs, im.entry.item.Kind, im.scope, im.entry.item.ID)
			if err != nil {
				im.result = err.Error()
				im.failed = true
				im.step = stepDone
				return m, nil
			}
			im.dest = dest
			im.step = stepConfirm
		case stepConfirm:
			return m, doInstall(m.env, im.entry, im.tool, im.scope)
		case stepDone:
			m.screen = screenBrowse
		}
	}
	return m, nil
}

func (im installModel) view() string {
	var b strings.Builder
	b.WriteString(titleStyle.Render("install "+im.entry.item.ID) + "\n\n")
	switch im.step {
	case stepTool:
		if len(im.tools) == 0 {
			b.WriteString("no compatible tools for this item\n")
			b.WriteString(helpStyle.Render("esc back"))
			return b.String()
		}
		b.WriteString("choose a tool:\n\n")
		for i, t := range im.tools {
			cursor := cursorOff.String()
			if i == im.cursor {
				cursor = selectedStyle.String()
			}
			status := dimStyle.Render("not detected on PATH")
			if t.installed {
				status = goodStyle.Render("detected")
				if t.version != "" {
					v := t.version
					if len(v) > 40 {
						v = v[:40]
					}
					status += dimStyle.Render(" " + v)
				}
			}
			fmt.Fprintf(&b, "%s%-14s %s\n", cursor, t.adapter.DisplayName(), status)
		}
	case stepScope:
		b.WriteString("choose install scope:\n\n")
		opts := []string{"global — available in every project", "project — this directory only"}
		for i, o := range opts {
			cursor := cursorOff.String()
			if i == im.cursor {
				cursor = selectedStyle.String()
			}
			b.WriteString(cursor + o + "\n")
		}
	case stepConfirm:
		fmt.Fprintf(&b, "tool:  %s\nscope: %s\ndest:  %s\n\n", im.tool.DisplayName(), im.scope, im.dest)
		b.WriteString("press enter to install\n")
	case stepDone:
		if im.failed {
			b.WriteString(errStyle.Render(im.result) + "\n")
		} else {
			b.WriteString(goodStyle.Render(im.result) + "\n")
		}
	}
	b.WriteString(helpStyle.Render("enter select · esc back"))
	return b.String()
}
