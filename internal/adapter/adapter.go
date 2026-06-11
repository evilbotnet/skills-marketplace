// Package adapter defines the per-tool integration contract: where items
// install, how a model profile translates into env/flags/config, and how
// the tool is launched.
package adapter

import (
	"context"
	"fmt"
	"os/exec"
	"strings"

	"github.com/evilbotnet/skills-marketplace/internal/profile"
	"github.com/evilbotnet/skills-marketplace/internal/registry"
)

type Scope string

const (
	ScopeGlobal  Scope = "global"
	ScopeProject Scope = "project"
)

// Dirs carries every base directory an adapter may need, injected rather
// than discovered, so tests can run entirely inside temp dirs.
type Dirs struct {
	Home       string // user home
	XDGConfig  string // ~/.config
	ProjectDir string // cwd for project-scope installs ("" if none)
}

// ConfigWrite is a pending, user-visible modification to a tool config
// file. Apply receives the current file contents (nil if absent) and
// returns the new contents. Writes are additive and idempotent.
type ConfigWrite struct {
	Path     string
	Describe string
	Apply    func(existing []byte) ([]byte, error)
}

// Launch is the fully-resolved plan for starting a tool with a profile.
type Launch struct {
	Argv []string
	// Env holds literal variable values to inject.
	Env map[string]string
	// EnvRefs maps a target variable to the NAME of a parent-environment
	// variable whose value it should receive at exec time. Secrets flow
	// through here so they are never persisted anywhere.
	EnvRefs      map[string]string
	ConfigWrites []ConfigWrite
}

type Adapter interface {
	ID() string
	DisplayName() string
	// Binary is the executable looked up on PATH for detection and launch.
	Binary() string
	Supports(kind registry.Kind) bool
	// InstallPath returns the destination directory (skills/plugins) or
	// file (agents) for an item.
	InstallPath(d Dirs, kind registry.Kind, scope Scope, id string) (string, error)
	// ApplyProfile translates a profile into a launch plan. It must not
	// perform any writes itself.
	ApplyProfile(d Dirs, p profile.Profile) (Launch, error)
}

// DetectInstalled reports whether the adapter's binary is on PATH and its
// version string when cheaply available.
func DetectInstalled(ctx context.Context, a Adapter) (bool, string) {
	path, err := exec.LookPath(a.Binary())
	if err != nil {
		return false, ""
	}
	out, err := exec.CommandContext(ctx, path, "--version").Output()
	if err != nil {
		return true, ""
	}
	return true, strings.TrimSpace(string(out))
}

// All returns every adapter in stable display order.
func All() []Adapter {
	return []Adapter{Claude{}, OpenCode{}, Codex{}, Pi{}}
}

// ByID resolves an adapter by its identifier.
func ByID(id string) (Adapter, error) {
	for _, a := range All() {
		if a.ID() == id {
			return a, nil
		}
	}
	return nil, fmt.Errorf("unknown tool %q (valid: claude, opencode, codex, pi)", id)
}

// requireProject validates project-scope preconditions.
func requireProject(d Dirs, scope Scope) error {
	if scope == ScopeProject && d.ProjectDir == "" {
		return fmt.Errorf("project scope requires a project directory")
	}
	return nil
}
