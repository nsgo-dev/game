### Fixed

- `game new`: a command built from a checkout, such as `go run ./cmd/game new`, makes the new project require the game layer on `main` instead of the latest release, which could be older than the checkout's templates and fail to build against the NSGo version they require (#2609).
