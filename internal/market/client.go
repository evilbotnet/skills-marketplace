// Package market fetches marketplace git repositories into a local cache
// by shelling out to the system git binary, so SSH agents and credential
// helpers work exactly as they do for the user's normal git usage.
package market

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"github.com/evilbotnet/skills-marketplace/internal/registry"
)

type Client struct {
	CacheDir string // e.g. ~/.cache/quiver/marketplaces
}

// Marketplace is a synced local copy of a remote marketplace repo. Dir is
// the marketplace root (where index.yaml lives), which may be a
// marketplace/ subdirectory of RepoDir in monorepo layouts.
type Marketplace struct {
	URL     string
	RepoDir string // git checkout root
	Dir     string // marketplace root inside the checkout
	Commit  string // HEAD commit after sync
}

func gitAvailable() error {
	if _, err := exec.LookPath("git"); err != nil {
		return fmt.Errorf("git is required but not found on PATH")
	}
	return nil
}

// cachePath returns a stable directory name for a remote URL.
func (c Client) cachePath(url string) string {
	sum := sha256.Sum256([]byte(url))
	return filepath.Join(c.CacheDir, hex.EncodeToString(sum[:8]))
}

// Sync clones the repo if absent, otherwise pulls. Returns the synced
// marketplace with its HEAD commit.
func (c Client) Sync(ctx context.Context, url string) (Marketplace, error) {
	if err := gitAvailable(); err != nil {
		return Marketplace{}, err
	}
	// Plain local paths are used directly without cloning — handy for
	// development and marketplaces on shared mounts. file:// URLs go
	// through a real clone like any other remote.
	if dir, ok := localDir(url); ok {
		commit, _ := c.git(ctx, dir, "rev-parse", "HEAD")
		return c.finish(url, dir, strings.TrimSpace(commit))
	}

	dir := c.cachePath(url)
	if _, err := os.Stat(filepath.Join(dir, ".git")); os.IsNotExist(err) {
		if err := os.MkdirAll(c.CacheDir, 0o755); err != nil {
			return Marketplace{}, err
		}
		if out, err := c.git(ctx, "", "clone", "--depth", "1", url, dir); err != nil {
			return Marketplace{}, fmt.Errorf("cloning %s: %v\n%s", url, err, out)
		}
	} else {
		if out, err := c.git(ctx, dir, "pull", "--ff-only"); err != nil {
			return Marketplace{}, fmt.Errorf("updating %s: %v\n%s", url, err, out)
		}
	}
	commit, err := c.git(ctx, dir, "rev-parse", "HEAD")
	if err != nil {
		return Marketplace{}, fmt.Errorf("resolving HEAD of %s: %w", url, err)
	}
	return c.finish(url, dir, strings.TrimSpace(commit))
}

// finish resolves the marketplace root inside the checkout (root or
// marketplace/ subdir).
func (c Client) finish(url, repoDir, commit string) (Marketplace, error) {
	root, err := registry.RootIn(repoDir)
	if err != nil {
		return Marketplace{}, fmt.Errorf("%s: %w", url, err)
	}
	return Marketplace{URL: url, RepoDir: repoDir, Dir: root, Commit: commit}, nil
}

// localDir reports whether url refers to a local directory checkout.
func localDir(url string) (string, bool) {
	if strings.Contains(url, "://") || strings.HasPrefix(url, "git@") {
		return "", false
	}
	abs, err := filepath.Abs(url)
	if err != nil {
		return "", false
	}
	if info, err := os.Stat(abs); err == nil && info.IsDir() {
		return abs, true
	}
	return "", false
}

func (c Client) git(ctx context.Context, dir string, args ...string) (string, error) {
	cmd := exec.CommandContext(ctx, "git", args...)
	if dir != "" {
		cmd.Dir = dir
	}
	out, err := cmd.CombinedOutput()
	return string(out), err
}
