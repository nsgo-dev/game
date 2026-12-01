// Package remoteconfig is experimental: its API and documented formats may change in a minor release; see https://nsgo.games/docs/stability/.
//
// Package remoteconfig provides the NSGo-free YAML format, Ed25519 signature
// signing and verification, deterministic A/B experiment bucketing evaluator,
// document diffing, and self-hosted HTTP evaluation service for signed remote
// configuration.
//
// Authoring and delivery share one versioned remoteconfig.yaml schema
// (version: 1, JSON Schema https://nsgo.games/schemas/remoteconfig.v1.json).
// Documents are signed with an Ed25519 key over their canonical unsigned YAML
// bytes so game clients pin the public key and refuse altered or rolled-back
// payloads even when delivered through a CDN.
//
// Evaluation is deterministic and architecture-independent:
//
//	bucket = uint64(SHA-256("nsgo-remoteconfig-bucket-v1\x00" || salt || "\x00" || subject)[0:8]) % 10000
//
// where subject is AccountID when present and InstallID otherwise. Flags
// resolve in a strict precedence order: active experiment variant override,
// first matching targeting rule override, then the key's declared default.
//
// Package remoteconfig imports no NSGo packages and can be linked into
// headless dedicated servers, backend daemons, and CLI tools. Game clients
// wrap it through liveops.RemoteConfig for ETag caching, offline fallback,
// Activate isolation, and consent-gated exposure reporting.
package remoteconfig
