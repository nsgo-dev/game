### Fixed

- `website`: the home page names the repository's latest release, read from its `vX.Y.Z` tags when the site is built, instead of a hard-coded `v0.1.0`, and publishing a release redeploys the site. The tag lookup uses a native filesystem path on Windows as well as Unix.
