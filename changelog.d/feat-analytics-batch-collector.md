### Added

- `online/liveops`: add `NewBatchProviderWithOptions`, `BatchOptions`, `AttachLifecycle`, `OnBackground`, `OnForeground`, `InstallID`, `SessionID`, `Dropped` and `Close` for non-blocking offline-durable analytics delivery with bounded size/age caps, exponential backoff with jitter, automatic `install`/`session`/`seq`/`app_version`/`platform`/`locale` context, property scalar/PII validation and install ID rotation on consent revocation (#1646).
- `online/liveops/analytics`: add NSGo-free analytics wire schema (`Event`, `Record`, `AccountProfile`), property scalar and PII forbidden-key validation (`ValidateEvent`, `ForbiddenKeys`), versioned YAML event catalog (`Catalog`, `ParseCatalog`, `EncodeCatalog`) and collector config (`Config`, `ParseConfig`, `EncodeConfig`), daily UTC JSON Lines `FileSink`, `MemorySink`, session derivation (`DeriveSessions`, `DeriveSessionEvents`), HTTP collector `Service` (`POST /v1/events`, `POST /v1/properties`, server-side `Emit`, `UpdateProperties`) and gzipped `NewHTTPSink` (#1646).
- `online/liveops/analytics/pgstore`: add PostgreSQL `Sink` storing deduplicated events in `analytics_events` with `JSONB` properties and per-account custom properties with `first_seen`/`last_seen` in `analytics_profiles` (#1646).
- `cmd/analyticsd`: add standalone self-hosted analytics collector daemon (`init` and `serve`) supporting daily JSON Lines files (`-data`) and PostgreSQL (`-postgres` / `ANALYTICS_POSTGRES_DSN`) (#1646).

### Changed

- `online/liveops`: alias `Event` to `analytics.Event` and extend it with optional `Install`, `Session`, `Seq`, `AppVersion`, `Platform` and `Locale` context fields so client queues and the headless collector share one wire schema (#1646).
