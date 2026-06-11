package adapter

import (
	"fmt"
	"path/filepath"

	"github.com/evilbotnet/skills-marketplace/internal/profile"
	"github.com/evilbotnet/skills-marketplace/internal/registry"
)

// Claude integrates Claude Code. Profile application is pure env + flags —
// no config files are ever touched.
type Claude struct{}

func (Claude) ID() string          { return "claude" }
func (Claude) DisplayName() string { return "Claude Code" }
func (Claude) Binary() string      { return "claude" }

func (Claude) Supports(kind registry.Kind) bool { return true }

func (Claude) InstallPath(d Dirs, kind registry.Kind, scope Scope, id string) (string, error) {
	if err := requireProject(d, scope); err != nil {
		return "", err
	}
	base := filepath.Join(d.Home, ".claude")
	if scope == ScopeProject {
		base = filepath.Join(d.ProjectDir, ".claude")
	}
	switch kind {
	case registry.KindSkill:
		return filepath.Join(base, "skills", id), nil
	case registry.KindAgent:
		return filepath.Join(base, "agents", id+".md"), nil
	case registry.KindPlugin:
		if scope == ScopeProject {
			return "", fmt.Errorf("claude plugins install globally; use global scope (or `claude plugin marketplace add` for native installs)")
		}
		return filepath.Join(base, "plugins", id), nil
	}
	return "", fmt.Errorf("unsupported kind %q", kind)
}

func (Claude) ApplyProfile(d Dirs, p profile.Profile) (Launch, error) {
	l := Launch{
		Argv: []string{"claude", "--model", p.Model},
		Env:  map[string]string{"ANTHROPIC_MODEL": p.Model},
	}
	if p.BaseURL != "" {
		l.Env["ANTHROPIC_BASE_URL"] = p.BaseURL
	} else if p.Kind != profile.KindAnthropic {
		return l, fmt.Errorf("claude needs an Anthropic-protocol endpoint: set base_url to a proxy (e.g. LiteLLM) for %s profiles", p.Kind)
	}
	if p.SmallModel != "" {
		l.Env["ANTHROPIC_SMALL_FAST_MODEL"] = p.SmallModel
		l.Env["CLAUDE_CODE_SUBAGENT_MODEL"] = p.SmallModel
	}
	if p.APIKeyEnv != "" {
		l.EnvRefs = map[string]string{"ANTHROPIC_API_KEY": p.APIKeyEnv}
	}
	for k, v := range p.ExtraEnv {
		l.Env[k] = v
	}
	return l, nil
}
