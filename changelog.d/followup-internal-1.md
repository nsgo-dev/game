### Fixed

- `game version`: run as a project's `go tool game`, it reports the pinned game module instead of the project's own version, and attaches the VCS revision and `+dirty` only to the module that was built from the checkout (#1561).
- `game doctor` reports a `go.mod` that does not declare the `nsgo` tool, as its documentation says (#1672).
- `game mcp install` registers the running game's `go tool nsgo mcp` server next to the editor's on a computer where the editor has not saved its settings (#1673).
- The `AGENTS.md` that `game new` writes links the published guides, `llms.txt` and schemas instead of directories a project does not have, and drops rules that apply only to this repository (#1673).
- Tutorial chapter 1 carries the complete `game.go` and `game_test.go` in Chinese too, identical to the chapter's example (#1674).
