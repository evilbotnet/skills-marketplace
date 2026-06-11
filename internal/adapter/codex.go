package adapter

import (
	"fmt"
	"path/filepath"
	"strings"

	"github.com/evilbotnet/skills-marketplace/internal/configedit"
	"github.com/evilbotnet/skills-marketplace/internal/profile"
	"github.com/evilbotnet/skills-marketplace/internal/registry"
)

// Codex integrates the OpenAI Codex CLI. Custom endpoints require entries
// in ~/.codex/config.toml; quiver adds them inside managed, namespaced
// blocks so user content is never touched, and launches with --profile.
type Codex struct{}

func (Codex) ID() string          { return "codex" }
func (Codex) DisplayName() string { return "Codex CLI" }
func (Codex) Binary() string      { return "codex" }

func (Codex) Supports(kind registry.Kind) bool { return kind == registry.KindSkill }

func (Codex) InstallPath(d Dirs, kind registry.Kind, scope Scope, id string) (string, error) {
	if err := requireProject(d, scope); err != nil {
		return "", err
	}
	if kind != registry.KindSkill {
		return "", fmt.Errorf("codex does not support %q items", kind)
	}
	if scope == ScopeProject {
		return filepath.Join(d.ProjectDir, ".agents", "skills", id), nil
	}
	return filepath.Join(d.Home, ".codex", "skills", id), nil
}

// tomlID converts a profile name into a bare TOML table key.
func tomlID(name string) string { return "quiver_" + strings.ReplaceAll(name, "-", "_") }

func (Codex) ApplyProfile(d Dirs, p profile.Profile) (Launch, error) {
	if p.Kind == profile.KindAnthropic {
		return Launch{}, fmt.Errorf("codex requires an OpenAI-compatible endpoint; use an openai-compat profile pointed at a proxy")
	}
	providerID := tomlID(p.Name)
	profileID := "quiver-" + p.Name
	baseURL := p.BaseURL
	if baseURL == "" && p.Kind == profile.KindOllama {
		baseURL = "http://localhost:11434/v1"
	}

	var b strings.Builder
	fmt.Fprintf(&b, "[model_providers.%s]\n", providerID)
	fmt.Fprintf(&b, "name = %q\n", "quiver profile "+p.Name)
	fmt.Fprintf(&b, "base_url = %q\n", baseURL)
	fmt.Fprintf(&b, "wire_api = \"chat\"\n")
	if p.APIKeyEnv != "" {
		fmt.Fprintf(&b, "env_key = %q\n", p.APIKeyEnv)
	}
	fmt.Fprintf(&b, "\n[profiles.%q]\n", profileID)
	fmt.Fprintf(&b, "model = %q\n", p.Model)
	fmt.Fprintf(&b, "model_provider = %q\n", providerID)
	block := b.String()

	configPath := filepath.Join(d.Home, ".codex", "config.toml")
	l := Launch{
		Argv: []string{"codex", "--profile", profileID},
		Env:  map[string]string{},
		ConfigWrites: []ConfigWrite{{
			Path:     configPath,
			Describe: fmt.Sprintf("add managed provider block [model_providers.%s] + [profiles.%s] (existing content untouched)", providerID, profileID),
			Apply: func(existing []byte) ([]byte, error) {
				return configedit.UpsertTOMLBlock(existing, "profile-"+p.Name, block)
			},
		}},
	}
	if p.APIKeyEnv != "" {
		// codex reads the key itself via env_key; the passthrough ref just
		// guarantees the variable is present and exported.
		l.EnvRefs = map[string]string{p.APIKeyEnv: p.APIKeyEnv}
	}
	for k, v := range p.ExtraEnv {
		l.Env[k] = v
	}
	return l, nil
}
