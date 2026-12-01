### Fixed

- `game/pkg/online/liveops`: `BatchProvider.OnBackground` called while an earlier upload is still in flight no longer drops its flush; the events queued after that upload are sent as soon as it completes.
