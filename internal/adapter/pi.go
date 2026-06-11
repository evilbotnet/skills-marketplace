package adapter

import (
	"fmt"
	"path/filepath"

	"github.com/evilbotnet/skills-marketplace/internal/configedit"
	"github.com/evilbotnet/skills-marketplace/internal/profile"
	"github.com/evilbotnet/skills-marketplace/internal/registry"
)

// Pi integrates the pi coding agent (badlogic/pi-mono). Built-in providers
// launch with pure CLI flags; custom endpoints need a provider entry merged
// into ~/.pi/agent/models.json under a namespaced key.
type Pi struct{}

func (Pi) ID() string          { return "pi" }
func (Pi) DisplayName() string { return "Pi" }
func (Pi) Binary() string      { return "pi" }

func (Pi) Supports(kind registry.Kind) bool { return kind == registry.KindSkill }

func (Pi) InstallPath(d Dirs, kind registry.Kind, scope Scope, id string) (string, error) {
	if err := requireProject(d, scope); err != nil {
		return "", err
	}
	if kind != registry.KindSkill {
		return "", fmt.Errorf("pi does not support %q items", kind)
	}
	if scope == ScopeProject {
		return filepath.Join(d.ProjectDir, ".pi", "skills", id), nil
	}
	return filepath.Join(d.Home, ".pi", "agent", "skills", id), nil
}

func (Pi) ApplyProfile(d Dirs, p profile.Profile) (Launch, error) {
	l := Launch{Env: map[string]string{}}
	for k, v := range p.ExtraEnv {
		l.Env[k] = v
	}

	if p.Kind == profile.KindAnthropic && p.BaseURL == "" {
		l.Argv = []string{"pi", "--provider", "anthropic", "--model", p.Model}
		if p.APIKeyEnv != "" {
			l.EnvRefs = map[string]string{"ANTHROPIC_API_KEY": p.APIKeyEnv}
		}
		return l, nil
	}

	// Custom endpoint: merge a namespaced provider into models.json.
	providerID := p.ProviderID()
	baseURL := p.BaseURL
	if baseURL == "" && p.Kind == profile.KindOllama {
		baseURL = "http://localhost:11434/v1"
	}
	api := "openai-completions"
	if p.Kind == profile.KindAnthropic {
		api = "anthropic-messages"
	}
	apiKey := "ollama" // pi requires a non-empty key; local servers ignore it
	if p.APIKeyEnv != "" {
		apiKey = "$" + p.APIKeyEnv // pi resolves $VAR refs itself
	}
	models := []map[string]any{{"id": p.Model}}
	if p.SmallModel != "" {
		models = append(models, map[string]any{"id": p.SmallModel})
	}
	providerEntry := map[string]any{
		"baseUrl": baseURL,
		"api":     api,
		"apiKey":  apiKey,
		"models":  models,
	}

	configPath := filepath.Join(d.Home, ".pi", "agent", "models.json")
	l.Argv = []string{"pi", "--provider", providerID, "--model", p.Model}
	l.ConfigWrites = []ConfigWrite{{
		Path:     configPath,
		Describe: fmt.Sprintf("merge provider %q into models.json (only that key is replaced)", providerID),
		Apply: func(existing []byte) ([]byte, error) {
			return configedit.UpsertJSONKey(existing, []string{"providers", providerID}, providerEntry)
		},
	}}
	if p.APIKeyEnv != "" {
		l.EnvRefs = map[string]string{p.APIKeyEnv: p.APIKeyEnv}
	}
	return l, nil
}
