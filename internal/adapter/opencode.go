package adapter

import (
	"encoding/json"
	"fmt"
	"path/filepath"

	"github.com/evilbotnet/skills-marketplace/internal/profile"
	"github.com/evilbotnet/skills-marketplace/internal/registry"
)

// OpenCode integrates opencode. Profiles are applied entirely through the
// OPENCODE_CONFIG_CONTENT inline-config env var — zero file writes.
type OpenCode struct{}

func (OpenCode) ID() string          { return "opencode" }
func (OpenCode) DisplayName() string { return "OpenCode" }
func (OpenCode) Binary() string      { return "opencode" }

func (OpenCode) Supports(kind registry.Kind) bool {
	return kind == registry.KindSkill || kind == registry.KindAgent
}

func (OpenCode) InstallPath(d Dirs, kind registry.Kind, scope Scope, id string) (string, error) {
	if err := requireProject(d, scope); err != nil {
		return "", err
	}
	base := filepath.Join(d.XDGConfig, "opencode")
	if scope == ScopeProject {
		base = filepath.Join(d.ProjectDir, ".opencode")
	}
	switch kind {
	case registry.KindSkill:
		return filepath.Join(base, "skills", id), nil
	case registry.KindAgent:
		return filepath.Join(base, "agents", id+".md"), nil
	}
	return "", fmt.Errorf("opencode does not support %q items", kind)
}

func (OpenCode) ApplyProfile(d Dirs, p profile.Profile) (Launch, error) {
	cfg := map[string]any{}
	provider := map[string]any{}
	options := map[string]any{}

	apiKeyRef := ""
	if p.APIKeyEnv != "" {
		// opencode interpolates {env:VAR} itself, so the secret never
		// appears in the inline config.
		options["apiKey"] = "{env:" + p.APIKeyEnv + "}"
		apiKeyRef = p.APIKeyEnv
	}

	var providerID string
	switch p.Kind {
	case profile.KindAnthropic:
		providerID = "anthropic"
		if p.BaseURL != "" {
			options["baseURL"] = p.BaseURL
		}
	case profile.KindOpenAICompat, profile.KindOllama:
		providerID = p.ProviderID()
		baseURL := p.BaseURL
		if baseURL == "" && p.Kind == profile.KindOllama {
			baseURL = "http://localhost:11434/v1"
		}
		options["baseURL"] = baseURL
		provider["npm"] = "@ai-sdk/openai-compatible"
		models := map[string]any{p.Model: map[string]any{"name": p.Model}}
		if p.SmallModel != "" {
			models[p.SmallModel] = map[string]any{"name": p.SmallModel}
		}
		provider["models"] = models
		provider["name"] = "quiver profile " + p.Name
	}

	if len(options) > 0 {
		provider["options"] = options
	}
	cfg["model"] = providerID + "/" + p.Model
	if p.SmallModel != "" {
		cfg["small_model"] = providerID + "/" + p.SmallModel
	}
	if len(provider) > 0 {
		cfg["provider"] = map[string]any{providerID: provider}
	}

	raw, err := json.Marshal(cfg)
	if err != nil {
		return Launch{}, err
	}
	l := Launch{
		Argv: []string{"opencode"},
		Env:  map[string]string{"OPENCODE_CONFIG_CONTENT": string(raw)},
	}
	if apiKeyRef != "" {
		// passthrough ref: validates the variable exists at launch time
		l.EnvRefs = map[string]string{apiKeyRef: apiKeyRef}
	}
	for k, v := range p.ExtraEnv {
		l.Env[k] = v
	}
	return l, nil
}
