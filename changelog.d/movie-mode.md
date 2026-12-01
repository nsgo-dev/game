### Added

- `game/pkg/tooling/gamedebug`: fixed-rate deterministic movie mode (`RecordMovie`, `StartMovie`, `DevMovieOptions`, `MovieManifest`) writing `frame-000001.png`, optional offline `audio.wav`, and canonical `movie.yaml` through `os.Root`, independent of real time (#1438).
- `game dev`: `-movie`, `-movie-fps` (with `-fps <n>` alias when paired with `-movie`), `-frames`, and `-replay` flags configuring movie mode via environment variables (#1438).
- `game/mcp` and `game/editor`: `game_movie_start` / `game_movie_stop` MCP tools and the Play bar **Movie** recording action (local and remote) backed by `gamedebug.StartMovie` (#1438).
