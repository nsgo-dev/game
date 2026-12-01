# Agent Note: App Store JWS verifier trust decisions and notification contract

Status: implemented

## Problem

`liveops.Purchases` passes StoreKit 2's JWS (`Transaction.Signed`) to `PurchasesOptions.Verify`, and [purchase account tokens and offers](../../implemented/feature/2026-11-29-purchases-client.md) added `accounts.AppAccountToken` and `Purchases.BuyOffer`, but no server-side package verified App Store JWS chains, decoded App Store Server Notifications V2 (refunds, renewals and expirations arriving while the app is closed), or signed promotional offers with an In-App Purchase key (#1642). Hand-rolled server checks commonly omit Apple's root pin, trust `x5c[2]` from the attacker-controlled header, skip Apple's extension OIDs, or forget to reject Sandbox and Xcode tokens in production.

## Decision

`pkg/online/storeverify` is an NSGo-free pure-Go server package (`AppStore`) with explicit trust boundaries:

- **Pinned Apple Root CA - G3, never `x5c[2]`**: The public Apple Root CA - G3 certificate (SHA-256 `63:34:3a:bf:...e9:17:9`) is embedded directly in `roots.go` (avoiding standalone `.pem` files flagged by `internal/repocheck`'s privacy filename rules) and exposed through `DefaultRoots()` (returning a `.Clone()` so callers cannot mutate shared state) and `AppleRootCAG3()`. `AppStore.Roots` overrides it for tests. `verifyChain` requires `len(x5c) == 3`, passes only `x5c[1]` in `x509.VerifyOptions.Intermediates`, passes `AppStore.Roots` (or `DefaultRoots()`) in `Roots`, and never adds `x5c[2]` to the root pool. It also confirms that a verified chain traverses `leaf -> intermediate -> trusted root` (length 3) so a decoy intermediate cannot mask a direct root-signed leaf.
- **Strict Apple OIDs and ES256**: `verifyChain` requires Apple's receipt/JWS signing OID (`1.2.840.113635.100.6.11.1`) on the leaf and Apple's WWDR intermediate OID (`1.2.840.113635.100.6.2.1`) on the intermediate, an ECDSA P-256 leaf public key, `alg == "ES256"`, and a raw 64-byte `R || S` JWS signature (rejecting `alg: "none"`, `RS256` and DER signatures). `KeyUsages` is set to `x509.ExtKeyUsageAny` because Go's default `ExtKeyUsageServerAuth` rejects Apple's non-TLS receipt signing leaves.
- **Offline verification at `signedDate`**: Certificate validity is evaluated at the payload's `signedDate` (falling back to `AppStore.Now()` / `time.Now()` when absent) so historical transactions (such as restored non-consumables whose original signing leaf has rotated) still verify after the leaf's validity window ends. No outbound OCSP/CRL calls are performed during verification.
- **Fail-closed environments and Xcode opt-in**: An empty `AppStore.Environments` accepts only `EnvProduction`. Xcode StoreKit Testing emits keyless JWS tokens (`{"alg":"ES256","kid":"Apple_Xcode_Key"}`, no `x5c`); skipping `x5c` is allowed only when `len(x5c) == 0`, the payload declares `environment == "Xcode"`, AND `EnvXcode` is explicitly listed in `AppStore.Environments`. Even when `EnvXcode` is listed alongside `EnvSandbox` or `EnvProduction`, any Sandbox or Production payload still requires a full `x5c` chain. Production notifications additionally require a non-zero `AppStore.AppAppleID` matching the payload.
- **Nested JWS verification and HTTP retry contract**: `VerifyNotification` verifies the outer `signedPayload` JWS and independently verifies nested `signedTransactionInfo` and `signedRenewalInfo` JWS payloads, ensuring inner environments match the outer notification. `NotificationHandler` accepts only `POST` (`405` otherwise), caps bodies at 1 MiB (`413`), rejects malformed JSON or failed verification with `400` without invoking the game callback, returns `200 OK` only when the callback returns `nil` (stopping Apple's retries), and returns `500 Internal Server Error` when the verifier is misconfigured, the callback is nil, or the callback returns an error (triggering Apple's 1/12/24/48/72h Production retry schedule). Callbacks must deduplicate on `Notification.NotificationUUID`.
- **Promotional offer signing**: `ParseOfferKey` parses PKCS#8 (`.p8`) or SEC 1 P-256 keys, and `SignPromotionalOffer` signs Apple's 7-field `U+2063`-delimited payload with ES256 ASN.1 DER and a fresh lowercase UUID v4 nonce, rejecting `\u2063` separator injection and non-UUID non-empty `appAccountToken` values. `storeverify.PromotionalOffer` mirrors `core.PromotionalOffer`'s JSON fields without importing NSGo.

## Alternatives considered

### Online OCSP revocation checks on every verification

Strongest argument: catches a compromised Apple leaf certificate before it expires. Rejected: adds network latency, a runtime external dependency and flaky failure modes to synchronous purchase verification, and Apple's own `app-store-server-library` treats `enableOnlineChecks` as optional; offline verification against pinned Apple Root CA - G3 with OID checks covers the threat model with zero network I/O and can be extended with an opt-in OCSP hook later without breaking the API.

### Accepting `EnvSandbox` when `AppStore.Environments` is empty

Strongest argument: convenient during local development when testing against TestFlight or sandbox accounts. Rejected: matches the same fail-closed principle as [wechatpay](../feature/2026-11-28-wechat-mini-payments.md) — a zero-value default must never let free Sandbox or forged Xcode transactions grant goods in production.

### Importing `core.PromotionalOffer` directly in `storeverify`

Strongest argument: avoids defining a second `PromotionalOffer` struct. Rejected: `pkg/online/storeverify` must stay NSGo-free so headless game backends do not link windowing/platform packages (`internal/repocheck/headless_deps_test.go`). Matching JSON tags let the client decode directly into `core.PromotionalOffer`.

## Consequences

- Game servers get a single pure-Go, zero-dependency verifier for StoreKit 2 transactions, Server Notifications V2 and promotional offer signing, enforced NSGo-free by `internal/repocheck/headless_deps_test.go`.
- Offline verification means certificate revocation via OCSP is not checked automatically, and servers must never enable `EnvXcode` in production.
- Tests cover recorded Sandbox, Xcode, `REFUND`, `DID_RENEW` and `EXPIRED` JWS fixtures in `pkg/online/storeverify/testdata/`, all chain/OID/root/algorithm/tampering failures, HTTP retry status codes, and independent ASN.1 DER signature checks for promotional offers.
