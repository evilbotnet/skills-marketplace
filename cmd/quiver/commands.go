package main

import (
	"context"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/evilbotnet/skills-marketplace/internal/adapter"
	"github.com/evilbotnet/skills-marketplace/internal/app"
	"github.com/evilbotnet/skills-marketplace/internal/launch"
	"github.com/evilbotnet/skills-marketplace/internal/market"
	"github.com/evilbotnet/skills-marketplace/internal/profile"
	"github.com/evilbotnet/skills-marketplace/internal/publish"
	"github.com/evilbotnet/skills-marketplace/internal/registry"
	"github.com/evilbotnet/skills-marketplace/internal/state"
)

func cmdRegistry(args []string) error {
	if len(args) != 2 {
		return fmt.Errorf("usage: quiver registry gen|check <dir>")
	}
	switch args[0] {
	case "gen":
		if err := registry.Generate(args[1]); err != nil {
			return err
		}
		fmt.Println("regenerated index.yaml and .claude-plugin/marketplace.json")
		return nil
	case "check":
		if err := registry.Check(args[1]); err != nil {
			return err
		}
		fmt.Println("generated files are up to date")
		return nil
	}
	return fmt.Errorf("usage: quiver registry gen|check <dir>")
}

func cmdMarket(args []string) error {
	env, err := app.New()
	if err != nil {
		return err
	}
	if len(args) >= 2 && args[0] == "add" {
		if err := env.AddMarketplace(args[1]); err != nil {
			return err
		}
		fmt.Println("registered", args[1])
		return nil
	}
	if len(args) >= 1 && args[0] == "list" {
		cfg, err := env.LoadConfig()
		if err != nil {
			return err
		}
		if len(cfg.Marketplaces) == 0 {
			fmt.Println("no marketplaces registered — run `quiver market add <git-url>`")
			return nil
		}
		for _, m := range cfg.Marketplaces {
			fmt.Println(m)
		}
		return nil
	}
	return fmt.Errorf("usage: quiver market add <url> | list")
}

// syncAll fetches every registered marketplace and returns the synced
// checkouts keyed by URL.
func syncAll(env app.Env) (map[string]market.Marketplace, error) {
	cfg, err := env.LoadConfig()
	if err != nil {
		return nil, err
	}
	if len(cfg.Marketplaces) == 0 {
		return nil, fmt.Errorf("no marketplaces registered — run `quiver market add <git-url>`")
	}
	out := map[string]market.Marketplace{}
	for _, url := range cfg.Marketplaces {
		m, err := env.Market.Sync(context.Background(), url)
		if err != nil {
			return nil, err
		}
		if err := env.State.MarkSync(m.URL, m.Commit); err != nil {
			return nil, err
		}
		out[url] = m
	}
	return out, nil
}

func cmdSync(args []string) error {
	env, err := app.New()
	if err != nil {
		return err
	}
	markets, err := syncAll(env)
	if err != nil {
		return err
	}
	for url, m := range markets {
		commit := m.Commit
		if len(commit) > 12 {
			commit = commit[:12]
		}
		fmt.Printf("synced %s @ %s\n", url, commit)
	}
	cfg, err := env.LoadConfig()
	if err != nil {
		return err
	}
	return runSubscriptionSync(env, cfg.Subscriptions, markets, true)
}

func cmdList(args []string) error {
	env, err := app.New()
	if err != nil {
		return err
	}
	markets, err := syncAll(env)
	if err != nil {
		return err
	}
	for url, m := range markets {
		idx, err := registry.LoadIndex(m.Dir)
		if err != nil {
			return fmt.Errorf("%s: %w", url, err)
		}
		for _, it := range idx.Items {
			tools := "all tools"
			if len(it.Tools) > 0 && it.Tools[0] != "all" {
				tools = strings.Join(it.Tools, ", ")
			}
			fmt.Printf("%-8s %-24s %-8s %s (%s)\n", it.Kind, it.ID, it.Version, it.Summary, tools)
		}
	}
	return nil
}

// findItem locates an item by id across synced marketplaces, optionally
// pinned to one marketplace URL.
func findItem(markets map[string]market.Marketplace, id, marketURL string) (registry.IndexItem, market.Marketplace, error) {
	for url, m := range markets {
		if marketURL != "" && url != marketURL {
			continue
		}
		idx, err := registry.LoadIndex(m.Dir)
		if err != nil {
			return registry.IndexItem{}, m, err
		}
		for _, it := range idx.Items {
			if it.ID == id {
				return it, m, nil
			}
		}
	}
	return registry.IndexItem{}, market.Marketplace{}, fmt.Errorf("item %q not found in any registered marketplace", id)
}

