// Package migrate is experimental: its API and documented formats may change in a minor release; see https://nsgo.games/docs/stability/.
//
// Package migrate upgrades the text files of a game project to the current versions of their formats, as `game migrate` does after an engine upgrade: a Registry holds each format's upgrade steps, Registry.Migrate upgrades one file and Registry.Plan walks a project and upgrades every file a format matches.
//
// A step is a pure function on the decoded YAML document that turns one version of a format into the next; the registry sets the version field after each step and writes the result through the format's own parser and encoder, so a migrated file is in the canonical form an editor save would write. A file already at its target version is left as it is, which makes a second run change nothing. Release builds never link this package: files are upgraded once, in the repository, rather than on every load.
package migrate
