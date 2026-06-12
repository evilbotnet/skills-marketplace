package subscription

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/evilbotnet/skills-marketplace/internal/adapter"
	"github.com/evilbotnet/skills-marketplace/internal/app"
	"github.com/evilbotnet/skills-marketplace/internal/market"
	"github.com/evilbotnet/skills-marketplace/internal/profile"
	"github.com/evilbotnet/skills-marketplace/internal/registry"
	"github.com/evilbotnet/skills-marketplace/internal/state"
)

// fixtureEnv builds an isolated Env plus a marketplace tree with one
// channel containing two skills.
func fixtureEnv(t *testing.T) (app.Env, market.Marketplace, string) {
	t.Helper()
	home := t.TempDir()
	configDir := filepath.Join(home, ".config", "quiver")
	env := app.Env{
		ConfigDir: configDir,
		BackupDir: filepath.Join(configDir, "backups"),
		Dirs:      adapter.Dirs{Home: home, XDGConfig: filepath.Join(home, ".config"), ProjectDir: t.TempDir()},
		Profiles:  profile.Store{Dir: configDir},
		State:     state.Store{Dir: configDir},
	}

	mktDir := t.TempDir()
	write := func(rel, content string) {
		p := filepath.Join(mktDir, rel)
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write("registry.yaml", "schema: 1\nname: fixture\n")
	for _, id := range []string{"one", "two"} {
		write("skills/"+id+"/marketplace.yaml",
			"schema: 1\nid: "+id+"\nkind: skill\nversion: 1.0.0\nsummary: Skill "+id+".\n")
		write("skills/"+id+"/skill/SKILL.md",
			"---\nname: "+id+"\ndescription: d\n---\nbody\n")
	}
	write("channels/kit.yaml", "schema: 1\nid: kit\ndescription: The kit.\nitems: [one, two]\n")
	if err := registry.Generate(mktDir); err != nil {
		t.Fatal(err)
	}
	mkt := market.Marketplace{URL: "file://fixture", RepoDir: mktDir, Dir: mktDir, Commit: "c1"}
	return env, mkt, mktDir
}

func sub(auto string) app.Subscription {
	return app.Subscription{
		Marketplace: "file://fixture", Channel: "kit",
		Tool: "claude", Scope: "global", Auto: auto,
	}
}

func TestBuildOffersNewItemsOnce(t *testing.T) {
	env, mkt, _ := fixtureEnv(t)
	s := sub("updates")

	plan, err := Build(env, s, mkt)
	if err != nil {
		t.Fatal(err)
	}
	if len(plan.New) != 2 || len(plan.Updates) != 0 {
		t.Fatalf("plan = new:%d updates:%d, want 2/0", len(plan.New), len(plan.Updates))
	}

	// skip-all path: everything marked seen, never offered again
	if err := MarkSeen(env, plan); err != nil {
		t.Fatal(err)
	}
	plan2, err := Build(env, s, mkt)
	if err != nil {
		t.Fatal(err)
	}
	if len(plan2.New) != 0 {
		t.Errorf("seen items re-offered: %v", plan2.New)
	}
}

func TestApplyPolicies(t *testing.T) {
	env, mkt, _ := fixtureEnv(t)

	// auto=none installs nothing
	plan, _ := Build(env, sub("none"), mkt)
	done, err := Apply(env, plan)
	if err != nil || len(done) != 0 {
		t.Fatalf("auto=none installed %d items (err %v)", len(done), err)
	}

	// auto=all installs the new members immediately
	plan, _ = Build(env, sub("all"), mkt)
	done, err = Apply(env, plan)
	if err != nil || len(done) != 2 {
		t.Fatalf("auto=all installed %d items (err %v)", len(done), err)
	}
	if _, err := os.Stat(filepath.Join(env.Dirs.Home, ".claude", "skills", "one", "SKILL.md")); err != nil {
		t.Error("skill one not installed")
	}
}

func TestUpdateFlowIsDriftSafe(t *testing.T) {
	env, mkt, mktDir := fixtureEnv(t)
	s := sub("updates")

	// install both via digest-accept
	plan, _ := Build(env, s, mkt)
	if err := InstallNew(env, plan, plan.New); err != nil {
		t.Fatal(err)
	}

	// bump "one" upstream; locally modify "two"
	metaPath := filepath.Join(mktDir, "skills", "one", "marketplace.yaml")
	if err := os.WriteFile(metaPath, []byte("schema: 1\nid: one\nkind: skill\nversion: 1.1.0\nsummary: Skill one.\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(mktDir, "skills", "one", "skill", "SKILL.md"),
		[]byte("---\nname: one\ndescription: d\n---\nbody v2\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(mktDir, "skills", "two", "marketplace.yaml"),
		[]byte("schema: 1\nid: two\nkind: skill\nversion: 1.1.0\nsummary: Skill two.\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := registry.Generate(mktDir); err != nil {
		t.Fatal(err)
	}
	installedTwo := filepath.Join(env.Dirs.Home, ".claude", "skills", "two", "SKILL.md")
	if err := os.WriteFile(installedTwo, []byte("user hacked on this"), 0o644); err != nil {
		t.Fatal(err)
	}

	plan, err := Build(env, s, mkt)
	if err != nil {
		t.Fatal(err)
	}
	if len(plan.Updates) != 1 || plan.Updates[0].ID != "one" {
		t.Fatalf("updates = %v, want [one]", plan.Updates)
	}
	if len(plan.Drifted) != 1 || plan.Drifted[0].ID != "two" {
		t.Fatalf("drifted = %v, want [two]", plan.Drifted)
	}

	done, err := Apply(env, plan)
	if err != nil || len(done) != 1 {
		t.Fatalf("apply: %v / %v", done, err)
	}
	// "one" updated, "two" untouched
	data, _ := os.ReadFile(filepath.Join(env.Dirs.Home, ".claude", "skills", "one", "SKILL.md"))
	if string(data) != "---\nname: one\ndescription: d\n---\nbody v2\n" {
		t.Errorf("one not updated: %q", data)
	}
	data, _ = os.ReadFile(installedTwo)
	if string(data) != "user hacked on this" {
		t.Errorf("locally modified two was clobbered: %q", data)
	}
}

func TestDueRespectsTTL(t *testing.T) {
	env, mkt, _ := fixtureEnv(t)
	s := sub("updates")
	if !Due(env, s, 0) {
		t.Error("never-synced subscription should be due")
	}
	plan, _ := Build(env, s, mkt)
	if err := MarkSeen(env, plan); err != nil {
		t.Fatal(err)
	}
	if Due(env, s, 1e18) { // effectively infinite TTL
		t.Error("just-synced subscription should not be due")
	}
	if !Due(env, s, 0) {
		t.Error("zero TTL should always be due")
	}
}
