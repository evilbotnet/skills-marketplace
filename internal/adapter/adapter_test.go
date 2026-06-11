package adapter

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/evilbotnet/skills-marketplace/internal/profile"
	"github.com/evilbotnet/skills-marketplace/internal/registry"
)

func testDirs(t *testing.T) Dirs {
	t.Helper()
	home := t.TempDir()
	return Dirs{
		Home:       home,
		XDGConfig:  filepath.Join(home, ".config"),
		ProjectDir: t.TempDir(),
	}
}

func TestInstallPaths(t *testing.T) {
	d := testDirs(t)
	cases := []struct {
		tool  string
		kind  registry.Kind
		scope Scope
		want  string // relative to the matching base dir
	}{
		{"claude", registry.KindSkill, ScopeGlobal, filepath.Join(d.Home, ".claude", "skills", "x")},
		{"claude", registry.KindSkill, ScopeProject, filepath.Join(d.ProjectDir, ".claude", "skills", "x")},
		{"claude", registry.KindAgent, ScopeGlobal, filepath.Join(d.Home, ".claude", "agents", "x.md")},
		{"claude", registry.KindPlugin, ScopeGlobal, filepath.Join(d.Home, ".claude", "plugins", "x")},
		{"opencode", registry.KindSkill, ScopeGlobal, filepath.Join(d.XDGConfig, "opencode", "skills", "x")},
		{"opencode", registry.KindSkill, ScopeProject, filepath.Join(d.ProjectDir, ".opencode", "skills", "x")},
		{"opencode", registry.KindAgent, ScopeGlobal, filepath.Join(d.XDGConfig, "opencode", "agents", "x.md")},
		{"codex", registry.KindSkill, ScopeGlobal, filepath.Join(d.Home, ".codex", "skills", "x")},
		{"codex", registry.KindSkill, ScopeProject, filepath.Join(d.ProjectDir, ".agents", "skills", "x")},
		{"pi", registry.KindSkill, ScopeGlobal, filepath.Join(d.Home, ".pi", "agent", "skills", "x")},
		{"pi", registry.KindSkill, ScopeProject, filepath.Join(d.ProjectDir, ".pi", "skills", "x")},
	}
	for _, tc := range cases {
		a, err := ByID(tc.tool)
		if err != nil {
			t.Fatal(err)
		}
		got, err := a.InstallPath(d, tc.kind, tc.scope, "x")
		if err != nil {
			t.Errorf("%s/%s/%s: %v", tc.tool, tc.kind, tc.scope, err)
			continue
		}
		if got != tc.want {
			t.Errorf("%s/%s/%s = %q, want %q", tc.tool, tc.kind, tc.scope, got, tc.want)
		}
	}
}

func TestInstallPathErrors(t *testing.T) {
	d := testDirs(t)
	noProject := Dirs{Home: d.Home, XDGConfig: d.XDGConfig}
	if _, err := (Claude{}).InstallPath(noProject, registry.KindSkill, ScopeProject, "x"); err == nil {
		t.Error("project scope without project dir should fail")
	}
	if _, err := (Claude{}).InstallPath(d, registry.KindPlugin, ScopeProject, "x"); err == nil {
		t.Error("claude project-scope plugin should fail")
	}
	if _, err := (Codex{}).InstallPath(d, registry.KindAgent, ScopeGlobal, "x"); err == nil {
		t.Error("codex agent install should fail")
	}
	if _, err := (Pi{}).InstallPath(d, registry.KindPlugin, ScopeGlobal, "x"); err == nil {
		t.Error("pi plugin install should fail")
	}
}

var litellmProfile = profile.Profile{
	Name:      "team-litellm",
	Kind:      profile.KindOpenAICompat,
	BaseURL:   "http://litellm.internal:4000/v1",
	Model:     "qwen3-coder",
	APIKeyEnv: "LITELLM_API_KEY",
}

