package publish

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/evilbotnet/skills-marketplace/internal/registry"
)

func gitOrSkip(t *testing.T) {
	t.Helper()
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git not available")
	}
}

func runGit(t *testing.T, dir string, args ...string) string {
	t.Helper()
	cmd := exec.Command("git", args...)
	cmd.Dir = dir
	cmd.Env = append(os.Environ(),
		"GIT_AUTHOR_NAME=t", "GIT_AUTHOR_EMAIL=t@t",
		"GIT_COMMITTER_NAME=t", "GIT_COMMITTER_EMAIL=t@t")
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("git %v: %v\n%s", args, err, out)
	}
	return strings.TrimSpace(string(out))
}

func write(t *testing.T, path, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

// fixtureMarketplace builds a valid one-skill marketplace git repo and
// returns its path. Pushing to a non-bare repo needs a detached HEAD or
// receive.denyCurrentBranch; we configure the repo to accept pushes.
func fixtureMarketplace(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	write(t, filepath.Join(dir, "registry.yaml"), "schema: 1\nname: fixture\n")
	write(t, filepath.Join(dir, "skills", "existing", "marketplace.yaml"),
		"schema: 1\nid: existing\nkind: skill\nversion: 1.0.0\nsummary: An existing skill.\n")
	write(t, filepath.Join(dir, "skills", "existing", "skill", "SKILL.md"),
		"---\nname: existing\ndescription: does things\n---\nbody v1\n")
	if err := registry.Generate(dir); err != nil {
		t.Fatal(err)
	}
	runGit(t, dir, "init", "-b", "main")
	runGit(t, dir, "config", "receive.denyCurrentBranch", "ignore")
	runGit(t, dir, "add", ".")
	runGit(t, dir, "commit", "-m", "init")
	return dir
}

func TestPublishUpdateBumpsVersionAndPushesBranch(t *testing.T) {
	gitOrSkip(t)
	mkt := fixtureMarketplace(t)

	// locally improved copy of the existing skill
	local := t.TempDir()
	write(t, filepath.Join(local, "SKILL.md"), "---\nname: existing\ndescription: does things\n---\nbody v2 improved\n")

	res, err := Publish(context.Background(), Request{
		ID: "existing", SourceDir: local, MarketURL: mkt, WorkDir: t.TempDir(),
	})
	if err != nil {
		t.Fatal(err)
	}
	if !res.IsUpdate || res.Version != "1.0.1" {
		t.Errorf("want update to 1.0.1, got update=%v version=%s", res.IsUpdate, res.Version)
	}
	if !strings.HasPrefix(res.Branch, "quiver/publish-existing-") {
		t.Errorf("branch = %q", res.Branch)
	}

	// the branch must exist upstream with the new content + version bump
	show := runGit(t, mkt, "show", res.Branch+":skills/existing/skill/SKILL.md")
	if !strings.Contains(show, "body v2 improved") {
		t.Errorf("pushed branch missing new content:\n%s", show)
	}
	meta := runGit(t, mkt, "show", res.Branch+":skills/existing/marketplace.yaml")
	if !strings.Contains(meta, "version: 1.0.1") {
		t.Errorf("version not bumped on branch:\n%s", meta)
	}
	idx := runGit(t, mkt, "show", res.Branch+":index.yaml")
	if !strings.Contains(idx, "1.0.1") {
		t.Errorf("index not regenerated on branch:\n%s", idx)
	}
	// main untouched
	mainMeta := runGit(t, mkt, "show", "main:skills/existing/marketplace.yaml")
	if !strings.Contains(mainMeta, "version: 1.0.0") {
		t.Error("main branch was modified")
	}
}

func TestPublishNewSkillScaffoldsMetadata(t *testing.T) {
	gitOrSkip(t)
	mkt := fixtureMarketplace(t)

	local := t.TempDir()
	skillDir := filepath.Join(local, "my-new-skill")
	write(t, filepath.Join(skillDir, "SKILL.md"),
		"---\nname: my-new-skill\ndescription: Solves new problems. Use when stuck.\n---\nbody\n")

	res, err := Publish(context.Background(), Request{
		ID: "my-new-skill", SourceDir: skillDir, MarketURL: mkt, WorkDir: t.TempDir(),
	})
	if err != nil {
		t.Fatal(err)
	}
	if res.IsUpdate || res.Version != "0.1.0" {
		t.Errorf("want new item at 0.1.0, got update=%v version=%s", res.IsUpdate, res.Version)
	}
	meta := runGit(t, mkt, "show", res.Branch+":skills/my-new-skill/marketplace.yaml")
	if !strings.Contains(meta, "summary: Solves new problems.") {
		t.Errorf("summary not derived from SKILL.md description:\n%s", meta)
	}
	if !strings.Contains(meta, "TODO before merge") {
		t.Errorf("authoring TODO header missing:\n%s", meta)
	}
}

func TestPublishRejectsNonSkillDir(t *testing.T) {
	gitOrSkip(t)
	if _, err := Publish(context.Background(), Request{
		ID: "x", SourceDir: t.TempDir(), MarketURL: "ignored",
	}); err == nil || !strings.Contains(err.Error(), "SKILL.md") {
		t.Errorf("want SKILL.md error, got %v", err)
	}
}
