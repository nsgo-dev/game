### Added

- Run a Chromium smoke test against the real `accountsd`, `cloudsaved`, and `leaderboardd` daemons on distinct `*.admin.localhost` origins to verify CSP enforcement, cross-origin `SameSite=Strict` cookies, CORS preflight (`X-CSRF-Token`, `X-Admin-Reason`), non-Latin-1 reason headers, accounts and cloudsave audit readbacks, and browser/daemon process cleanup (#2680).
