// quiver is a cross-tool launcher for AI coding skills: browse a git-hosted
// marketplace, install skills/agents/plugins for Claude Code, Codex,
// OpenCode, or Pi, and launch the tool with a named model profile.
package main

import (
	"fmt"
	"os"
)

const usage = `quiver — AI skills marketplace launcher

usage:
  quiver                      open the TUI
  quiver market add <url>     register a marketplace repo
  quiver market list          list registered marketplaces
  quiver sync                 fetch marketplaces + apply subscriptions
  quiver list                 list available items across marketplaces
  quiver channels             list subscribable channels
  quiver subscribe <channel> --tool <tool> [--scope global|project]
                             [--auto all|updates|none]   (default: updates)
  quiver unsubscribe <channel> --tool <tool>
  quiver subscriptions        list subscriptions and sync state
  quiver install <id> --tool <tool> [--scope global|project] [--market <url>]
  quiver uninstall <id> --tool <tool> [--force]
  quiver profiles list
  quiver profiles add --name <n> --kind <anthropic|openai-compat|ollama> --model <m>
                      [--base-url <u>] [--small-model <m>] [--api-key-env <VAR>]
  quiver profiles remove <name>
  quiver launch <tool> --profile <name> [--print-env] [--yes]
  quiver doctor               check installed items for drift
  quiver publish <id|path> [--summary "..."] [--market <url>]
                              propose a new or locally-improved skill
                              upstream as a branch/PR on the marketplace
  quiver registry gen <dir>   regenerate index.yaml + marketplace.json
  quiver registry check <dir> verify generated files are current

tools: claude, opencode, codex, pi
`

func main() {
	if err := run(os.Args[1:]); err != nil {
		fmt.Fprintln(os.Stderr, "quiver:", err)
		os.Exit(1)
	}
}

func run(args []string) error {
	if len(args) == 0 {
		return runTUI()
	}
	switch args[0] {
	case "help", "-h", "--help":
		fmt.Print(usage)
		return nil
	case "registry":
		return cmdRegistry(args[1:])
	case "market":
		return cmdMarket(args[1:])
	case "sync":
		return cmdSync(args[1:])
	case "channels":
		return cmdChannels(args[1:])
	case "subscribe":
		return cmdSubscribe(args[1:])
	case "unsubscribe":
		return cmdUnsubscribe(args[1:])
	case "subscriptions":
		return cmdSubscriptions(args[1:])
	case "list":
		return cmdList(args[1:])
	case "install":
		return cmdInstall(args[1:])
	case "uninstall":
		return cmdUninstall(args[1:])
	case "profiles":
		return cmdProfiles(args[1:])
	case "launch":
		return cmdLaunch(args[1:])
	case "doctor":
		return cmdDoctor(args[1:])
	case "publish":
		return cmdPublish(args[1:])
	default:
		return fmt.Errorf("unknown command %q (see `quiver help`)", args[0])
	}
}
