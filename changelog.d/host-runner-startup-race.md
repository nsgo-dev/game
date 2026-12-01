### Fixed

- `online/gameserver`: defer room match startup until `Runner.Run` is ready, so the first host lifecycle tick cannot lose a match (#1318).
