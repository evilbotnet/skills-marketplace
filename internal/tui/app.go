// Package tui implements the interactive launcher: browse marketplace
// items, install them per tool/scope, manage model profiles, and launch a
// tool with a profile applied.
package tui

import (
	"context"
	"fmt"
	"strings"

	"github.com/charmbracelet/bubbles/key"
	"github.com/charmbracelet/bubbles/list"
	tea "github.com/charmbracelet/bubbletea"

	"github.com/evilbotnet/skills-marketplace/internal/adapter"
	"github.com/evilbotnet/skills-marketplace/internal/app"
	"github.com/evilbotnet/skills-marketplace/internal/market"
	"github.com/evilbotnet/skills-marketplace/internal/registry"
	"github.com/evilbotnet/skills-marketplace/internal/subscription"
)

type screen int

const (
	screenBrowse screen = iota
	screenDetail
	screenInstall
	screenProfiles
	screenProfileForm
	screenLauncher
	screenDigest
)

// entry pairs an index item with the marketplace checkout it came from.
type entry struct {
	item registry.IndexItem
	mkt  market.Marketplace
}

func (e entry) Title() string {
	return fmt.Sprintf("%s %s", kindStyle.Render("["+string(e.item.Kind)+"]"), e.item.ID)
}
func (e entry) Description() string {
	tools := "all tools"
	if len(e.item.Tools) > 0 && e.item.Tools[0] != "all" {
		tools = strings.Join(e.item.Tools, ", ")
	}
	return fmt.Sprintf("v%s · %s · %s", e.item.Version, tools, e.item.Summary)
}
func (e entry) FilterValue() string {
	return e.item.ID + " " + e.item.Summary + " " + strings.Join(e.item.Tags, " ")
}

// PendingLaunch is handed back to main() after the program quits so the
// exec happens on a clean terminal.
type PendingLaunch struct {
	Launch adapter.Launch
}

type Model struct {
	env    app.Env
	screen screen
	width  int
	height int
	status string
	errMsg string

	list    list.Model
	entries []entry

	detail   detailModel
	install  installModel
	profiles profilesModel
	form     formModel
	launcher launcherModel
	digest   digestModel

	// Pending is set when the user confirmed a launch; main() execs it.
	Pending *PendingLaunch
}

type itemsLoadedMsg struct {
	entries []entry
	plans   []subscription.Plan // subscription plans with pending new items
	applied int                 // count of auto-applied subscription updates
}
type errMsg struct{ err error }
type statusMsg struct{ text string }

func New(env app.Env) Model {
	delegate := list.NewDefaultDelegate()
	l := list.New(nil, delegate, 0, 0)
	l.Title = "quiver — marketplace"
	l.SetShowStatusBar(false)
	l.AdditionalShortHelpKeys = extraBrowseKeys
	l.AdditionalFullHelpKeys = extraBrowseKeys
	return Model{
		env:      env,
		screen:   screenBrowse,
		list:     l,
		profiles: newProfilesModel(),
		launcher: newLauncherModel(),
	}
}

func (m Model) Init() tea.Cmd {
	return loadItems(m.env)
}

func loadItems(env app.Env) tea.Cmd {
	return func() tea.Msg {
		cfg, err := env.LoadConfig()
		if err != nil {
			return errMsg{err}
		}
		if len(cfg.Marketplaces) == 0 {
			return errMsg{fmt.Errorf("no marketplaces registered — run `quiver market add <git-url>` first")}
		}
		var entries []entry
		markets := map[string]market.Marketplace{}
		for _, url := range cfg.Marketplaces {
			mkt, err := env.Market.Sync(context.Background(), url)
			if err != nil {
				return errMsg{err}
			}
			_ = env.State.MarkSync(mkt.URL, mkt.Commit)
			markets[url] = mkt
			idx, err := registry.LoadIndex(mkt.Dir)
			if err != nil {
				return errMsg{fmt.Errorf("%s: %w", url, err)}
			}
			for _, it := range idx.Items {
				entries = append(entries, entry{item: it, mkt: mkt})
			}
		}

		// subscription pass: auto-apply per policy, collect pending digests
		var plans []subscription.Plan
		applied := 0
		for _, sub := range cfg.Subscriptions {
			mkt, ok := markets[sub.Marketplace]
			if !ok {
				continue
			}
			plan, err := subscription.Build(env, sub, mkt)
			if err != nil {
				return errMsg{err}
			}
			done, err := subscription.Apply(env, plan)
			if err != nil {
				return errMsg{err}
			}
			applied += len(done)
			if sub.Auto != "all" && len(plan.New) > 0 {
				plans = append(plans, plan)
			} else if err := subscription.MarkSeen(env, plan); err != nil {
				return errMsg{err}
			}
		}
		return itemsLoadedMsg{entries: entries, plans: plans, applied: applied}
	}
}

