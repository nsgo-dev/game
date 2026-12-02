// Package remote is experimental: its API and documented formats may change in a minor release; see https://nsgo.games/docs/stability/.
//
// Package remote provides optional network-backed asset delivery for
// pkg/assets: loose content-hashed assets described by remote.yaml with a
// quota-bounded LRU cache, and downloadable content (DLC) ZIP packs with
// signed, rollback-protected catalogs, HTTP Range resume, and Ed25519
// verification.
//
// Games that load only bundled or local assets through pkg/assets do not import
// this package and therefore never link net/http or crypto/tls.
package remote
