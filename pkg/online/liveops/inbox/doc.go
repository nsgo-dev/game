// Package inbox is experimental: its API and documented formats may change in a minor release; see https://nsgo.games/docs/stability/.
//
// Package inbox provides server-side live operations primitives sharing economy.RecordStore and economy.Service:
//   - News (news.yaml): versioned announcement posts with localization keys or inline per-language text, optional image asset, audience filters (platform, minimum app version, locale) and schedule windows reusing pkg/online/liveops/schedule, served as JSON with strong ETag caching.
//   - Player inbox: per-account messages with optional economy-grant attachments and expiry, lazy broadcast messages targeting all accounts or a segment (one stored record per broadcast until a player reads or claims it), and atomic idempotent Claim(account, messageID) applying attachments through economy with messageID as the idempotency key.
//   - Redeemable gift and promo codes (codes.yaml): versioned campaign definitions (shared and unique single-use campaigns with start/end windows, total and per-account limits), Crockford Base32 unique code generation with a GF(32) check digit, per-account and per-IP rate-limited Redeem returning typed errors (ErrCodeUnknown, ErrCodeUsed, ErrCodeExpired, ErrCodeLimit, ErrCodeDisabled, ErrCodeRateLimited), and atomic economy grants using the code as the idempotency key.
//   - Admin routes and admin.Registry commands (inbox-send, codes-disable) for authenticated, audited live operations.
package inbox