func (m Model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.width, m.height = msg.Width, msg.Height
		m.list.SetSize(msg.Width-2, msg.Height-2)
		m.detail.resize(msg.Width, msg.Height)
	case itemsLoadedMsg:
		m.entries = msg.entries
		items := make([]list.Item, len(msg.entries))
		for i, e := range msg.entries {
			items[i] = e
		}
		m.list.SetItems(items)
		m.status = fmt.Sprintf("%d items", len(msg.entries))
		if msg.applied > 0 {
			m.status += fmt.Sprintf(" · %d subscription update(s) applied", msg.applied)
		}
		m.digest = newDigestModel(msg.plans)
		if m.digest.hasContent() && m.screen == screenBrowse {
			m.screen = screenDigest
		}
		return m, nil
	case errMsg:
		m.errMsg = msg.err.Error()
		return m, nil
	case statusMsg:
		m.status = msg.text
		m.errMsg = ""
		return m, nil
	}

	switch m.screen {
	case screenBrowse:
		return m.updateBrowse(msg)
	case screenDetail:
		return m.updateDetail(msg)
	case screenInstall:
		return m.updateInstall(msg)
	case screenProfiles:
		return m.updateProfiles(msg)
	case screenProfileForm:
		return m.updateForm(msg)
	case screenLauncher:
		return m.updateLauncher(msg)
	case screenDigest:
		return m.updateDigest(msg)
	}
	return m, nil
}

func (m Model) updateBrowse(msg tea.Msg) (tea.Model, tea.Cmd) {
	if key, ok := msg.(tea.KeyMsg); ok && m.list.FilterState() != list.Filtering {
		switch key.String() {
		case "q", "ctrl+c":
			return m, tea.Quit
		case "enter":
			if e, ok := m.list.SelectedItem().(entry); ok {
				var err error
				m.detail, err = newDetailModel(e, m.width, m.height)
				if err != nil {
					m.errMsg = err.Error()
					return m, nil
				}
				m.screen = screenDetail
			}
			return m, nil
		case "i":
			if e, ok := m.list.SelectedItem().(entry); ok {
				m.install = newInstallModel(m.env, e)
				m.screen = screenInstall
			}
			return m, nil
		case "p":
			m.screen = screenProfiles
			return m, m.profiles.load(m.env)
		case "L":
			m.launcher = newLauncherModel()
			m.screen = screenLauncher
			return m, m.launcher.load(m.env)
		case "r":
			m.status = "syncing…"
			return m, loadItems(m.env)
		}
	}
	var cmd tea.Cmd
	m.list, cmd = m.list.Update(msg)
	return m, cmd
}

func extraBrowseKeys() []key.Binding {
	return browseKeyHints
}

func (m Model) View() string {
	var body string
	switch m.screen {
	case screenBrowse:
		body = m.list.View()
	case screenDetail:
		body = m.detail.view()
	case screenInstall:
		body = m.install.view()
	case screenProfiles:
		body = m.profiles.view()
	case screenProfileForm:
		body = m.form.view()
	case screenLauncher:
		body = m.launcher.view()
	case screenDigest:
		body = m.digest.view()
	}
	footer := ""
	if m.errMsg != "" {
		footer = errStyle.Render("error: " + m.errMsg)
	} else if m.status != "" {
		footer = dimStyle.Render(m.status)
	}
	if footer != "" {
		return paneStyle.Render(body + "\n" + footer)
	}
	return paneStyle.Render(body)
}
