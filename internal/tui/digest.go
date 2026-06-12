package tui

import (
	"fmt"
	"strings"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/evilbotnet/skills-marketplace/internal/registry"
	"github.com/evilbotnet/skills-marketplace/internal/subscription"
)

// digestRow is one new channel member offered to the user.
type digestRow struct {
	planIdx int
	item    registry.IndexItem
	checked bool
}

// digestModel is the what's-new screen shown at startup when subscribed
// channels gained members the user hasn't been offered yet.
type digestModel struct {
	plans  []subscription.Plan
	rows   []digestRow
	cursor int
	busy   bool
}

func newDigestModel(plans []subscription.Plan) digestModel {
	d := digestModel{plans: plans}
	for i, p := range plans {
		for _, item := range p.New {
			d.rows = append(d.rows, digestRow{planIdx: i, item: item, checked: true})
		}
	}
	return d
}

func (d digestModel) hasContent() bool { return len(d.rows) > 0 }

type digestDoneMsg struct {
	installed int
	err       error
}

// resolve installs the checked rows (grouped per plan) and marks every
// offered row seen. skipAll short-circuits to seen-only.
func (d digestModel) resolve(m Model, skipAll bool) tea.Cmd {
	plans := d.plans
	rows := d.rows
	env := m.env
	return func() tea.Msg {
		installed := 0
		for i, p := range plans {
			var accepted []registry.IndexItem
			if !skipAll {
				for _, r := range rows {
					if r.planIdx == i && r.checked {
						accepted = append(accepted, r.item)
					}
				}
			}
			var err error
			if len(accepted) > 0 {
				err = subscription.InstallNew(env, p, accepted)
				installed += len(accepted)
			} else {
				err = subscription.MarkSeen(env, p)
			}
			if err != nil {
				return digestDoneMsg{installed: installed, err: err}
			}
		}
		return digestDoneMsg{installed: installed}
	}
}

func (m Model) updateDigest(msg tea.Msg) (tea.Model, tea.Cmd) {
	d := &m.digest
	switch msg := msg.(type) {
	case digestDoneMsg:
		m.screen = screenBrowse
		if msg.err != nil {
			m.errMsg = msg.err.Error()
		} else if msg.installed > 0 {
			m.status = fmt.Sprintf("installed %d new item(s) from subscriptions", msg.installed)
		} else {
			m.status = "skipped — you won't be asked about these again"
		}
		return m, nil
	case tea.KeyMsg:
		if d.busy {
			return m, nil
		}
		switch msg.String() {
		case "ctrl+c":
			return m, tea.Quit
		case "esc":
			// later: leave everything unseen so the digest returns
			m.screen = screenBrowse
			m.status = "digest deferred — it will reappear next launch"
			return m, nil
		case "up", "k":
			if d.cursor > 0 {
				d.cursor--
			}
		case "down", "j":
			if d.cursor < len(d.rows)-1 {
				d.cursor++
			}
		case " ":
			if len(d.rows) > 0 {
				d.rows[d.cursor].checked = !d.rows[d.cursor].checked
			}
		case "a":
			for i := range d.rows {
				d.rows[i].checked = true
			}
			d.busy = true
			return m, d.resolve(m, false)
		case "s":
			d.busy = true
			return m, d.resolve(m, true)
		case "enter":
			d.busy = true
			return m, d.resolve(m, false)
		}
	}
	return m, nil
}

func (d digestModel) view() string {
	var b strings.Builder
	b.WriteString(titleStyle.Render("what's new in your subscriptions") + "\n\n")
	lastPlan := -1
	for i, r := range d.rows {
		if r.planIdx != lastPlan {
			p := d.plans[r.planIdx]
			fmt.Fprintf(&b, "%s\n", kindStyle.Render(fmt.Sprintf("channel %s → %s (%s)", p.Channel.ID, p.Sub.Tool, p.Sub.Scope)))
			lastPlan = r.planIdx
		}
		cursor := cursorOff.String()
		if i == d.cursor {
			cursor = selectedStyle.String()
		}
		box := "[ ]"
		if r.checked {
			box = goodStyle.Render("[x]")
		}
		fmt.Fprintf(&b, "%s%s %-22s v%-7s %s\n", cursor, box, r.item.ID, r.item.Version, dimStyle.Render(r.item.Summary))
	}
	if d.busy {
		b.WriteString("\ninstalling…\n")
	}
	b.WriteString(helpStyle.Render("space toggle · enter install checked · a install all · s skip all · esc later"))
	return b.String()
}
