# Agent Note: Publisher signatures, review tiers and revocation for library entries

Status: implemented

## Problem

A library index pins each pack's bytes with `sha256`, which proves the fetched files match the entry but not who wrote the entry: a compromised index, or a malicious update merged into it, reaches every project that runs `game library install`. The library had no publisher identity, no visible review status and no way to withdraw a release once published. Plugin entries and mods from an index (#1286, #1287) widen the same hole, so the trust model has to be one that plugins and mods can reuse.

## Decision

Library index version 2 carries publisher signatures, review tiers and revocation lists, built on NSGo's `tsx/pkg` key model; version 1 still reads and writes back as version 1. Version 2 is one schema shared with the plugins list and pack metadata of #1286, which reached main first and was not yet released: `IndexMinVersion` stays the single lower bound, a version 1 index refuses both sets of fields, and `library.v2.json` describes both.

- **Keys.** A publisher has an offline Ed25519 root key and release keys the root certifies, as `tsx/pkg` signs NSGo packages. `game library keygen` writes `<id>.root.key`, `<id>.release.key` (both `ed25519-secret:<base64 seed>`, mode 0600, never overwritten) and `<id>.release.cert`, and prints the `publishers` entry; `-root` certifies a new release key with an existing root for rotation.
- **Documents.** The certificate (publisher, release key, validity), the entry signature (publisher, name, kind, version, digest, signing time) and the revocation list (publisher, sequence, issue time, release key IDs, pack digests) are `tsx/pkg.SignDocument` envelopes in the contexts `app:nsgo-game-library-certificate-v1`, `app:nsgo-game-library-entry-v1` and `app:nsgo-game-library-revocations-v1`, stored in the index as the base64 of the envelope's JSON, so the index stays text and no document passes for another or for an NSGo package.
- **Index fields.** `publishers[]` holds `id`, `root` (`ed25519:<base64>`) and an optional `revocations`; an entry may hold `publisher`, `certificate`, `signature` (all three or none, the publisher listed) and `review`. `ParseIndex` refuses these in version 1 and checks only their form; `Library.Verify` checks the cryptography. The revocation list sits on the publisher rather than in a top-level list, because each list is signed by one root and replaces only that publisher's previous list.
- **Verification.** `Library.Verify(name, state, requireSigned)` refuses a certificate the publisher's root did not sign, a signature that is not the certified key's or covers another entry or a time outside the certificate, a release key or digest the publisher's list names (`ErrRevoked`), and an unsigned entry when `requireSigned` is set (`ErrUnsigned`). `Library.VerifyInProject` reads `requireSigned` from `game.yaml` and keeps `.game/library-trust.yaml`, which records the newest list sequence seen per root key ID; an older list, or a missing list after one was seen, is `ErrStaleRevocations`. `game library install` and the editor's library panel call it before fetching; an unsigned pack installs with a warning unless `requireSigned: true`.
- **What the signature covers.** The entry signature covers the publisher, name, kind, version and digest, which decide what bytes install. It leaves out the display metadata (`description`, `tags`, `license`, `authors`, `homepage`, `icon`, `screenshots`) and the `plugins` list of #1286, so whoever controls the index can change those without breaking a signature. Signing them would make every metadata edit a re-signing with the release key and would change the signed body format for a field set that does not affect what installs; the docs state the boundary instead, and a later format version of the body can add them.
- **Revocations are per publisher.** `Library.RevokedDigest(publisher, digest)` reads only that publisher's list, as `Verify` does, so one publisher's list cannot mark another publisher's release revoked in `game library list`.
- **Review tiers.** `review` is `official`, `reviewed` or `community`. `Library.Review` honours it only when the library's location is `DefaultIndex`; every other index's entries show as `community`. `game library list` shows the tier and the verified publisher, and marks an installed pack whose digest a publisher revoked.
- **Signing and revoking.** `game library sign` signs named entries of a local index with a release key and its certificate, sets `version: 2`, and verifies the result before writing. `game library revoke` merges release key IDs and digests into the publisher's existing list, bumps the sequence and signs it with the root key, after checking the key is the publisher's root.

## Trust boundaries

- The publisher's root comes from the index itself. A signature therefore proves the entry was written by whoever holds the listed root, and revocations survive replays for a checkout that saw the newer list; it does not stop an attacker who controls the index from listing a fresh root for a new publisher ID. Pinning roots per project (trust on first install, recorded in `game.yaml`) is the follow-up that closes that gap.
- `.game/library-trust.yaml` is per checkout: projects do not commit `.game`, so a fresh clone starts with no memory of past lists, as `tsx/pkg.NewTrust` does without a state directory.
- An installed pack whose release key, rather than digest, was revoked is not marked by `list` once the index entry moved to another release, because `game.yaml` records the installed digest but not the key that signed it.

## Alternatives considered

1. **minisign or cosign signatures.** Both are established and have tooling for detached signatures. Rejected because either adds a dependency and a second key model beside the one NSGo already ships, and cosign's transparency-log flow needs network services a library index does not have. `tsx/pkg` already gives root and release keys, certificates bounded in time and sequence-numbered revocation lists, and its public `SignDocument`/`Signed.Open` API signs app documents in contexts of their own.
2. **`tsx/pkg.Certify`, `Revoke` and `Trust` directly.** They implement exactly the certificate and revocation semantics needed. Rejected because their verification is reachable only through `Trust.Verify` of NSGo's binary package format; a `Certificate` or `Revocations` cannot be checked against a root on its own through the public API, and re-implementing their internal signing frame would tie this repository to unexported details. Using `SignDocument` keeps the same keys and envelope with a documented verification path.
3. **Raw Ed25519 signatures over `sha256` alone.** Simplest to write. Rejected because a signature over the digest alone lets the same signed bytes be listed under another name or version, and it carries no certificate time window or domain separation.
4. **A top-level `revocations` map.** Matches the issue's first sketch. Rejected in favour of a field on each publisher, which keeps one list per root next to that root and needs no second key to join them.
5. **Replay state in `game.yaml`.** It would be committed and shared by a team. Rejected for now because `game.yaml` is authored by people and the sequence changes whenever any publisher revokes something; a program-written file under `.game` matches how other tool state is kept.

## Consequences

- Publishers can sign, rotate and revoke without new dependencies, and projects can opt into signed-only installs with one line in `game.yaml`.
- Version 2 indexes are larger: each signed entry carries two base64 envelopes of a few hundred bytes.
- `game library list` has two more columns, and installing an unsigned pack prints a warning on stderr; the shared library's packs stay unsigned until the official index is signed.
- Mods (`modding.Manager` with a host `Trust`), plugin entries (#1286) and the editor panel's tier display reuse `Library.Verify` and the same documents in later changes.
