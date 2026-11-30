### Fixed

- `game/online/inspect`: `NewHandler` refuses every route when `Config.Authorize` is nil instead of allowing every request, serves the match, room, peer and runtime views as of each request instead of as of construction, and writes the runtime view's `heapBytes` and `numGC` keys as `gameserver.RuntimeInfo` does (#1699).
- `game/online/liveops`: `NewAds` passes each placement's `unitId` from `ads.yaml` to `AdHost.Show`, refusing an undeclared placement or one of another kind with `ErrAdPlacement`, and the `ads.yaml` schema is published at `https://game.nsgo.dev/schemas/ads.v1.json` and accepts the intervals `EncodeAds` writes, such as `1m30s` (#1739).
- `game/save`: `SaveAsync` reports a full storage to its callback as `ErrStorageFull`, as `Save` does (#1733).
- `game/online/netplay`: `ServerWorld.PeerBudget` reports the tick rate `SetPeerBudget` took instead of sometimes one less (#1716).
- `game/online/backend`: a before hook that returns a nil body keeps the request body instead of emptying it, and one that returns invalid JSON is answered with 500 without calling the RPC (#1694).
