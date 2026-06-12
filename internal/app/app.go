// Package app wires the launcher's own environment: config/cache dirs,
// the marketplace list, and the adapter Dirs passed to every operation.
package app

import (
	"fmt"
	"os"
	"path/filepath"

	"gopkg.in/yaml.v3"

	"github.com/evilbotnet/skills-marketplace/internal/adapter"
	"github.com/evilbotnet/skills-marketplace/internal/market"
	"github.com/evilbotnet/skills-marketplace/internal/profile"
	"github.com/evilbotnet/skills-marketplace/internal/state"
)

// Env is the resolved runtime environment for one quiver invocation.
type Env struct {
	ConfigDir string // ~/.config/quiver (override: QUIVER_CONFIG_DIR)
	CacheDir  string // ~/.cache/quiver  (override: QUIVER_CACHE_DIR)
	BackupDir string // <ConfigDir>/backups
	Dirs      adapter.Dirs
	Profiles  profile.Store
	State     state.Store
	Market    market.Client
}

// xdgConfigHome follows the XDG convention on every platform because all
// four supported tools do (opencode reads ~/.config/opencode even on macOS).
func xdgConfigHome(home string) string {
	if v := os.Getenv("XDG_CONFIG_HOME"); v != "" {
		return v
	}
	return filepath.Join(home, ".config")
}

func xdgCacheHome(home string) string {
	if v := os.Getenv("XDG_CACHE_HOME"); v != "" {
		return v
	}
	return filepath.Join(home, ".cache")
}

func New() (Env, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return Env{}, err
	}
	xdg := xdgConfigHome(home)

	configDir := os.Getenv("QUIVER_CONFIG_DIR")
	if configDir == "" {
		configDir = filepath.Join(xdg, "quiver")
	}
	cacheDir := os.Getenv("QUIVER_CACHE_DIR")
	if cacheDir == "" {
		cacheDir = filepath.Join(xdgCacheHome(home), "quiver")
	}
	cwd, err := os.Getwd()
	if err != nil {
		cwd = ""
	}
	return Env{
		ConfigDir: configDir,
		CacheDir:  cacheDir,
		BackupDir: filepath.Join(configDir, "backups"),
		Dirs:      adapter.Dirs{Home: home, XDGConfig: xdg, ProjectDir: cwd},
		Profiles:  profile.Store{Dir: configDir},
		State:     state.Store{Dir: configDir},
		Market:    market.Client{CacheDir: filepath.Join(cacheDir, "marketplaces")},
	}, nil
}

// Subscription pins a channel of a marketplace to a tool: on sync/launch,
// updates to member items are applied and new members are offered.
type Subscription struct {
	Marketplace string `yaml:"marketplace"`
	Channel     string `yaml:"channel"`
	Tool        string `yaml:"tool"`
	Scope       string `yaml:"scope"` // global | project
	Auto        string `yaml:"auto"`  // all | updates | none
}

// Key identifies a subscription for cursor storage.
func (s Subscription) Key() string {
	return s.Marketplace + "|" + s.Channel + "|" + s.Tool
}

// Config is quiver's own config.yaml: marketplace repos and subscriptions.
type Config struct {
	Marketplaces  []string       `yaml:"marketplaces"`
	Subscriptions []Subscription `yaml:"subscriptions,omitempty"`
}

func (e Env) configPath() string { return filepath.Join(e.ConfigDir, "config.yaml") }

func (e Env) LoadConfig() (Config, error) {
	var c Config
	data, err := os.ReadFile(e.configPath())
	if os.IsNotExist(err) {
		return c, nil
	}
	if err != nil {
		return c, err
	}
	if err := yaml.Unmarshal(data, &c); err != nil {
		return c, fmt.Errorf("parsing %s: %w", e.configPath(), err)
	}
	return c, nil
}

func (e Env) SaveConfig(c Config) error {
	if err := os.MkdirAll(e.ConfigDir, 0o755); err != nil {
		return err
	}
	data, err := yaml.Marshal(c)
	if err != nil {
		return err
	}
	return os.WriteFile(e.configPath(), data, 0o644)
}

// AddMarketplace registers a marketplace URL if not already present.
func (e Env) AddMarketplace(url string) error {
	c, err := e.LoadConfig()
	if err != nil {
		return err
	}
	for _, m := range c.Marketplaces {
		if m == url {
			return nil
		}
	}
	c.Marketplaces = append(c.Marketplaces, url)
	return e.SaveConfig(c)
}

// Subscribe adds a subscription, replacing any existing one with the same
// marketplace/channel/tool triple.
func (e Env) Subscribe(s Subscription) error {
	switch s.Auto {
	case "all", "updates", "none":
	default:
		return fmt.Errorf("invalid auto policy %q (all|updates|none)", s.Auto)
	}
	if s.Scope != "global" && s.Scope != "project" {
		return fmt.Errorf("invalid scope %q (global|project)", s.Scope)
	}
	c, err := e.LoadConfig()
	if err != nil {
		return err
	}
	out := c.Subscriptions[:0]
	for _, existing := range c.Subscriptions {
		if existing.Key() != s.Key() {
			out = append(out, existing)
		}
	}
	c.Subscriptions = append(out, s)
	return e.SaveConfig(c)
}

// Unsubscribe removes a subscription; installed items stay installed.
func (e Env) Unsubscribe(channel, tool string) error {
	c, err := e.LoadConfig()
	if err != nil {
		return err
	}
	out := c.Subscriptions[:0]
	found := false
	for _, s := range c.Subscriptions {
		if s.Channel == channel && s.Tool == tool {
			found = true
			continue
		}
		out = append(out, s)
	}
	if !found {
		return fmt.Errorf("no subscription to %q for %s", channel, tool)
	}
	c.Subscriptions = out
	return e.SaveConfig(c)
}