func TestClaudeApplyProfile(t *testing.T) {
	d := testDirs(t)
	l, err := (Claude{}).ApplyProfile(d, litellmProfile)
	if err != nil {
		t.Fatal(err)
	}
	if len(l.ConfigWrites) != 0 {
		t.Error("claude must never write config files")
	}
	if l.Env["ANTHROPIC_BASE_URL"] != litellmProfile.BaseURL {
		t.Errorf("ANTHROPIC_BASE_URL = %q", l.Env["ANTHROPIC_BASE_URL"])
	}
	if l.EnvRefs["ANTHROPIC_API_KEY"] != "LITELLM_API_KEY" {
		t.Errorf("EnvRefs = %v", l.EnvRefs)
	}
	if strings.Join(l.Argv, " ") != "claude --model qwen3-coder" {
		t.Errorf("argv = %v", l.Argv)
	}

	// openai-compat without base_url is a configuration error for claude
	bad := litellmProfile
	bad.BaseURL = ""
	if _, err := (Claude{}).ApplyProfile(d, bad); err == nil {
		t.Error("openai-compat without base_url should fail for claude")
	}
}

func TestOpenCodeApplyProfile(t *testing.T) {
	d := testDirs(t)
	l, err := (OpenCode{}).ApplyProfile(d, litellmProfile)
	if err != nil {
		t.Fatal(err)
	}
	if len(l.ConfigWrites) != 0 {
		t.Error("opencode must never write config files")
	}
	cfg := l.Env["OPENCODE_CONFIG_CONTENT"]
	for _, want := range []string{
		`"model":"quiver-team-litellm/qwen3-coder"`,
		`"baseURL":"http://litellm.internal:4000/v1"`,
		`"apiKey":"{env:LITELLM_API_KEY}"`,
		`"npm":"@ai-sdk/openai-compatible"`,
	} {
		if !strings.Contains(cfg, want) {
			t.Errorf("OPENCODE_CONFIG_CONTENT missing %s in: %s", want, cfg)
		}
	}
	if strings.Contains(cfg, "sk-") {
		t.Error("config content must not contain a literal key")
	}
}

func TestCodexApplyProfile(t *testing.T) {
	d := testDirs(t)
	l, err := (Codex{}).ApplyProfile(d, litellmProfile)
	if err != nil {
		t.Fatal(err)
	}
	if len(l.ConfigWrites) != 1 {
		t.Fatalf("want exactly one config write, got %d", len(l.ConfigWrites))
	}
	w := l.ConfigWrites[0]
	if w.Path != filepath.Join(d.Home, ".codex", "config.toml") {
		t.Errorf("write path = %q", w.Path)
	}
	out, err := w.Apply([]byte("# user stuff\nmodel = \"gpt-4o\"\n"))
	if err != nil {
		t.Fatal(err)
	}
	got := string(out)
	if !strings.HasPrefix(got, "# user stuff\nmodel = \"gpt-4o\"\n") {
		t.Errorf("user config altered:\n%s", got)
	}
	for _, want := range []string{
		"[model_providers.quiver_team_litellm]",
		`env_key = "LITELLM_API_KEY"`,
		`[profiles."quiver-team-litellm"]`,
		`model_provider = "quiver_team_litellm"`,
	} {
		if !strings.Contains(got, want) {
			t.Errorf("config.toml missing %s in:\n%s", want, got)
		}
	}
	if strings.Join(l.Argv, " ") != "codex --profile quiver-team-litellm" {
		t.Errorf("argv = %v", l.Argv)
	}
	// anthropic profiles are unsupported
	if _, err := (Codex{}).ApplyProfile(d, profile.Profile{Name: "a", Kind: profile.KindAnthropic, Model: "claude"}); err == nil {
		t.Error("codex should reject anthropic profiles")
	}
}

func TestPiApplyProfile(t *testing.T) {
	d := testDirs(t)
	// built-in anthropic: pure flags
	l, err := (Pi{}).ApplyProfile(d, profile.Profile{Name: "ant", Kind: profile.KindAnthropic, Model: "claude-opus", APIKeyEnv: "MY_KEY"})
	if err != nil {
		t.Fatal(err)
	}
	if len(l.ConfigWrites) != 0 {
		t.Error("built-in provider should need no config writes")
	}
	if strings.Join(l.Argv, " ") != "pi --provider anthropic --model claude-opus" {
		t.Errorf("argv = %v", l.Argv)
	}
	if l.EnvRefs["ANTHROPIC_API_KEY"] != "MY_KEY" {
		t.Errorf("EnvRefs = %v", l.EnvRefs)
	}

	// custom endpoint: models.json merge
	l, err = (Pi{}).ApplyProfile(d, litellmProfile)
	if err != nil {
		t.Fatal(err)
	}
	if len(l.ConfigWrites) != 1 {
		t.Fatalf("want one config write, got %d", len(l.ConfigWrites))
	}
	out, err := l.ConfigWrites[0].Apply([]byte(`{"providers":{"existing":{"baseUrl":"http://keep"}}}`))
	if err != nil {
		t.Fatal(err)
	}
	got := string(out)
	for _, want := range []string{`"quiver-team-litellm"`, `"$LITELLM_API_KEY"`, `"openai-completions"`, `"http://keep"`} {
		if !strings.Contains(got, want) {
			t.Errorf("models.json missing %s in:\n%s", want, got)
		}
	}
	if strings.Join(l.Argv, " ") != "pi --provider quiver-team-litellm --model qwen3-coder" {
		t.Errorf("argv = %v", l.Argv)
	}
}