func cmdInstall(args []string) error {
	if len(args) == 0 || strings.HasPrefix(args[0], "-") {
		return fmt.Errorf("usage: quiver install <id> --tool <tool> [--scope global|project]")
	}
	id := args[0]
	fs := flag.NewFlagSet("install", flag.ContinueOnError)
	tool := fs.String("tool", "", "target tool: claude|opencode|codex|pi")
	scope := fs.String("scope", "global", "install scope: global|project")
	marketURL := fs.String("market", "", "pin to one marketplace URL")
	if err := fs.Parse(args[1:]); err != nil {
		return err
	}
	if *tool == "" {
		return fmt.Errorf("usage: quiver install <id> --tool <tool> [--scope global|project]")
	}
	a, err := adapter.ByID(*tool)
	if err != nil {
		return err
	}
	sc := adapter.Scope(*scope)
	if sc != adapter.ScopeGlobal && sc != adapter.ScopeProject {
		return fmt.Errorf("invalid scope %q", *scope)
	}
	env, err := app.New()
	if err != nil {
		return err
	}
	markets, err := syncAll(env)
	if err != nil {
		return err
	}
	item, m, err := findItem(markets, id, *marketURL)
	if err != nil {
		return err
	}
	rec, err := adapter.InstallScoped(a, env.Dirs, item, m.Dir, m.URL, m.Commit, sc)
	if err != nil {
		return err
	}
	if err := env.State.AddInstall(rec); err != nil {
		return err
	}
	fmt.Printf("installed %s %s v%s for %s → %s\n", rec.Kind, rec.ID, rec.Version, a.DisplayName(), rec.Path)
	return nil
}

func cmdUninstall(args []string) error {
	if len(args) == 0 || strings.HasPrefix(args[0], "-") {
		return fmt.Errorf("usage: quiver uninstall <id> --tool <tool> [--force]")
	}
	id := args[0]
	fs := flag.NewFlagSet("uninstall", flag.ContinueOnError)
	tool := fs.String("tool", "", "target tool")
	force := fs.Bool("force", false, "remove even if modified since install")
	if err := fs.Parse(args[1:]); err != nil {
		return err
	}
	if *tool == "" {
		return fmt.Errorf("usage: quiver uninstall <id> --tool <tool> [--force]")
	}
	env, err := app.New()
	if err != nil {
		return err
	}
	installs, err := env.State.Installs()
	if err != nil {
		return err
	}
	var rec *state.Record
	for i := range installs {
		if installs[i].ID == id && installs[i].Tool == *tool {
			rec = &installs[i]
			break
		}
	}
	if rec == nil {
		return fmt.Errorf("%q is not installed for %s", id, *tool)
	}
	if err := adapter.Uninstall(*rec, *force); err != nil {
		return err
	}
	if err := env.State.RemoveInstall(*rec); err != nil {
		return err
	}
	fmt.Printf("removed %s (%s)\n", rec.ID, rec.Path)
	return nil
}

func cmdProfiles(args []string) error {
	env, err := app.New()
	if err != nil {
		return err
	}
	if len(args) == 0 {
		args = []string{"list"}
	}
	switch args[0] {
	case "list":
		profiles, err := env.Profiles.Load()
		if err != nil {
			return err
		}
		if len(profiles) == 0 {
			fmt.Println("no profiles — run `quiver profiles add --name <n> --kind <k> --model <m>`")
			return nil
		}
		for _, p := range profiles {
			extra := ""
			if p.BaseURL != "" {
				extra = " @ " + p.BaseURL
			}
			fmt.Printf("%-20s %-14s %s%s\n", p.Name, p.Kind, p.Model, extra)
		}
		return nil
	case "add":
		fs := flag.NewFlagSet("profiles add", flag.ContinueOnError)
		name := fs.String("name", "", "profile name (lowercase-hyphenated)")
		kind := fs.String("kind", "", "anthropic|openai-compat|ollama")
		model := fs.String("model", "", "model id")
		baseURL := fs.String("base-url", "", "endpoint base URL")
		smallModel := fs.String("small-model", "", "small/fast model id")
		apiKeyEnv := fs.String("api-key-env", "", "NAME of env var holding the API key")
		if err := fs.Parse(args[1:]); err != nil {
			return err
		}
		p := profile.Profile{
			Name: *name, Kind: profile.Kind(*kind), Model: *model,
			BaseURL: *baseURL, SmallModel: *smallModel, APIKeyEnv: *apiKeyEnv,
		}
		if err := env.Profiles.Upsert(p); err != nil {
			return err
		}
		fmt.Println("saved profile", p.Name)
		return nil
	case "remove":
		if len(args) != 2 {
			return fmt.Errorf("usage: quiver profiles remove <name>")
		}
		return env.Profiles.Delete(args[1])
	}
	return fmt.Errorf("usage: quiver profiles list|add|remove")
}

