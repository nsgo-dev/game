### Added

- `online/accounts/identity`: OIDC and Sign in with Apple identity-token verification (RS256, ES256 and EdDSA against a cached JWKS, refusals wrapping `ErrInvalidToken`), plus redacted Steam and mini-program exchange adapters for the accounts service (#1652).
