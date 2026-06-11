# Model Profiles

Profiles live in `~/.config/quiver/profiles.yaml` and describe a model +
inference endpoint once; quiver translates them per tool at launch.

```yaml
version: 1
profiles:
  - name: team-litellm
    kind: openai-compat        # anthropic | openai-compat | ollama
    base_url: http://litellm.internal:4000/v1
    model: qwen3-coder
    small_model: qwen3-4b      # optional: the tool's fast/background slot
    api_key_env: LITELLM_API_KEY
    extra_env:
      LITELLM_TEAM: ai-dev
  - name: anthropic-default
    kind: anthropic
    model: claude-sonnet-4-5
    api_key_env: ANTHROPIC_API_KEY
  - name: local
    kind: ollama               # base_url defaults to http://localhost:11434/v1
    model: qwen2.5-coder:7b
```

**Secrets are never stored.** `api_key_env` is the NAME of an environment
variable; the value is read from your shell at launch and passed straight
to the child process.

## How a profile reaches each tool

| Tool | Mechanism | Files touched |
|---|---|---|
| Claude Code | `ANTHROPIC_MODEL`, `ANTHROPIC_BASE_URL`, `ANTHROPIC_API_KEY`, `ANTHROPIC_SMALL_FAST_MODEL`, `CLAUDE_CODE_SUBAGENT_MODEL` + `--model` flag | none |
| OpenCode | inline config via `OPENCODE_CONFIG_CONTENT` (`{env:VAR}` key interpolation) | none |
| Codex CLI | managed block in `~/.codex/config.toml` (`[model_providers.quiver_*]` + `[profiles."quiver-*"]`), launched with `--profile quiver-<name>` | config.toml (additive) |
| Pi | built-in providers: pure `--provider/--model` flags; custom endpoints: namespaced provider merged into `~/.pi/agent/models.json` (`$VAR` key refs) | models.json (additive, custom endpoints only) |

Where a file write is unavoidable it is additive (only `quiver`-namespaced
keys/blocks), idempotent (relaunching changes nothing), shown to you before
applying, and the previous file is backed up to
`~/.config/quiver/backups/<timestamp>-<filename>`.

## Caveats per tool

- **Claude Code** with `openai-compat`/`ollama` profiles requires `base_url`
  pointing at an Anthropic-protocol endpoint (e.g. a LiteLLM proxy route).
  Quiver refuses the launch otherwise.
- **Codex** cannot talk to the Anthropic API; `anthropic` profiles are
  rejected. Use an OpenAI-compatible proxy.
- Preview any plan without launching: `quiver launch <tool> --profile <p> --print-env`.
