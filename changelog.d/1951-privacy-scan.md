### Added

- CI: a `Secrets and private path scan` job runs `internal/repocheck`'s `TestNoPrivateFindings` over every tracked file and fails on credential files (`.env`, private keys, `.p12` and the like, `.DS_Store`), personal home directories (`/Users/<name>/`, `/home/<name>/`, `C:\Users\<name>\`) and credential formats (AWS, GitHub, Anthropic, OpenAI, Slack, Google and Stripe keys, private key blocks, long quoted values assigned to a secret or token), with every exception pinned to a path and value in `internal/repocheck/testdata/privacy-exemptions.yaml` with a reason (#1951).
