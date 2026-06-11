// Package publish implements the contribution loop: take a local or
// locally-modified skill, write it into a fresh clone of the marketplace
// repo on a branch, regenerate the index, and open a pull request (or
// push the branch and print instructions when gh isn't available).
package publish

import (
	"bytes"
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"gopkg.in/yaml.v3"

	"github.com/evilbotnet/skills-marketplace/internal/fsutil"
	"github.com/evilbotnet/skills-marketplace/internal/registry"
)

// Request describes one publish operation. SourceDir must contain a
// SKILL.md (only skills are publishable from local copies; agents and
// plugins are authored in the marketplace repo directly).
type Request struct {
	ID        string
	SourceDir string
	MarketURL string
	Summary   string // required for NEW items; ignored for updates
	WorkDir   string // scratch space; a temp dir is created if empty
}

// Result reports what happened and what the user should do next.
type Result struct {
	Branch    string
	IsUpdate  bool
	Version   string
	PRURL     string // set when gh created a PR
	NextSteps string // human instructions when no PR was created
}

// skillFrontmatter is the subset of SKILL.md frontmatter we read to
// prefill metadata for new items.
type skillFrontmatter struct {
	Name        string `yaml:"name"`
	Description string `yaml:"description"`
}

func readFrontmatter(skillMD string) (skillFrontmatter, error) {
	var fm skillFrontmatter
	data, err := os.ReadFile(skillMD)
	if err != nil {
		return fm, err
	}
	parts := strings.SplitN(string(data), "---", 3)
	if len(parts) < 3 {
		return fm, fmt.Errorf("%s has no frontmatter", skillMD)
	}
	if err := yaml.Unmarshal([]byte(parts[1]), &fm); err != nil {
		return fm, fmt.Errorf("parsing %s frontmatter: %w", skillMD, err)
	}
	return fm, nil
}

func bumpPatch(version string) string {
	parts := strings.Split(version, ".")
	if len(parts) != 3 {
		return version
	}
	if n, err := strconv.Atoi(parts[2]); err == nil {
		parts[2] = strconv.Itoa(n + 1)
	}
	return strings.Join(parts, ".")
}

func git(dir string, args ...string) (string, error) {
	cmd := exec.Command("git", args...)
	cmd.Dir = dir
	out, err := cmd.CombinedOutput()
	if err != nil {
		return "", fmt.Errorf("git %s: %v\n%s", strings.Join(args, " "), err, out)
	}
	return strings.TrimSpace(string(out)), nil
}

