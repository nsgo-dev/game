### Fixed

- `pkg/editor`: a `miniprogram` export preset's row in Review uploads defaults to the WeChat or Douyin destination its targets name (WeChat when it lists none) instead of itch.io, so the AppID and preview lines appear without `SetReleaseUploadDestination`, and the mini program upload preflight refuses a version that is not `major.minor.patch` (#1931).
