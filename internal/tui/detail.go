package tui

import (
	"fmt"
	"strings"

	"github.com/charmbracelet/bubbles/viewport"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/glamour"

	"github.com/evilbotnet/skills-marketplace/internal/registry"
)

type detailModel struct {
	entry    entry
	viewport viewport.Model
	rendered string
}

func newDetailModel(e entry, width, height int) (detailModel, error) {
	d := detailModel{entry: e}
	item, err := registry.LoadItem(e.mkt.Dir, e.item)
	if err != nil {
		return d, err
	}
	md := renderItemMarkdown(item)
	w := width - 4
	if w < 20 {
		w = 78
	}
	r, err := glamour.NewTermRenderer(glamour.WithAutoStyle(), glamour.WithWordWrap(w))
	if err != nil {
		return d, err
	}
	out, err := r.Render(md)
	if err != nil {
		return d, err
	}
	d.rendered = out
	d.viewport = viewport.New(width-2, max(height-4, 5))
	d.viewport.SetContent(out)
	return d, nil
}

func renderItemMarkdown(it registry.Item) string {
	var b strings.Builder
	fmt.Fprintf(&b, "# %s\n\n", it.ID)
	fmt.Fprintf(&b, "**%s** · v%s", it.Kind, it.Version)
	if len(it.Tools) > 0 {
		fmt.Fprintf(&b, " · tools: %s", strings.Join(it.Tools, ", "))
	}
	if len(it.Tags) > 0 {
		fmt.Fprintf(&b, " · tags: %s", strings.Join(it.Tags, ", "))
	}
	b.WriteString("\n\n")
	b.WriteString(it.Summary + "\n")
	if it.Description != "" {
		fmt.Fprintf(&b, "\n%s\n", it.Description)
	}
	if it.Usage != "" {
		fmt.Fprintf(&b, "\n## Usage\n\n%s\n", it.Usage)
	}
	if len(it.Examples) > 0 {
		b.WriteString("\n## Example prompts\n\n")
		for _, ex := range it.Examples {
			fmt.Fprintf(&b, "- `%s`", ex.Prompt)
			if ex.Note != "" {
				fmt.Fprintf(&b, " — %s", ex.Note)
			}
			b.WriteString("\n")
		}
	}
	if it.Maintainer != "" {
		fmt.Fprintf(&b, "\nMaintained by %s\n", it.Maintainer)
	}
	return b.String()
}

func (d *detailModel) resize(width, height int) {
	if d.rendered == "" {
		return
	}
	d.viewport.Width = width - 2
	d.viewport.Height = max(height-4, 5)
}

func (m Model) updateDetail(msg tea.Msg) (tea.Model, tea.Cmd) {
	if key, ok := msg.(tea.KeyMsg); ok {
		switch key.String() {
		case "q", "esc":
			m.screen = screenBrowse
			return m, nil
		case "ctrl+c":
			return m, tea.Quit
		case "i":
			m.install = newInstallModel(m.env, m.detail.entry)
			m.screen = screenInstall
			return m, nil
		}
	}
	var cmd tea.Cmd
	m.detail.viewport, cmd = m.detail.viewport.Update(msg)
	return m, cmd
}

func (d detailModel) view() string {
	help := helpStyle.Render("i install · esc back · ↑/↓ scroll")
	return d.viewport.View() + "\n" + help
}

func max(a, b int) int {
	if a > b {
		return a
	}
	return b
}
