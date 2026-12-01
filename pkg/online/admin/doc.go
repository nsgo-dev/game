// Package admin is experimental: its API and documented formats may change in a minor release; see https://nsgo.games/docs/stability/.
//
// It is the operator foundation of the self-hosted services: who the operators are, what each may do, how they sign in, and an audit record of every call that changes something.
//
// Operators are listed in operators.yaml (Operators), each with a role and an argon2id password hash, never a plaintext password. A role is a list of permission patterns, "service.action" strings such as "accounts.suspend"; the built-in roles viewer, support, moderator, operator and owner cover the common cases and the file may add its own. An operator with totp: required also signs in with a code from an authenticator app (RFC 6238); its shared secret lives in a separate file, operators.totp.yaml (TOTPSecrets), which stays out of version control.
//
// A Server is the handler of a service's admin listener, a port of its own that is never the player-facing one. It serves sign-in (POST /admin/v1/session, which sets an HttpOnly, SameSite=Strict session cookie), sign-out, GET /admin/v1/whoami and GET /admin/v1/audit, and the routes a service registers with Handle, each behind one permission. A command-line tool or CI job authenticates with a bearer token for AdminAudience instead, signed by the account service's key. A state-changing request on a session must come from an allowed origin and carry the session's CSRF token in the X-CSRF-Token header. Every such request, refused or not, writes an audit.Record naming the operator.
//
// Authorizer and Require let other handlers, such as gameserver.Inspector, use the same operators and permissions. Registry holds named operator commands with help text and required permissions; CommandHandler (or Options.Commands on a Server) exposes them over GET /admin/v1/commands and POST /admin/v1/run with per-command permission checks and audit records, and pkg/tooling/gamedebug's console reuses Registry locally.
//
// The package does not depend on NSGo, so a dedicated server or a service daemon links it without the platform layer.
package admin
