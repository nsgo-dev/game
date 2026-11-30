### Added

- `game/pkg/online/admin`: operator access for the self-hosted services. `operators.yaml` lists operators with built-in or custom roles of `service.action` permissions and argon2id password hashes, an operator may also need a TOTP code (RFC 6238, secrets in `operators.totp.yaml`), and an admin listener serves sign-in with an `HttpOnly`, `SameSite=Strict` session cookie per service, a lockout that concurrent attempts cannot outrun, TOTP codes accepted once across every service sharing the operators file, CSRF checks on state-changing requests, `admin` bearer tokens for tools and CI, `GET /admin/v1/whoami` and `GET /admin/v1/audit`, and audits every state-changing request and every refusal through `pkg/online/audit`, with the remote address, anonymous records throttled per address and operators' records never dropped. Services register operator routes on it with a required permission each (#2652).
- `accountsd`, `cloudsaved` and `leaderboardd`: an optional `admin:` block in each configuration runs the admin listener on its own address; without it no admin route exists. `accountsd admin-token` prints an operator bearer token, revocable per operator with `tokensNotBefore` (#2652).
- `game admin operator add|passwd|totp|revoke-tokens` edits an operators file and its TOTP secrets (#2652).
- `game/pkg/online/gameserver`: `Inspector.Authorizer` and `NewOperatorInspector` check `server.read` and `server.pprof` for the operators of an `admin.Server` (#2652).
- `game/pkg/online/audit`: `Read` reads records back with time, actor and action filters and a cursor, skipping and counting corrupt lines; `Writer.LogWait` waits for room in the queue instead of dropping a record (#2652).

### Security

- The account, cloud save and leaderboard service configurations refuse `admin` as a token audience, so no player can get a token an admin listener accepts (#2652).
