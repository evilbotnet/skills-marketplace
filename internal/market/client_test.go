package market

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

func gitOrSkip(t *testing.T) {
	t.Helper()
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git not available")
	}
}

// initFixtureRepo creates a git repo with one committed file and returns
// its path.
func initFixtureRepo(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	run := func(args ...string) {
		cmd := exec.Command("git", args...)
		cmd.Dir = dir
		cmd.Env = append(os.Environ(),
			"GIT_AUTHOR_NAME=t", "GIT_AUTHOR_EMAIL=t@t",
			"GIT_COMMITTER_NAME=t", "GIT_COMMITTER_EMAIL=t@t")
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v\n%s", args, err, out)
		}
	}
	run("init", "-b", "main")
	if err := os.WriteFile(filepath.Join(dir, "registry.yaml"), []byte("schema: 1\nname: fixture\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "index.yaml"), []byte("schema: 1\nitems: []\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	run("add", ".")
	run("commit", "-m", "init")
	return dir
}

func TestSyncLocalPath(t *testing.T) {
	gitOrSkip(t)
	repo := initFixtureRepo(t)
	c := Client{CacheDir: t.TempDir()}
	m, err := c.Sync(context.Background(), repo)
	if err != nil {
		t.Fatal(err)
	}
	if m.Dir != repo {
		t.Errorf("local path should be used directly: %q", m.Dir)
	}
	if m.Commit == "" {
		t.Error("commit not resolved")
	}
}

func TestSyncCloneAndPull(t *testing.T) {
	gitOrSkip(t)
	repo := initFixtureRepo(t)
	c := Client{CacheDir: t.TempDir()}
	// file:// URLs clone like real remotes (only plain paths short-circuit)
	url := "file://" + repo
	m, err := c.Sync(context.Background(), url)
	if err != nil {
		t.Fatal(err)
	}
	if m.Dir == repo {
		t.Error("expected a cache clone, not the source dir")
	}
	if _, err := os.Stat(filepath.Join(m.Dir, "index.yaml")); err != nil {
		t.Errorf("clone missing content: %v", err)
	}
	first := m.Commit

	// second sync = pull path
	m2, err := c.Sync(context.Background(), url)
	if err != nil {
		t.Fatal(err)
	}
	if m2.Commit != first {
		t.Errorf("commit changed without new commits: %s vs %s", first, m2.Commit)
	}
}
