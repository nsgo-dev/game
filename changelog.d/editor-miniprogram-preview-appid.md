### Fixed

- `editor`: a WeChat or Douyin mini program upload takes its AppID from `miniprogram.appid` in `nsgo.yaml` instead of the keychain entry's display label, which fell back to "stored in system keychain" and failed the preflight, and was lost on restart; the AppID typed with the upload key is validated and saved to `nsgo.yaml`, the key stays in the system keychain, and `SetMiniProgramAppID` and `ValidateMiniProgramAppID` are new (#1931).

### Removed

- `editor`: `MiniProgramPreviewURL` and `EncodeMiniProgramPreviewQR`, which encoded a preview URL on a host that serves nothing; Review uploads now says the phone preview QR is not available until `nsgo publish` can produce the vendor tool's preview image (nsgo-dev/nsgo#2723) (#1931).