func TestOllamaDefaults(t *testing.T) {
	d := testDirs(t)
	p := profile.Profile{Name: "local", Kind: profile.KindOllama, Model: "qwen2.5-coder:7b"}
	for _, a := range []Adapter{OpenCode{}, Codex{}, Pi{}} {
		l, err := a.ApplyProfile(d, p)
		if err != nil {
			t.Fatalf("%s: %v", a.ID(), err)
		}
		blob := launchAsString(l)
		if !strings.Contains(blob, "http://localhost:11434/v1") {
			t.Errorf("%s: ollama default base URL not applied:\n%s", a.ID(), blob)
		}
	}
}

func launchAsString(l Launch) string {
	var b strings.Builder
	b.WriteString(strings.Join(l.Argv, " "))
	for k, v := range l.Env {
		b.WriteString("\n" + k + "=" + v)
	}
	for _, w := range l.ConfigWrites {
		out, err := w.Apply(nil)
		if err == nil {
			b.Write(out)
		}
	}
	return b.String()
}

func TestInstallAndUninstall(t *testing.T) {
	d := testDirs(t)
	market := t.TempDir()
	artifact := filepath.Join(market, "skills", "demo", "skill")
	if err := os.MkdirAll(artifact, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(artifact, "SKILL.md"), []byte("---\nname: demo\ndescription: d\n---\nbody\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	item := registry.IndexItem{
		ID: "demo", Kind: registry.KindSkill, Version: "1.0.0",
		Artifact: "skills/demo/skill",
	}
	rec, err := InstallScoped(Claude{}, d, item, market, "file://x", "abc", ScopeGlobal)
	if err != nil {
		t.Fatal(err)
	}
	installed := filepath.Join(d.Home, ".claude", "skills", "demo", "SKILL.md")
	if _, err := os.Stat(installed); err != nil {
		t.Fatalf("SKILL.md not installed: %v", err)
	}
	if rec.TreeHash == "" || rec.Tool != "claude" || rec.Scope != "global" {
		t.Errorf("bad record: %+v", rec)
	}

	// reinstall is idempotent (same hash)
	rec2, err := InstallScoped(Claude{}, d, item, market, "file://x", "abc", ScopeGlobal)
	if err != nil {
		t.Fatal(err)
	}
	if rec2.TreeHash != rec.TreeHash {
		t.Error("reinstall changed tree hash")
	}

	// modified content refuses uninstall without force
	if err := os.WriteFile(installed, []byte("user edited"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := Uninstall(rec, false); err == nil {
		t.Error("uninstall of modified content should fail without force")
	}
	if err := Uninstall(rec, true); err != nil {
		t.Errorf("forced uninstall failed: %v", err)
	}
	if _, err := os.Stat(filepath.Dir(installed)); !os.IsNotExist(err) {
		t.Error("install dir still present after forced uninstall")
	}
}

func TestInstallRejectsIncompatible(t *testing.T) {
	d := testDirs(t)
	item := registry.IndexItem{ID: "x", Kind: registry.KindSkill, Tools: []string{"claude"}, Artifact: "skills/x/skill"}
	if _, err := InstallScoped(Pi{}, d, item, t.TempDir(), "src", "c", ScopeGlobal); err == nil {
		t.Error("install should reject tool not in item's tools list")
	}
	agent := registry.IndexItem{ID: "y", Kind: registry.KindAgent, Artifact: "agents/y/agent.md"}
	if _, err := InstallScoped(Codex{}, d, agent, t.TempDir(), "src", "c", ScopeGlobal); err == nil {
		t.Error("install should reject unsupported kind")
	}
}
