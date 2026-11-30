### Fixed

- `game/pkg/tags` and `game/pkg/online/liveops`: `tags.Parse` and `liveops.ParseAds` report every refused file as a `*loaderr.Error` with its line, field and a fix, both formats have an entry on the File Formats page, and `tags.Encode` writes two-space indented YAML like every other format.
