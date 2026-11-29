### Fixed

- `game/online/portmap`: `SetProvider` and `Open` no longer race when a provider is installed while another goroutine opens a mapping (#2331).