func cmdLaunch(args []string) error {
	if len(args) == 0 || strings.HasPrefix(args[0], "-") {
		return fmt.Errorf("usage: quiver launch <tool> --profile <name>")
	}
	toolID := args[0]
	fs := flag.NewFlagSet("launch", flag.ContinueOnError)
	profileName := fs.String("profile", "", "profile to apply")
	printEnv := fs.Bool("print-env", false, "print the launch plan and exit without launching")
	yes := fs.Bool("yes", false, "apply config writes without prompting")
	noSync := fs.Bool("no-sync", false, "skip the pre-launch subscription sync")
	if err := fs.Parse(args[1:]); err != nil {
		return err
	}
	a, err := adapter.ByID(toolID)
	if err != nil {
		return err
	}
	env, err := app.New()
	if err != nil {
		return err
	}
	if !*noSync && !*printEnv {
		syncSubscriptionsForLaunch(env, toolID)
	}

	var l adapter.Launch
	if *profileName != "" {
		p, err := env.Profiles.Get(*profileName)
		if err != nil {
			return err
		}
		l, err = a.ApplyProfile(env.Dirs, p)
		if err != nil {
			return err
		}
	} else {
		l = adapter.Launch{Argv: []string{a.Binary()}}
	}

	if *printEnv {
		fmt.Print(launch.PrintPlan(l))
		return nil
	}
	if len(l.ConfigWrites) > 0 && !*yes {
		fmt.Println("this launch needs config changes:")
		for _, w := range l.ConfigWrites {
			fmt.Printf("  %s — %s\n", w.Path, w.Describe)
		}
		fmt.Print("apply? [y/N] ")
		var answer string
		fmt.Scanln(&answer)
		if !strings.HasPrefix(strings.ToLower(answer), "y") {
			return fmt.Errorf("aborted")
		}
	}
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
	return launch.Exec(l, resolved)
}

func cmdDoctor(args []string) error {
	env, err := app.New()
	if err != nil {
		return err
	}
	reports, err := env.State.Doctor()
	if err != nil {
		return err
	}
	if len(reports) == 0 {
		fmt.Println("nothing installed yet")
		return nil
	}
	problems := 0
	var modified []string
	for _, r := range reports {
		mark := "ok      "
		switch r.Status {
		case state.DriftModified:
			mark = "MODIFIED"
			problems++
			if r.Record.Kind == string(registry.KindSkill) {
				modified = append(modified, r.Record.ID)
			}
		case state.DriftMissing:
			mark = "MISSING "
			problems++
		}
		fmt.Printf("%s %s (%s, %s) %s\n", mark, r.Record.ID, r.Record.Tool, r.Record.Scope, r.Record.Path)
	}
	if problems > 0 {
		fmt.Printf("%d item(s) drifted — reinstall with `quiver install <id> --tool <tool>`\n", problems)
	}
	for _, id := range modified {
		fmt.Printf("improved %s locally? propose it upstream: `quiver publish %s`\n", id, id)
	}
	if _, err := os.Stat(env.BackupDir); err == nil {
		fmt.Println("config backups:", env.BackupDir)
	}
	return nil
}

func cmdPublish(args []string) error {
	if len(args) == 0 || strings.HasPrefix(args[0], "-") {
		return fmt.Errorf(`usage: quiver publish <id|path> [--summary "..."] [--market <url>]`)
	}
	target := args[0]
	fs := flag.NewFlagSet("publish", flag.ContinueOnError)
	summary := fs.String("summary", "", "one-line summary (required for new items unless derivable from SKILL.md)")
	marketURL := fs.String("market", "", "marketplace URL (defaults to the only registered one)")
	if err := fs.Parse(args[1:]); err != nil {
		return err
	}
	env, err := app.New()
	if err != nil {
		return err
	}

	// resolve the source: a local skill directory, or an installed item id
	var sourceDir, id string
	if info, statErr := os.Stat(target); statErr == nil && info.IsDir() {
		abs, err := filepath.Abs(target)
		if err != nil {
			return err
		}
		sourceDir = abs
		id = strings.ToLower(filepath.Base(abs))
	} else {
		installs, err := env.State.Installs()
		if err != nil {
			return err
		}
		for _, r := range installs {
			if r.ID == target && r.Kind == string(registry.KindSkill) {
				sourceDir = r.Path
				id = r.ID
				break
			}
		}
		if sourceDir == "" {
			return fmt.Errorf("%q is neither a directory nor an installed skill", target)
		}
	}

	if *marketURL == "" {
		cfg, err := env.LoadConfig()
		if err != nil {
			return err
		}
		switch len(cfg.Marketplaces) {
		case 0:
			return fmt.Errorf("no marketplaces registered — run `quiver market add <git-url>`")
		case 1:
			*marketURL = cfg.Marketplaces[0]
		default:
			return fmt.Errorf("multiple marketplaces registered — pick one with --market <url>")
		}
	}

	fmt.Printf("publishing %s from %s\n→ %s\n", id, sourceDir, *marketURL)
	res, err := publish.Publish(context.Background(), publish.Request{
		ID: id, SourceDir: sourceDir, MarketURL: *marketURL, Summary: *summary,
	})
	if err != nil {
		return err
	}
	action := "new skill"
	if res.IsUpdate {
		action = "update"
	}
	fmt.Printf("prepared %s %s v%s on branch %s\n", action, id, res.Version, res.Branch)
	if res.PRURL != "" {
		fmt.Println("pull request:", res.PRURL)
	} else if res.NextSteps != "" {
		fmt.Println(res.NextSteps)
	}
	return nil
}
