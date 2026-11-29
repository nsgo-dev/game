package gamecli

import (
	"fmt"
	"strings"
)

// mcpPromptHosts lists the agents `game mcp prompt -host` accepts, in the order its usage error names them.
var mcpPromptHosts = []string{"claude", "codex", "other"}

// mcpSetupPrompt returns the setup prompt `game mcp prompt` prints for host (claude, codex or other; empty means other): reuse what is installed and keep other MCP servers, install only what is missing, prove the editor connection with a read-only tool call, check `go tool game` resolves, then wait for the person's brief. skills/nsgo-game-onboarding/SKILL.md gives the agent the same steps.
func mcpSetupPrompt(host string) (string, error) {
	if host == "" {
		host = "other"
	}
	var install string
	switch host {
	case "claude":
		install = "If the nsgo-game plugin is not installed, install it with `/plugin marketplace add nsgo-dev/game` and `/plugin install nsgo-game@nsgo-dev`. Without plugins, run `go tool game mcp install` in the project, which writes the `nsgo-game-editor` server into `.mcp.json`, and add the running game's server with `claude mcp add nsgo-game -- go tool nsgo mcp` if `.mcp.json` does not list `nsgo-game`."
	case "codex":
		install = "If the nsgo-game plugin is not installed, add the `nsgo-dev/game` repository as a plugin marketplace and install `nsgo-game` from it. Without plugins, run `go tool game mcp install` in the project, which writes the `nsgo-game-editor` server into `.codex/config.toml`, and add the running game's server with `codex mcp add nsgo-game -- go tool nsgo mcp` if that file does not list `nsgo-game`."
	case "other":
		install = "Configure two stdio MCP servers that start in the project directory, `nsgo-game-editor` running `go tool game mcp` (the editor) and `nsgo-game` running `go tool nsgo mcp` (the running game), and install the skills with `bunx skills add nsgo-dev/game` and `bunx skills add nsgo-dev/nsgo`."
	default:
		return "", usagef("unknown host %q (expected %s)", host, strings.Join(mcpPromptHosts, ", "))
	}
	return fmt.Sprintf(`Set up this NSGo game project for agent work:

1. Check what is already installed: the nsgo-game skill, the nsgo-game-editor MCP server and the nsgo-game MCP server. Reuse what is there and keep every other MCP server and setting unchanged.
2. Install only what is missing. %s
3. Prove the connection: call the read-only selection_get tool on the nsgo-game-editor server. A configuration file alone does not prove a connection. If the call says no editor has the project open, tell me to open it with `+"`go tool game editor .`"+` and do not report the editor as connected.
4. Check that `+"`go tool game`"+` resolves in this project (`+"`go tool game help`"+`). If it does not, add it with `+"`go get -tool github.com/nsgo-dev/game/cmd/game@latest`"+`.
5. Then ask me for the game brief, and change nothing before I give it.
`, install), nil
}
