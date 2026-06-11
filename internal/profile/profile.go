// Package profile defines named model/inference profiles. Profiles never
// store secret values — only the NAMES of environment variables that hold
// them, resolved at launch time.
package profile

import (
	"fmt"
	"regexp"
)

type Kind string

const (
	KindAnthropic    Kind = "anthropic"
	KindOpenAICompat Kind = "openai-compat"
	KindOllama       Kind = "ollama"
)

var Kinds = []Kind{KindAnthropic, KindOpenAICompat, KindOllama}

type Profile struct {
	Name       string            `yaml:"name"`
	Kind       Kind              `yaml:"kind"`
	BaseURL    string            `yaml:"base_url,omitempty"`
	Model      string            `yaml:"model"`
	SmallModel string            `yaml:"small_model,omitempty"`
	APIKeyEnv  string            `yaml:"api_key_env,omitempty"`
	ExtraEnv   map[string]string `yaml:"extra_env,omitempty"`
}

var namePattern = regexp.MustCompile(`^[a-z0-9]+(-[a-z0-9]+)*$`)
var envNamePattern = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]*$`)

func (p Profile) Validate() error {
	if !namePattern.MatchString(p.Name) {
		return fmt.Errorf("profile name %q must be lowercase-hyphenated", p.Name)
	}
	switch p.Kind {
	case KindAnthropic, KindOpenAICompat, KindOllama:
	default:
		return fmt.Errorf("profile %q: unknown kind %q", p.Name, p.Kind)
	}
	if p.Model == "" {
		return fmt.Errorf("profile %q: model is required", p.Name)
	}
	if p.Kind == KindOpenAICompat && p.BaseURL == "" {
		return fmt.Errorf("profile %q: base_url is required for openai-compat", p.Name)
	}
	if p.APIKeyEnv != "" && !envNamePattern.MatchString(p.APIKeyEnv) {
		return fmt.Errorf("profile %q: api_key_env %q is not a valid env var name (store the NAME of the variable, not the key itself)", p.Name, p.APIKeyEnv)
	}
	for k := range p.ExtraEnv {
		if !envNamePattern.MatchString(k) {
			return fmt.Errorf("profile %q: extra_env key %q is not a valid env var name", p.Name, k)
		}
	}
	return nil
}

// ProviderID is the namespaced identifier used when a profile must be
// written into a tool's config (codex model_providers, pi models.json).
func (p Profile) ProviderID() string {
	return "quiver-" + p.Name
}
