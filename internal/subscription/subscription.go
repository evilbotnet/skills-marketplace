// Package subscription implements the channel-subscription sync loop:
// diff a subscribed channel against what is installed, auto-apply version
// updates (drift-safe), and surface newly-added channel members for the
// what's-new digest.
package subscription

import (
	"fmt"
	"os"
	"time"

	"github.com/evilbotnet/skills-marketplace/internal/adapter"
	"github.com/evilbotnet/skills-marketplace/internal/app"
	"github.com/evilbotnet/skills-marketplace/internal/fsutil"
	"github.com/evilbotnet/skills-marketplace/internal/market"
	"github.com/evilbotnet/skills-marketplace/internal/registry"
	"github.com/evilbotnet/skills-marketplace/internal/state"
)

// Plan is what a sync would do for one subscription.
type Plan struct {
	Sub     app.Subscription
	Market  market.Marketplace
	Channel registry.IndexChannel

	Updates []registry.IndexItem // installed, newer version upstream, not locally modified
	Drifted []registry.IndexItem // newer upstream but locally modified — never touched
	New     []registry.IndexItem // channel members not installed and not previously offered
}

// Empty reports whether the plan has nothing to do or show.
func (p Plan) Empty() bool {
	return len(p.Updates) == 0 && len(p.Drifted) == 0 && len(p.New) == 0
}

// Build computes the plan for one subscription against a synced
// marketplace checkout.
func Build(env app.Env, sub app.Subscription, mkt market.Marketplace) (Plan, error) {
	p := Plan{Sub: sub, Market: mkt}
	idx, err := registry.LoadIndex(mkt.Dir)
	if err != nil {
		return p, fmt.Errorf("%s: %w", mkt.URL, err)
	}
	ch, ok := idx.Channel(sub.Channel)
	if !ok {
		return p, fmt.Errorf("channel %q no longer exists in %s", sub.Channel, mkt.URL)
	}
	p.Channel = ch

	installs, err := env.State.Installs()
	if err != nil {
		return p, err
	}
	installed := map[string]state.Record{}
	for _, r := range installs {
		if r.Tool == sub.Tool {
			installed[r.ID] = r
		}
	}
	cursor, err := env.State.Cursor(sub.Key())
	if err != nil {
		return p, err
	}
	seen := map[string]bool{}
	for _, id := range cursor.Seen {
		seen[id] = true
	}

	a, err := adapter.ByID(sub.Tool)
	if err != nil {
		return p, err
	}
	for _, memberID := range ch.Items {
		item, ok := idx.Item(memberID)
		if !ok {
			continue // index gen guarantees this; tolerate anyway
		}
		if !a.Supports(item.Kind) || !item.SupportsTool(sub.Tool) {
			continue
		}
		rec, isInstalled := installed[item.ID]
		switch {
		case !isInstalled:
			if !seen[item.ID] {
				p.New = append(p.New, item)
			}
		case rec.Version != item.Version:
			if modified(rec) {
				p.Drifted = append(p.Drifted, item)
			} else {
				p.Updates = append(p.Updates, item)
			}
		}
	}
	return p, nil
}

func modified(rec state.Record) bool {
	if _, err := os.Stat(rec.Path); err != nil {
		return true // missing counts as modified: never silently reinstall over it
	}
	hash, err := fsutil.TreeHash(rec.Path)
	return err != nil || hash != rec.TreeHash
}

// Apply executes the plan per the subscription's auto policy:
// "all" installs updates and new members, "updates" installs updates
// only, "none" installs nothing (everything surfaces in the digest).
// It returns the items actually installed.
func Apply(env app.Env, p Plan) ([]registry.IndexItem, error) {
	a, err := adapter.ByID(p.Sub.Tool)
	if err != nil {
		return nil, err
	}
	var toInstall []registry.IndexItem
	if p.Sub.Auto != "none" {
		toInstall = append(toInstall, p.Updates...)
	}
	if p.Sub.Auto == "all" {
		toInstall = append(toInstall, p.New...)
	}
	var done []registry.IndexItem
	for _, item := range toInstall {
		rec, err := adapter.InstallScoped(a, env.Dirs, item, p.Market.Dir, p.Market.URL, p.Market.Commit, adapter.Scope(p.Sub.Scope))
		if err != nil {
			return done, fmt.Errorf("installing %s: %w", item.ID, err)
		}
		if err := env.State.AddInstall(rec); err != nil {
			return done, err
		}
		done = append(done, item)
	}
	return done, nil
}

// InstallNew installs a subset of the plan's New items (the digest's
// accept path) and marks ALL offered new items as seen so the digest
// never re-prompts for the ones the user skipped.
func InstallNew(env app.Env, p Plan, accepted []registry.IndexItem) error {
	a, err := adapter.ByID(p.Sub.Tool)
	if err != nil {
		return err
	}
	for _, item := range accepted {
		rec, err := adapter.InstallScoped(a, env.Dirs, item, p.Market.Dir, p.Market.URL, p.Market.Commit, adapter.Scope(p.Sub.Scope))
		if err != nil {
			return fmt.Errorf("installing %s: %w", item.ID, err)
		}
		if err := env.State.AddInstall(rec); err != nil {
			return err
		}
	}
	return MarkSeen(env, p)
}

// MarkSeen records every offered New item in the cursor (the digest's
// skip path) and stamps the sync time.
func MarkSeen(env app.Env, p Plan) error {
	cursor, err := env.State.Cursor(p.Sub.Key())
	if err != nil {
		return err
	}
	have := map[string]bool{}
	for _, id := range cursor.Seen {
		have[id] = true
	}
	for _, item := range p.New {
		if !have[item.ID] {
			cursor.Seen = append(cursor.Seen, item.ID)
		}
	}
	cursor.LastSync = time.Now().UTC()
	cursor.Commit = p.Market.Commit
	return env.State.SetCursor(p.Sub.Key(), cursor)
}

// Touch stamps the cursor's sync time without marking anything seen
// (used after applying updates when the digest is deferred).
func Touch(env app.Env, p Plan) error {
	cursor, err := env.State.Cursor(p.Sub.Key())
	if err != nil {
		return err
	}
	cursor.LastSync = time.Now().UTC()
	cursor.Commit = p.Market.Commit
	return env.State.SetCursor(p.Sub.Key(), cursor)
}

// Due reports whether a subscription should sync given the TTL.
func Due(env app.Env, sub app.Subscription, ttl time.Duration) bool {
	cursor, err := env.State.Cursor(sub.Key())
	if err != nil {
		return true
	}
	return time.Since(cursor.LastSync) >= ttl
}
