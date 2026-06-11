package launch

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/evilbotnet/skills-marketplace/internal/adapter"
)

func TestResolveEnvPullsSecretsFromParent(t *testing.T) {
	t.Setenv("TEST_SECRET_VAR", "shh")
	l := adapter.Launch{
		Env:     map[string]string{"PLAIN": "v"},
		EnvRefs: map[string]string{"TARGET_KEY": "TEST_SECRET_VAR"},
	}
	env, err := ResolveEnv(l)
	if err != nil {
		t.Fatal(err)
	}
	if env["TARGET_KEY"] != "shh" || env["PLAIN"] != "v" {
		t.Errorf("resolved env wrong: %v", env)
	}
}

func TestResolveEnvFailsOnMissingSecret(t *testing.T) {
	l := adapter.Launch{EnvRefs: map[string]string{"K": "DEFINITELY_NOT_SET_VAR_12345"}}
	if _, err := ResolveEnv(l); err == nil || !strings.Contains(err.Error(), "DEFINITELY_NOT_SET_VAR_12345") {
		t.Errorf("want missing-var error naming the variable, got %v", err)
	}
}

func TestApplyConfigWritesBacksUpAndSkipsNoops(t *testing.T) {
	dir := t.TempDir()
	cfg := filepath.Join(dir, "config.toml")
	backups := filepath.Join(dir, "backups")
	if err := os.WriteFile(cfg, []byte("original\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	l := adapter.Launch{ConfigWrites: []adapter.ConfigWrite{{
		Path: cfg,
		Apply: func(existing []byte) ([]byte, error) {
			return append(existing, []byte("added\n")...), nil
		},
	}}}
	if err := ApplyConfigWrites(l, backups); err != nil {
		t.Fatal(err)
	}
	data, _ := os.ReadFile(cfg)
	if string(data) != "original\nadded\n" {
		t.Errorf("config = %q", data)
	}
	entries, err := os.ReadDir(backups)
	if err != nil || len(entries) != 1 {
		t.Fatalf("want 1 backup, got %v (%v)", entries, err)
	}
	backup, _ := os.ReadFile(filepath.Join(backups, entries[0].Name()))
	if string(backup) != "original\n" {
		t.Errorf("backup = %q", backup)
	}

	// no-op write: no new backup
	noop := adapter.Launch{ConfigWrites: []adapter.ConfigWrite{{
		Path:  cfg,
		Apply: func(existing []byte) ([]byte, error) { return existing, nil },
	}}}
	if err := ApplyConfigWrites(noop, backups); err != nil {
		t.Fatal(err)
	}
	entries, _ = os.ReadDir(backups)
	if len(entries) != 1 {
		t.Errorf("no-op write created a backup; have %d", len(entries))
	}
}

func TestPrintPlanHidesSecretValues(t *testing.T) {
	t.Setenv("SECRET_SRC", "do-not-print")
	l := adapter.Launch{
		Argv:    []string{"claude", "--model", "x"},
		Env:     map[string]string{"A": "1"},
		EnvRefs: map[string]string{"ANTHROPIC_API_KEY": "SECRET_SRC"},
	}
	out := PrintPlan(l)
	if strings.Contains(out, "do-not-print") {
		t.Error("plan output leaked a secret value")
	}
	if !strings.Contains(out, "ANTHROPIC_API_KEY=<value of $SECRET_SRC>") {
		t.Errorf("plan should show the env ref, got:\n%s", out)
	}
}
