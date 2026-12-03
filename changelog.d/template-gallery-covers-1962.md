### Added

- `game/pkg/tooling/storecapture`: a shot named `gallery` captures a template's gallery cover and is held to the gallery rules: one size of 1280x720, or 720x1280 for a portrait template, and a frame that is not blank (`GalleryShot`, `GalleryLandscape`, `GalleryPortrait`, `CheckGalleryPNG`); a `StepFunc` returns `ErrRunEnded` when the game's run is over, which fails a shot whose frame comes later (#1962).
- `game/pkg/tooling/templatemeta`: `ReadCover` and `CoverSize` read and check the gallery cover a `template.yaml` declares, and `cover` must name a `.png` inside the template (#1962).

### Changed

- `game/pkg/tooling/storecapture`: a shot whose `frame` or `time` comes after its input recording's last step fails with the step the recording ends at, instead of capturing a frame nobody played to (#1962).
- `game/pkg/editor`: `ProjectTemplate.Cover` is the cover's PNG bytes instead of a URI, so the Start Screen draws the cover `game editor` reads from each template's manifest; a template whose declared cover is missing, blank or of the wrong size is left out of `game new -list` and the Start Screen and reported, as one with a broken manifest is. Code that set a URI reads the file and sets its bytes (#1962).
