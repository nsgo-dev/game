### Added

- `online/liveops`: `MiniGameAdHost` shows WeChat and Douyin mini-game ads through a `MiniGameAdDriver`, registering each ad's close handler once, retrying a show after loading, and ignoring promises that settle after their show ended; `Ads.HideBanner` hides a banner shown by `ShowBanner` (#1739).
