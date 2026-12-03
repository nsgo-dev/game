### Fixed

- `pkg/online/gameserver/loadtest`: `RunWith` counts every configured bot as connected, rejected or a dial error; a ramp-up timer that fires late on a loaded machine no longer ends the run before that bot dials, and a dial still pending when the window ends counts as a dial error (#3037).
