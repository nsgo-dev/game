### Added

- `pkg/online/leaderboard/selfhost/client`: added a game-side HTTP client for the self-hosted leaderboard service (`Boards`, `Submit` with subscore/metadata/proof, `Top`, `Around`, `Rank`, `Friends`, typed `APIError` and `Retry-After` decoding, bounded response reads, and strict path escaping) with a `net/http` transport on native targets and a browser `fetch` transport on `js/wasm` that never imports `net/http` (#2930).
- `pkg/online/leaderboard`: added catalog `version: 4` with optional `selfHost` board entries, `ProviderSelfHost`, and `WithSelfHost` to wire `leaderboard/selfhost/client` into `leaderboard.Service`; `version: 1` to `3` catalogs keep loading unchanged (#2930).
