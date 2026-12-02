### Added

- `online/backend`: add `NewWithOptions` and `Options` supporting `AllowedOrigins` CORS (preflight and response headers) for composed RPC routes and bounded per-client-address rate limiting (`RateLimit`, independent `GuestCreateRateLimit`, `GuestCreatePaths`, `TrustedProxies`, `MaxRateLimitBuckets`, and `Now`) answering `429 Too Many Requests` with `Retry-After` (#2929).
