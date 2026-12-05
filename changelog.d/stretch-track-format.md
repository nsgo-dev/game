### Added

- `cutscene`: reserve the 3D `stretch` track format (`object`, `axis`, `volume`, `restLength`, clip `target`/`targetPos` and `bulge`) and validate it in `Parse`; `NewTimelinePlayer` refuses it and `game check` reports it until its pose solver lands (#3256).
