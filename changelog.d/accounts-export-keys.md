### Fixed

- `online/accounts`: `GET /v1/me/export` writes lowercase keys (`id`, `email`, `created`, `provider`, `subject`) like the rest of the HTTP API instead of Go field names, and an account without identities exports an empty list rather than `null`.
