# Marketplace Specification (schema 1)

A quiver marketplace is a git repository with this layout:

```
registry.yaml                      # marketplace identity (required)
index.yaml                         # generated catalog (required, committed)
.claude-plugin/marketplace.json    # generated Claude Code interop (committed)
skills/<id>/marketplace.yaml       # one directory per item
skills/<id>/skill/                 # the artifact
agents/<id>/marketplace.yaml
agents/<id>/agent.md
plugins/<id>/marketplace.yaml
plugins/<id>/plugin/
```

## registry.yaml

```yaml
schema: 1
name: team-skills          # marketplace identifier
description: ...           # optional
owner: ...                 # optional
```

## marketplace.yaml (per item)

| Field | Required | Notes |
|---|---|---|
| `schema` | yes | must be `1` |
| `id` | yes | lowercase alphanumeric + hyphens, ≤64 chars, must equal the directory name |
| `kind` | yes | `skill` \| `agent` \| `plugin` |
| `version` | yes | semver (`1.2.0`); bump on every artifact change |
| `summary` | yes | one line, shown in the browse list |
| `description` | no | markdown, shown in the detail view |
| `usage` | no | markdown usage instructions |
| `examples` | no | list of `{prompt, note}` — copyable example prompts |
| `tools` | no | compatibility list (`claude`, `codex`, `opencode`, `pi`) or `[all]`; omitted = all |
| `tags` | no | free-form strings, searchable in the TUI |
| `maintainer` | no | who to ask about this item |

## Artifacts

- **skill** — `skill/` directory in the [Agent Skills standard](https://agentskills.io):
  must contain `SKILL.md` with `name` + `description` frontmatter. Installed
  verbatim; supported by all four tools.
- **agent** — `agent.md` with `name` + `description` frontmatter and the
  system prompt as body. Installed as `<agents-dir>/<id>.md` (Claude Code,
  OpenCode).
- **plugin** — `plugin/` directory containing a Claude Code plugin
  (`.claude-plugin/plugin.json` + skills/commands/hooks). Claude Code only.

## Channels

`channels/<id>.yaml` defines a curated, subscribable category:

```yaml
schema: 1
id: development            # must match the filename
description: Core development workflow.
items: [code-review, debug-root-cause]   # explicit members
include_tags: [quality]    # optional: union in all items with these tags
profile_hint: team-litellm # optional: suggested launcher profile (non-secret)
```

Membership = explicit `items` ∪ items matching `include_tags`, resolved at
`registry gen` time into `index.yaml` so subscribers never re-evaluate tag
rules. `registry check` fails CI when a channel references an unknown item.
Subscriptions install on merge — gate `channels/` edits with the same
review rigor as the skills themselves (CODEOWNERS recommended).

## Generated files

`quiver registry gen <dir>` regenerates `index.yaml` (the flattened catalog
the launcher downloads) and `.claude-plugin/marketplace.json` (so Claude
Code can consume `kind: plugin` items natively via
`claude plugin marketplace add <repo-url>`). Both are committed; CI should
run `quiver registry check <dir>` to reject stale indexes.

## Contributions via `quiver publish`

`quiver publish <id|path>` clones the marketplace, writes the skill into
`skills/<id>/skill/`, bumps the patch version (updates) or scaffolds
`marketplace.yaml` at `0.1.0` (new items), regenerates the index, and
pushes a `quiver/publish-<id>-<timestamp>` branch — opening a GitHub PR
when `gh` is available. Marketplace maintainers review and merge; the
`registry check` CI step rejects structurally invalid submissions
automatically. Review skill content carefully before merging: skills are
instructions to agents.
