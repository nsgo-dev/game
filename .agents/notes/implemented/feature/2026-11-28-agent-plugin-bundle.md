# Agent Note: Agent plugin bundle, onboarding skill and connection-proving setup prompt

Status: implemented

## Problem

Connecting an agent to a game project took several host-specific manual steps (`bunx skills add` twice, `claude mcp add` for the running game, `go tool game mcp install` for the editor), Codex had no documented line at all, and nothing told the agent that writing a configuration file is not the same as being connected: an agent that ran `mcp install` reported success with the editor closed or `go tool game` missing from `go.mod`. Issue #1947, part of #1923.

## Decision

- **One plugin per host, rooted at the repository**: `.claude-plugin/plugin.json` plus `.claude-plugin/marketplace.json` (source `./`, so `/plugin marketplace add nsgo-dev/game` then `/plugin install nsgo-game@nsgo-dev` works), and `.codex-plugin/plugin.json` plus `.agents/plugins/marketplace.json` for Codex, following each host's documented manifest format; the repository defines no format of its own. Claude Code reads every skill under the plugin root's `skills/` by default, so its manifest lists no skills; Codex lists `./skills/`, names the onboarding skill in `extensions.com.openai.onboardingSkill`, sets `requires_local_executor` and reads its servers from `.codex-plugin/mcp.json`. Both bundle the same two stdio servers under the names the editor already uses: `nsgo-game-editor` (`go tool game mcp`, the entry `mcp install` writes) and `nsgo-game` (`go tool nsgo mcp`, `editor.DefaultAgentMCPServers`), so a project set up by the plugin and by `mcp install` ends with one entry per server, not two. Neither server sets a working directory, so both start in the project, where `go tool` resolves the project's pinned versions. The manifests carry no `version`: a hard-coded one would go stale on every release.
- **Onboarding skill** `skills/nsgo-game-onboarding/SKILL.md`: reuse what is installed and keep other servers, install only what is missing, prove the connection with the read-only `selection_get` on `nsgo-game-editor` (and report the editor as closed on its "no editor has the project open" answer), check `go tool game help` runs, then wait for the brief. `bunx skills add nsgo-dev/game` installs it beside `nsgo-game`.
- **`go tool game mcp prompt [-host claude|codex|other]`** in `internal/gamecli/mcp_prompt.go` prints the same five steps as a prompt to paste into an agent, with the install step worded for the host (plugin commands, then `mcp install` plus `claude mcp add` / `codex mcp add` for the running game; for `other`, the two server definitions and `bunx skills add`). An unknown host exits 2, `-h` prints the command's help, and `-host` outside `prompt` is refused rather than ignored.
- **Repository check** `internal/repocheck/plugin_test.go` (`TestAgentPluginManifests`) decodes every manifest with unknown fields refused, requires each path to start with `./` and exist, requires both plugins to name `nsgo-game`, both marketplaces to point at `./`, every `skills/*/SKILL.md` to have valid frontmatter, and both server sets to equal the editor's command and default servers and the entry `editormcp.Install` writes.

## Alternatives considered

- **Manual install documentation only**: keeps the per-host drift the issue describes and gives hosts nothing to install in one step.
- **A root `.mcp.json` shared by both plugins**: Claude Code would also load it for every contributor working in this repository, prompting to start `go tool game mcp` here; the Claude manifest inlines its servers and the Codex one points at a file under `.codex-plugin/`, and the repository check keeps the two equal.
- **The server names `editor` and `game`** (the first draft): they differ from the `nsgo-game-editor` entry `mcp install` writes, so a project set up both ways would run the editor proxy twice under two names.
- **Reporting success after writing `.mcp.json`**: rejected by the issue; the editor may be closed or the command unavailable, and only a real tool call shows the connection works.

## Consequences

- **Benefits**: one install step per host, one onboarding contract shared by the plugin skill and the printed prompt, and a check that fails when a manifest path, skill or server name drifts.
- **Costs**: the host manifest formats are external and still changing; the check verifies only the fields this repository relies on. The Codex install wording names no CLI command, because the plugin marketplace command differs across Codex versions.
- **Not done here**: the editor Connect dialog's Copy setup prompt button and its screenshot test, which #1947 also asks for, are left for a follow-up; the prompt text lives in `internal/gamecli` until that button needs it from `pkg/editor`.
