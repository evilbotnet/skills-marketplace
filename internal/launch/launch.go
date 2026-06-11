// Package launch turns an adapter.Launch plan into a running process:
// resolves secret env refs from the parent environment, applies pending
// config writes (with timestamped backups), and hands the terminal over.
package launch

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"time"

	"github.com/evilbotnet/skills-marketplace/internal/adapter"
)

// ResolveEnv produces the final list of VAR=VALUE pairs to inject,
// resolving EnvRefs against the parent environment. Secret values are
// pulled at the last moment and never persisted.
func ResolveEnv(l adapter.Launch) (map[string]string, error) {
	env := map[string]string{}
	for k, v := range l.Env {
		env[k] = v
	}
	for target, source := range l.EnvRefs {
		val, ok := os.LookupEnv(source)
		if !ok || val == "" {
			return nil, fmt.Errorf("environment variable %s is not set (the profile references it for credentials)", source)
		}
		env[target] = val
	}
	return env, nil
}

// ApplyConfigWrites performs each pending write, backing up any existing
// file to <backupDir>/<timestamp>-<filename> first. Writes are expected to
// be idempotent; an unchanged result skips the disk write and backup.
func ApplyConfigWrites(l adapter.Launch, backupDir string) error {
	for _, w := range l.ConfigWrites {
		existing, err := os.ReadFile(w.Path)
		if err != nil && !os.IsNotExist(err) {
			return err
		}
		updated, err := w.Apply(existing)
		if err != nil {
			return fmt.Errorf("updating %s: %w", w.Path, err)
		}
		if string(updated) == string(existing) {
			continue
		}
		if existing != nil {
			if err := os.MkdirAll(backupDir, 0o755); err != nil {
				return err
			}
			stamp := time.Now().UTC().Format("20060102-150405")
			backup := filepath.Join(backupDir, stamp+"-"+filepath.Base(w.Path))
			if err := os.WriteFile(backup, existing, 0o600); err != nil {
				return fmt.Errorf("backing up %s: %w", w.Path, err)
			}
		}
		if err := os.MkdirAll(filepath.Dir(w.Path), 0o755); err != nil {
			return err
		}
		if err := os.WriteFile(w.Path, updated, 0o600); err != nil {
			return err
		}
	}
	return nil
}

// CheckBinary verifies the launch target exists before any side effects
// (callers run this before ApplyConfigWrites).
func CheckBinary(l adapter.Launch) error {
	if _, err := exec.LookPath(l.Argv[0]); err != nil {
		return fmt.Errorf("%s is not installed or not on PATH", l.Argv[0])
	}
	return nil
}

// Exec replaces the current process (or spawns with stdio passthrough on
// platforms without execve) so the tool fully owns the terminal.
func Exec(l adapter.Launch, env map[string]string) error {
	bin, err := exec.LookPath(l.Argv[0])
	if err != nil {
		return fmt.Errorf("%s is not installed or not on PATH", l.Argv[0])
	}
	full := os.Environ()
	for k, v := range env {
		full = append(full, k+"="+v)
	}
	return sysExec(bin, l.Argv, full)
}

// PrintPlan renders the launch plan for previews and --print-env: exact
// argv, env names (secret VALUES are shown as the source var reference),
// and pending config writes.
func PrintPlan(l adapter.Launch) string {
	out := "command: "
	for i, a := range l.Argv {
		if i > 0 {
			out += " "
		}
		out += a
	}
	out += "\n"

	keys := make([]string, 0, len(l.Env)+len(l.EnvRefs))
	for k := range l.Env {
		keys = append(keys, k)
	}
	for k := range l.EnvRefs {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, k := range keys {
		if src, ok := l.EnvRefs[k]; ok {
			out += fmt.Sprintf("env: %s=<value of $%s>\n", k, src)
		} else {
			out += fmt.Sprintf("env: %s=%s\n", k, l.Env[k])
		}
	}
	for _, w := range l.ConfigWrites {
		out += fmt.Sprintf("config: %s — %s\n", w.Path, w.Describe)
	}
	return out
}
