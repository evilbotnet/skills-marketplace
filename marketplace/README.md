# Team Skills Marketplace

This directory is a **quiver marketplace**: a git-hosted catalog of AI skills,
agents, and plugins that team members browse and install with the `quiver`
launcher, regardless of which coding TUI they use (Claude Code, Codex CLI,
Pi, or OpenCode).

It doubles as the **template** for your real marketplace repo — fork or copy
this tree, replace the examples, and point `quiver` at the repo URL.

## Layout

```
registry.yaml                      # marketplace identity
index.yaml                         # GENERATED — run `quiver registry gen .`
.claude-plugin/marketplace.json    # GENERATED — native Claude Code interop
skills/<id>/marketplace.yaml       # item metadata (summary, usage, examples)
skills/<id>/skill/SKILL.md         # the artifact, Agent Skills standard, copied verbatim
agents/<id>/marketplace.yaml
agents/<id>/agent.md               # canonical agent definition
plugins/<id>/marketplace.yaml
plugins/<id>/plugin/               # a Claude Code plugin directory
```

## Authoring an item

1. Create `skills/<id>/` where `<id>` is lowercase-hyphenated (max 64 chars).
2. Put the skill itself in `skills/<id>/skill/SKILL.md` — frontmatter needs
   `name` and `description`. Keep it tool-agnostic; all four supported TUIs
   read the same format.
3. Write `marketplace.yaml` next to it: `summary` (one line for the browse
   list), `usage` (markdown shown in the detail view), `examples` (prompts
   users can copy), `tools` (compatibility list, or omit for all).
4. Run `quiver registry gen .` and commit the regenerated `index.yaml`.
   CI runs `quiver registry check .` to catch stale indexes.

## Claude Code native interop

`.claude-plugin/marketplace.json` is generated from the same metadata, so
Claude Code users can also consume plugins here without quiver:

```
claude plugin marketplace add <this-repo-url>
```
