### Added

- `backend` (`pkg/online/backend`): one embeddable `http.Handler` that mounts the online services' handlers under their prefixes (`Mount`) and serves compiled game RPCs at `POST /v1/rpc/{name}` (`RPC`) for a `Caller` from the application's authentication function; a `StatusError` chooses an RPC's 4xx or 5xx status, any other error answers 500 without its text, and duplicate or invalid mounts and RPC names are refused (part of #1694).
