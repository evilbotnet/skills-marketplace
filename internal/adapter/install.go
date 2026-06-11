package adapter

import (
	"fmt"
	"os"
	"path/filepath"
	"time"

	"github.com/evilbotnet/skills-marketplace/internal/fsutil"
	"github.com/evilbotnet/skills-marketplace/internal/registry"
	"github.com/evilbotnet/skills-marketplace/internal/state"
)

// Install copies an item's artifact verbatim from a synced marketplace
// checkout into the adapter's install location and returns the lockfile
// record. Source/SourceCommit identify provenance for later updates.
func Install(a Adapter, d Dirs, item registry.IndexItem, marketRoot, source, commit string) (state.Record, error) {
	return install(a, d, item, marketRoot, source, commit, ScopeGlobal)
}

// InstallScoped is Install with an explicit scope.
func InstallScoped(a Adapter, d Dirs, item registry.IndexItem, marketRoot, source, commit string, scope Scope) (state.Record, error) {
	return install(a, d, item, marketRoot, source, commit, scope)
}

func install(a Adapter, d Dirs, item registry.IndexItem, marketRoot, source, commit string, scope Scope) (state.Record, error) {
	var rec state.Record
	if !a.Supports(item.Kind) {
		return rec, fmt.Errorf("%s does not support %s items", a.DisplayName(), item.Kind)
	}
	if !item.SupportsTool(a.ID()) {
		return rec, fmt.Errorf("item %q is not marked compatible with %s", item.ID, a.DisplayName())
	}
	dest, err := a.InstallPath(d, item.Kind, scope, item.ID)
	if err != nil {
		return rec, err
	}
	src := filepath.Join(marketRoot, filepath.FromSlash(item.Artifact))
	info, err := os.Stat(src)
	if err != nil {
		return rec, fmt.Errorf("artifact missing in marketplace checkout: %w", err)
	}
	if info.IsDir() {
		if err := fsutil.CopyDir(src, dest); err != nil {
			return rec, err
		}
	} else {
		if err := fsutil.CopyFile(src, dest); err != nil {
			return rec, err
		}
	}
	hash, err := fsutil.TreeHash(dest)
	if err != nil {
		return rec, err
	}
	return state.Record{
		ID:           item.ID,
		Kind:         string(item.Kind),
		Version:      item.Version,
		Source:       source,
		SourceCommit: commit,
		Tool:         a.ID(),
		Scope:        string(scope),
		Path:         dest,
		TreeHash:     hash,
		InstalledAt:  time.Now().UTC(),
	}, nil
}

// Uninstall removes an installed item, refusing to delete content that no
// longer matches the recorded hash unless force is set.
func Uninstall(rec state.Record, force bool) error {
	if _, err := os.Stat(rec.Path); os.IsNotExist(err) {
		return nil // already gone
	}
	if !force {
		hash, err := fsutil.TreeHash(rec.Path)
		if err != nil {
			return err
		}
		if hash != rec.TreeHash {
			return fmt.Errorf("%s was modified since install; re-run with --force to remove anyway", rec.Path)
		}
	}
	return os.RemoveAll(rec.Path)
}
