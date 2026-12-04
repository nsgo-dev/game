### Added

- `online/liveops`: every ad show reaches the game as an `AdShow` with a fresh `ID` to use as the idempotency key of a server grant, is tracked as a consent-gated `ad_show` event through `AdsOptions.Analytics`, and `Portal.AdHost` shows `Ads`' rewarded ads and interstitials as Poki and CrazyGames breaks (#1739).

### Changed

- `online/liveops`: `Ads` suspends the game through the same `BreakHooks` composition as `Portal`, taking `Bridge`, `Actions` and `Hooks` in `AdsOptions`; replace `Pause: func(bool)`, `Mute: func(bool)` and `ResetInput` with `Hooks: liveops.BreakHooks{Pause, Resume, Mute, Unmute, ResetInput}` or pass the hostbridge `Bridge`, and change show callbacks from `func(liveops.AdResult)` to `func(liveops.AdShow)`, reading `s.Result`; `PortalHooks` and `PortalBridge` are renamed `BreakHooks` and `BreakBridge` (#1739).
