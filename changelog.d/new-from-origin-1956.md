### Added

- `game new -from <dir>`: start a project from a copy of another game project, such as an example, a game of your own or a template pack, with the new module path in `go.mod` and its imports, local `replace` directives dropped, the new `name` and `id` in `game.yaml` and `nsgo.yaml`, and machine-local files (`.git`, `.nsgo`, `.env*`, `go.work`, `dist`, signing keys and keystores) left out; `-from` and `-template` are mutually exclusive (`internal/gamecli`, #1956).
- `game new` records where a project came from in `game.yaml`'s `origin` (`pkg/project`): `kind: template` with the template's module and name, or `example`, `pack` or `directory` with the source's module path, never the machine-specific path it was copied from (#1956).
