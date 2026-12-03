// Package client is experimental: its API and documented formats may change in a minor release; see https://nsgo.games/docs/stability/.
//
// Package client is the game-side HTTP client for the self-hosted leaderboard service in pkg/online/leaderboard/selfhost. It covers the player API (Boards, Submit with optional subscore, metadata and server proof, Top, Around, Rank and Friends), attaches the player's account bearer token (compatible with liveops.Account.Token), and decodes structured service errors without importing pkg/online/leaderboard/selfhost.
//
// On native targets, DefaultTransport uses net/http (with redirects disabled so bearer tokens are never forwarded). On js/wasm, DefaultTransport uses the browser's fetch API through syscall/js and never imports net/http, keeping the Go HTTP and TLS stack out of web builds.
package client
