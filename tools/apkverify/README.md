# apkverify

Verifies Android APK Signature Scheme v2 signatures in release CI using only the Go standard library (no Android SDK `apksigner` required).

```sh
go run ./tools/apkverify path/to/cave-run-0.1.0-android-arm64.apk
```

By default `apkverify` verifies the APK Signing Block (`APK Sig Block 42`), the cryptographic signature over `signedData`, the chunked 1 MiB content digest over the entire APK, and refuses any APK signed with a generated `Android Debug` certificate. Pass `-allow-debug` for pull-request dry runs when release signing secrets are absent, and `-expected-sha256 <hex>` to pin a specific release certificate fingerprint.
