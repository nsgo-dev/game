### Fixed

- `pkg/tooling/playtest`: the report summary lists each declared baseline as MET or MISSED and fails its result line when one is missed, and the idle baseline's note says how many idle runs reached the outcome in time (#1958).
- Templates: the cards2d, platformer2d, puzzle2d, rpg2d and shmup2d `playtest.yaml` files remain canonical against their published game-module pin. Baseline declarations stay in the runner contract and will be added to templates after a released game module carries that schema. Template lifecycle handling uses APIs available in the published pin, while `game new`'s platformer2d copy carries the scene-marker runtime (#1958).
