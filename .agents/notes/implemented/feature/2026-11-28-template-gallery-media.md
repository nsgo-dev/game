# Agent Note: Template gallery media metadata

Status: implemented

## Problem

Template cards on the editor Start Screen and the website showcase had no field for a cover image or a hover clip, so the media that #1962 plans to capture from each template's deterministic run had nowhere to be declared or shown. Once `template.yaml` (#1955) could name a `cover`, nothing checked that file, nothing carried it to the Start Screen (whose `Cover` was a URI the editor resolved against its working directory, so a template's relative path never drew), and the store capture plan (#1933) would capture a blank frame or a frame after the run had ended without complaint.

## Decision

- **Declaration**: a template declares its cover with `cover` in `template.yaml`, a slash-separated path to a `.png` inside the template's directory; `templatemeta.Validate` refuses any other path. `templatemeta.ReadCover(m, files)` reads it from the template's files and checks it with `storecapture.CheckGalleryPNG` and `templatemeta.CoverSize(m)`: 720x1280 for a `portrait` template, 1280x720 for `landscape` and `any`, and not blank (every pixel one color).
- **Start Screen**: `internal/gamecli.loadProjectTemplate` calls `ReadCover` beside the manifest and stores the bytes in `projectTemplate.cover`; a declared cover that is missing, blank or of the wrong size sets `manifestErr`, so `game new -list` and the Start Screen leave that template out and report it as they do a broken manifest, and `TestTemplateManifests` fails for a shipped one. `editor.ProjectTemplate.Cover` is the cover's PNG bytes (`[]byte`), drawn as `core.ImageSource{Data: ...}` over the card's 56 pt swatch (absolutely positioned, `core.Cover`); a nil cover keeps the swatch.
- **Website**: `ShowcaseEntry` has optional `cover` and `preview` fields. A card with a `cover` shows a lazy-loaded 16:9 image; a `preview` is a muted `<video preload="none">` that the card plays on `mouseenter` and focus and pauses on `mouseleave` and blur, so the clip is fetched only when a reader reaches the card.
- **Capture rules**: a cover is captured with the store capture plan, not a second capture path. The shot named `storecapture.GalleryShot` (`gallery`) is held to the gallery rules: `Plan.Validate` requires exactly one size, `GalleryLandscape` (1280x720) or `GalleryPortrait` (720x1280), and `Render` and `Check` refuse its image when it is blank. For every shot, `Render` refuses a `frame` or `time` after its recording's `TotalSteps` ("frame N is after the recording R ends at step M"), and a `StepFunc` that returns an error wrapping `storecapture.ErrRunEnded` fails the shot with "the run ended at step N, before frame M", so a game's own end of run (a game over) is caught as well as the recording's.

## Alternatives considered

- **A shared placeholder cover** for every template and showcase entry was tried first and dropped: the same picture on every card tells the reader nothing, the website-relative path it used (`gallery/templates/cover.svg`) does not resolve in the editor, and a placeholder would hide which templates still lack a real cover. The same placeholder came back once more in #2531 and was removed again for these reasons.
- **An editor-side `Preview` field** was dropped, because the Start Screen has no clip playback and an unread field would only suggest one.
- **Keeping `ProjectTemplate.Cover` a URI** and passing a `file:` URI into the embedded template: rejected, the templates are embedded in the `game` binary and have no file on disk; bytes from the embedded `fs.FS` draw everywhere, including the web build, and the break is one field.
- **Embedding screenshots in the editor package**: rejected, it grows the editor binary and bypasses the capture plan; the cover lives with its template, which `game new` already embeds.
- **Refusing blank frames for every shot**: rejected, minimal scenes and test fixtures are legitimately one color (the same reason placeholder detection does not treat solid images as placeholders in [store capture plans](2026-11-28-store-capture-plan.md)), and a store screenshot's content is the author's choice; only the gallery cover has to show gameplay.
- **A `gallery: true` flag on a shot** instead of the reserved name: rejected for now, #1962 asks for "a `gallery` shot", a name says the same without a format change, and at most one gallery shot per plan follows from shot names being unique.

## Consequences

- Benefits: a template's cover is checked where it is declared, before any card shows it; one bad cover hides only its own template; a blank or out-of-run capture fails with the frame and step instead of shipping a wrong picture.
- Costs: `ProjectTemplate.Cover` changed from a URI string to PNG bytes (recorded under `changelog.d`). `templatemeta` imports `storecapture` for the shared gallery sizes and blank check.
- Still open in #1962: no template ships a capture plan or a cover yet. Templates draw through their own Go code rather than `.scene.yaml`, so each needs a `WithCapture`/`WithStepFunc` hook, and the test that reproduces its cover must not ship into the projects `game new` writes (a user's edited game would fail it) while the template's `go.mod.tmpl` pins a released `game`; the CI drift job (`gametest.CompareGolden` against the committed cover), the `preview` frame range and the clip pinned by SHA-256 in the manifest, and the website showcase reading covers from the manifests wait on that.
