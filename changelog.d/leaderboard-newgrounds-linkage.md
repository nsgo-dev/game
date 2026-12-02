### Fixed

- `game/pkg/online/leaderboard`: a game that uses leaderboards without `WithNewgrounds` no longer links the Newgrounds.io client and with it `net/http` and `crypto/tls`, which had added about 5 MB to `examples/starburst`'s WebAssembly and pushed it over the web startup budget (#2986).
