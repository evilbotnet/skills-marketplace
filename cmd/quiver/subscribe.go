package main

import (
	"flag"
	"fmt"
	"strings"
	"time"

	"github.com/evilbotnet/skills-marketplace/internal/app"
	"github.com/evilbotnet/skills-marketplace/internal/market"
	"github.com/evilbotnet/skills-marketplace/internal/registry"
	"github.com/evilbotnet/skills-marketplace/internal/subscription"
)

// launchSyncTTL keeps tool launches instant when sessions start often.
const launchSyncTTL = time.Hour

func cmdSubscribe(args []string) error {
	if len(args) == 0 || strings.HasPrefix(args[0], "-") {
		return fmt.Errorf("usage: quiver subscribe <channel> --tool <tool> [--scope global|project] [--auto all|updates|none]")
	}
	channel := args[0]
	fs := flag.NewFlagSet("subscribe", flag.ContinueOnError)
	tool := fs.String("tool", "", "target tool")
	scope := fs.String("scope", "global", "install scope")
	auto := fs.String("auto", "updates", "auto policy: all|updates|none")
	marketURL := fs.String("market", "", "marketplace URL (defaults to the one defining the channel)")
	if err := fs.Parse(args[1:]); err != nil {
		return err
	}
	if *tool == "" {
		return fmt.Errorf("--tool is required")
	}
	env, err := app.New()
	if err != nil {
		return err
	}
	markets, err := syncAll(env)
	if err != nil {
		return err
	}

	// find the marketplace that defines this channel
	var found *market.Marketplace
	for url, m := range markets {
		if *marketURL != "" && url != *marketURL {
			continue
		}
		idx, err := registry.LoadIndex(m.Dir)
		if err != nil {
			return err
		}
		if _, ok := idx.Channel(channel); ok {
			mm := m
			found = &mm
			break
		}
	}
	if found == nil {
		return fmt.Errorf("channel %q not found in any registered marketplace (see `quiver channels`)", channel)
	}

	sub := app.Subscription{
		Marketplace: found.URL, Channel: channel,
		Tool: *tool, Scope: *scope, Auto: *auto,
	}
	if err := env.Subscribe(sub); err != nil {
		return err
	}
	fmt.Printf("subscribed %s to %s (%s, auto=%s)\n", *tool, channel, *scope, *auto)

	// initial sync: apply per policy, list what's pending
	return runSubscriptionSync(env, []app.Subscription{sub}, markets, true)
}

func cmdUnsubscribe(args []string) error {
	fs := flag.NewFlagSet("unsubscribe", flag.ContinueOnError)
	tool := fs.String("tool", "", "target tool")
	if len(args) == 0 || strings.HasPrefix(args[0], "-") {
		return fmt.Errorf("usage: quiver unsubscribe <channel> --tool <tool>")
	}
	if err := fs.Parse(args[1:]); err != nil {
		return err
	}
	if *tool == "" {
		return fmt.Errorf("--tool is required")
	}
	env, err := app.New()
	if err != nil {
		return err
	}
	if err := env.Unsubscribe(args[0], *tool); err != nil {
		return err
	}
	fmt.Printf("unsubscribed %s from %s (installed items stay installed)\n", *tool, args[0])
	return nil
}

func cmdSubscriptions(args []string) error {
	env, err := app.New()
	if err != nil {
		return err
	}
	cfg, err := env.LoadConfig()
	if err != nil {
		return err
	}
	if len(cfg.Subscriptions) == 0 {
		fmt.Println("no subscriptions — run `quiver subscribe <channel> --tool <tool>` (see `quiver channels`)")
		return nil
	}
	for _, s := range cfg.Subscriptions {
		cursor, _ := env.State.Cursor(s.Key())
		last := "never"
		if !cursor.LastSync.IsZero() {
			last = cursor.LastSync.Local().Format("2006-01-02 15:04")
		}
		fmt.Printf("%-16s %-10s scope=%-8s auto=%-8s last sync: %s\n", s.Channel, s.Tool, s.Scope, s.Auto, last)
	}
	return nil
}

func cmdChannels(args []string) error {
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
		for _, ch := range idx.Channels {
			fmt.Printf("%-16s %s\n", ch.ID, ch.Description)
			fmt.Printf("%-16s items: %s\n", "", strings.Join(ch.Items, ", "))
		}
	}
	return nil
}

// runSubscriptionSync builds and applies plans for the given
// subscriptions. Verbose mode prints a digest of new items; quiet mode
// (launch path) prints a one-liner only when something is pending.
func runSubscriptionSync(env app.Env, subs []app.Subscription, markets map[string]market.Marketplace, verbose bool) error {
	for _, sub := range subs {
		mkt, ok := markets[sub.Marketplace]
		if !ok {
			continue
		}
		plan, err := subscription.Build(env, sub, mkt)
		if err != nil {
			return err
		}
		applied, err := subscription.Apply(env, plan)
		if err != nil {
			return err
		}
		for _, item := range applied {
			fmt.Printf("[%s] %s → %s v%s\n", sub.Channel, sub.Tool, item.ID, item.Version)
		}
		for _, item := range plan.Drifted {
			fmt.Printf("[%s] %s v%s available but your copy is locally modified — `quiver publish %s` or reinstall to update\n",
				sub.Channel, item.ID, item.Version, item.ID)
		}
		pendingNew := plan.Sub.Auto != "all"
		if pendingNew && len(plan.New) > 0 {
			if verbose {
				fmt.Printf("[%s] new in channel for %s:\n", sub.Channel, sub.Tool)
				for _, item := range plan.New {
					fmt.Printf("  %-22s v%-7s %s\n", item.ID, item.Version, item.Summary)
				}
				fmt.Printf("install with `quiver install <id> --tool %s` or accept in the TUI digest\n", sub.Tool)
			} else {
				fmt.Printf("quiver: %d new item(s) in channel %q — open `quiver` to review\n", len(plan.New), sub.Channel)
			}
			// not marked seen here: the TUI digest owns dismissal
			if err := subscription.Touch(env, plan); err != nil {
				return err
			}
			continue
		}
		if err := subscription.MarkSeen(env, plan); err != nil {
			return err
		}
	}
	return nil
}

// syncSubscriptionsForLaunch is the pre-launch hook: cheap when within
// TTL, quiet, and never blocks the launch on sync failures.
func syncSubscriptionsForLaunch(env app.Env, tool string) {
	cfg, err := env.LoadConfig()
	if err != nil {
		return
	}
	var due []app.Subscription
	for _, s := range cfg.Subscriptions {
		if s.Tool == tool && subscription.Due(env, s, launchSyncTTL) {
			due = append(due, s)
		}
	}
	if len(due) == 0 {
		return
	}
	markets, err := syncAll(env)
	if err != nil {
		fmt.Printf("quiver: subscription sync skipped: %v\n", err)
		return
	}
	if err := runSubscriptionSync(env, due, markets, false); err != nil {
		fmt.Printf("quiver: subscription sync skipped: %v\n", err)
	}
}
