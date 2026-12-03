# Agent Note: Mini game phone preview, upload IP check and rejected-key mark

Status: implemented

## Problem

#1931 asks for three actions that get a WeChat or Douyin mini game to a phone and to review without leaving the editor: a preview whose QR image a tester scans, an upload with a `major.minor.patch` version and a description of at most 200 characters, and checks that turn the two most common failures into something a person can act on: an address missing from the upload IP allowlist and a rejected upload key. [Mini program AppID from nsgo.yaml and no invented preview URL](../bug-fix/2026-11-30-miniprogram-appid-and-preview.md) removed the preview because nothing could produce the vendor's QR image, and left the description and the allowlist inputs open. The vendor tooling itself belongs to `nsgo publish` (nsgo-dev/nsgo#2723), which has not landed, so the editor side has to be built and tested against the `ReleaseUploader` seam alone.

## Decision

- `ReleaseUploadRequest` carries `MiniProgramAction` (`MiniProgramUpload`, the zero value, or `MiniProgramPreview`), `Description` and `PreviewQRPath`; `ReleaseUploadResult` carries `QRExpiresAt`. A preview and an IP check go through the same uploader as an upload, so a custom `Editor.ReleaseUploader` and the default `nsgo publish` one see one contract. The default uploader runs `nsgo publish miniprogram -target <target> -preview -qr=<png> <package>` or `... -version <v> [-description=<text>] <package>`, reads an `expires <RFC 3339>` line, and stops the tool after 180 seconds. This is the command shape the editor asks #2723 for.
- `PreviewMiniProgram` and `CheckMiniProgramUploadIP` are person-only background tasks, one at a time, and neither they nor a Review uploads run starts while the other drives the developer tool with the same key. An agent actor or a mutating agent gets `ErrMiniProgramPersonOnly`, whatever the permission profile, because both send the upload key to the vendor; they are not MCP tools. Their state lives in `buildReleaseState.miniPrograms`, keyed by destination, and is exported as `BuildReleaseSnapshot.MiniPrograms` / `MiniProgramStatus` with the QR pixels behind `MiniProgramPreviewImage`.
- The tool writes the QR image to a temporary name in the build output directory; the editor decodes it as a PNG and only then renames it to `<target>-preview.png`, so a failed or non-image preview never replaces the last good one and leaves no temporary file.
- The IP check previews a throwaway project of two files (`game.json`, `game.js`) in a new temporary directory and deletes it. The address comes from the vendor's `invalid ip: X` refusal (`ParseMiniProgramRefusedIP`); that refusal is the check's result, not an error, and an accepted preview sets `IPAllowed`. An upload or preview that fails the same way records the address too.
- A failure whose text matches a key-rejection fragment (`IsMiniProgramKeyRejection`: invalid signature, invalid private key and the Chinese equivalents) sets `KeyRejected`. Saving or deleting the key clears it, and so does a preview, IP check or upload that succeeds with the key. Saving or deleting also bumps a per-destination key generation, read before the key is read from the keychain, so a refusal of a key replaced while the tool ran does not mark the newer one. The mark is in memory only.
- Every message from a mini program tool, progress lines included, goes through `scrubMiniProgramText`: exact copies of the key and of each of its lines of 16 bytes or more, PEM blocks (also one cut off by the end of the text) and tokens ending in `.key`, `.pem` or `.p8` are replaced before the text reaches a row, a status, `lastErr`, the release log or a snapshot.
- The description is one line of at most 200 characters (runes, not bytes), checked by `SetReleaseUploadDescription`, `ValidateMiniProgramPreflight` and the argument builder. `SetReleaseUploadDescription` does not bump the screen revision, so the Review uploads row is not rebuilt under the caret while the person types.

## Alternatives considered

- **Wait for nsgo-dev/nsgo#2723 before any editor work**: keeps the command shape out of the editor until upstream decides it. Rejected because the parsing, the key mark, the redaction and the person-only rule are editor behavior that the issue's acceptance tests over a fake uploader, and they would otherwise land later in one larger change.
- **A separate `MiniProgramPreviewer` interface beside `ReleaseUploader`**: a narrower type for previews. Rejected because a custom uploader would then have to implement two seams that drive the same tool with the same credential, and the issue places previews on the existing seam.
- **Find the address with a public-IP lookup**: no vendor call and no key needed. Rejected, as the issue says, because behind a proxy it answers with an address the vendor never sees; only the vendor's refusal names the one to allowlist.
- **Persist the rejected-key mark, for example as a fingerprint in the keychain**: survives a restart. Not done: the mark is advice that the next upload re-establishes, and a second keychain entry per destination adds a secret-adjacent record for little gain.
- **Show the QR image from any earlier session found on disk**: the file is kept beside the package. Not shown, because its expiry is unknown after a restart and a stale code that scans to an error is worse than none.

## Consequences

- With the default uploader, preview, IP check and upload all fail until `nsgo publish miniprogram` exists; the error is the tool's own, scrubbed.
- The editor now depends on the `-preview`, `-qr=`, `-description=` flags and the `expires` line; #2723 has to implement them as written or the editor changes with it.
- A Review uploads row that is reopened loses a typed description, because rows are rebuilt from the presets each time the dialog opens.
- The key-rejection fragments are a list of known texts; a vendor message outside it fails the upload without the mark.

## Verification

`TestMiniProgramPreviewStoresTheVendorQR`, `TestMiniProgramUploadChecksVersionAndDescription`, `TestParseMiniProgramRefusedIP`, `TestMiniProgramIPCheckReportsTheRefusedAddress`, `TestMiniProgramKeyRejectionMarksTheKeyUntilANewerOne`, `TestMiniProgramKeySavedDuringATaskIsNotMarked`, `TestMiniProgramPreviewAndUploadArePersonOnly` and `TestMiniProgramKeyNeverLeaks` (the last through the default uploader and a fake `nsgo` that echoes a PEM key line by line and its key file path) in `pkg/editor`.
