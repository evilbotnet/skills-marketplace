# Architecture

quiver is a single Go binary with a Bubble Tea TUI and matching scriptable
subcommands. Everything flows through four small contracts:

```
marketplace repo (git) ──sync──▶ cache ──index.yaml──▶ browse/detail (TUI)
                                              │
                                       adapter.Install ──▶ tool skill/agent dirs
                                              │                    + state.json lockfile
profiles.yaml ──▶ adapter.ApplyProfile ──▶ Launch{argv, env, envRefs, configWrites}
                                              │
                              launch: check binary → resolve secrets →
                              apply config writes (backup) → syscall.Exec
```

## Packages

| Package | Responsibility |
|---|---|
| `internal/registry` | marketplace schema, validation, index generation/check |
| `internal/market` | git clone/pull of marketplace repos into `~/.cache/quiver` (shells out to system git so SSH/credential helpers work) |
| `internal/profile` | profile schema + `profiles.yaml` store (secret env var NAMES only) |
| `internal/adapter` | per-tool integration: install paths, profile translation, shared install/uninstall |
| `internal/configedit` | managed TOML blocks + additive JSON merges (never disturbs user content) |
| `internal/state` | `state.json` lockfile: installs, tree hashes, drift detection (`doctor`) |
| `internal/launch` | secret resolution, config-write application with backups, exec handoff |
| `internal/tui` | Bubble Tea screens: browse, detail, install, profiles, launcher |
| `internal/app` | dir wiring (XDG), quiver's own `config.yaml` (marketplace list) |

## Design rules

1. **Artifacts are copied verbatim.** All four tools speak the Agent Skills
   standard; quiver never rewrites a SKILL.md.
2. **Ephemeral over persistent.** Claude Code and OpenCode launches make
   zero file writes. Codex/Pi writes are namespaced (`quiver_*` /
   `quiver-*`), additive, idempotent, previewed, and backed up.
3. **Secrets only flow at exec time.** `Launch.EnvRefs` maps target var →
   source var name; values are read from the parent environment at the last
   moment and never written to disk or shown in previews.
4. **Adapters never call `os.UserHomeDir`.** All base dirs arrive via
   `adapter.Dirs`, so every code path is testable in temp dirs
   (`QUIVER_CONFIG_DIR`/`QUIVER_CACHE_DIR` override quiver's own dirs).
5. **The TUI execs after exit.** A confirmed launch is returned to `main()`
   as `Model.Pending` and exec'd once Bubble Tea has restored the terminal.