// Publish runs the full flow. The quiver binary (argv[0]) is re-invoked
// for nothing; registry generation happens in-process.
func Publish(ctx context.Context, req Request) (Result, error) {
	var res Result
	if _, err := os.Stat(filepath.Join(req.SourceDir, "SKILL.md")); err != nil {
		return res, fmt.Errorf("%s does not contain a SKILL.md — only skills can be published from local copies", req.SourceDir)
	}

	// 1. fresh clone so the shared cache never gets dirtied
	work := req.WorkDir
	if work == "" {
		var err error
		work, err = os.MkdirTemp("", "quiver-publish-*")
		if err != nil {
			return res, err
		}
	}
	clone := filepath.Join(work, "marketplace")
	if _, err := git("", "clone", req.MarketURL, clone); err != nil {
		return res, fmt.Errorf("cloning marketplace: %w", err)
	}
	// the marketplace may live at the repo root or in marketplace/
	root, err := registry.RootIn(clone)
	if err != nil {
		return res, err
	}

	// 2. new item or update?
	itemDir := filepath.Join(root, "skills", req.ID)
	metaPath := filepath.Join(itemDir, "marketplace.yaml")
	var version string
	if data, err := os.ReadFile(metaPath); err == nil {
		res.IsUpdate = true
		var item registry.Item
		if err := yaml.Unmarshal(data, &item); err != nil {
			return res, fmt.Errorf("parsing existing %s: %w", metaPath, err)
		}
		version = bumpPatch(item.Version)
		updated := bytes.Replace(data,
			[]byte("version: "+item.Version),
			[]byte("version: "+version), 1)
		if err := os.WriteFile(metaPath, updated, 0o644); err != nil {
			return res, err
		}
	} else {
		version = "0.1.0"
		summary := req.Summary
		if summary == "" {
			fm, err := readFrontmatter(filepath.Join(req.SourceDir, "SKILL.md"))
			if err != nil || fm.Description == "" {
				return res, fmt.Errorf("new item needs --summary (could not derive one from SKILL.md)")
			}
			summary = fm.Description
			if i := strings.IndexAny(summary, ".\n"); i > 0 {
				summary = summary[:i+1]
			}
		}
		meta := registry.Item{
			Schema: 1, ID: req.ID, Kind: registry.KindSkill,
			Version: version, Summary: strings.TrimSpace(summary),
		}
		data, err := yaml.Marshal(meta)
		if err != nil {
			return res, err
		}
		if err := os.MkdirAll(itemDir, 0o755); err != nil {
			return res, err
		}
		header := "# TODO before merge: add usage, examples, tools, and tags.\n# See docs/marketplace-spec.md in the marketplace template.\n"
		if err := os.WriteFile(metaPath, append([]byte(header), data...), 0o644); err != nil {
			return res, err
		}
	}
	res.Version = version

	// 3. copy the artifact verbatim and regenerate the index
	if err := fsutil.CopyDir(req.SourceDir, filepath.Join(itemDir, "skill")); err != nil {
		return res, err
	}
	if _, err := registryLoadValidate(root, req.ID); err != nil {
		return res, err
	}
	if err := registry.Generate(root); err != nil {
		return res, err
	}

	// 4. branch, commit
	branch := fmt.Sprintf("quiver/publish-%s-%s", req.ID, time.Now().UTC().Format("20060102-150405"))
	res.Branch = branch
	if _, err := git(clone, "checkout", "-b", branch); err != nil {
		return res, err
	}
	if _, err := git(clone, "add", "-A"); err != nil {
		return res, err
	}
	action := "add"
	if res.IsUpdate {
		action = "update"
	}
	msg := fmt.Sprintf("%s skill %s v%s (via quiver publish)", action, req.ID, version)
	if _, err := git(clone, "-c", "user.name=quiver", "-c", "user.email=quiver@localhost", "commit", "-m", msg); err != nil {
		return res, err
	}

	// 5. push + PR
	if _, err := git(clone, "push", "-u", "origin", branch); err != nil {
		return res, fmt.Errorf("pushing branch (do you have write access to %s?): %w", req.MarketURL, err)
	}
	if isGitHub(req.MarketURL) {
		if _, err := exec.LookPath("gh"); err == nil {
			prCmd := exec.CommandContext(ctx, "gh", "pr", "create",
				"--title", msg,
				"--body", fmt.Sprintf("Published with `quiver publish`.\n\n- item: `%s`\n- version: `%s`\n\nReview the skill content carefully — skills instruct agents.", req.ID, version),
				"--head", branch)
			prCmd.Dir = clone
			if prOut, err := prCmd.CombinedOutput(); err == nil {
				res.PRURL = strings.TrimSpace(string(prOut))
				return res, nil
			} else {
				res.NextSteps = fmt.Sprintf("branch %s pushed, but `gh pr create` failed:\n%s\nopen the PR manually.", branch, strings.TrimSpace(string(prOut)))
				return res, nil
			}
		}
	}
	res.NextSteps = fmt.Sprintf("branch %s pushed to %s — open a merge request/PR from it (or merge locally for path-based marketplaces).", branch, req.MarketURL)
	return res, nil
}

func isGitHub(url string) bool {
	return strings.Contains(url, "github.com")
}

// registryLoadValidate re-validates the whole tree and confirms the
// published item is present.
func registryLoadValidate(root, id string) (registry.Item, error) {
	items, err := registry.LoadItems(root)
	if err != nil {
		return registry.Item{}, fmt.Errorf("marketplace validation failed: %w", err)
	}
	for _, it := range items {
		if it.ID == id {
			return it, nil
		}
	}
	return registry.Item{}, fmt.Errorf("published item %q did not validate", id)
}
