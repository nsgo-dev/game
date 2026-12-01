### Fixed

- `template/coop2d`: report unsorted room players from the test goroutine so the room reader no longer calls `Fatalf` concurrently (#2800).
