### Added

- `template/coop2d`: the co-op template now plays over the network: `SessionServer` runs the room rules on a `gameserver.Host` with a match per room at the authoritative tick and a view per player, the lobby creates a room or joins one by code or invite link, `Session` saves and resumes the resume token after a reload and reconnects on its own, the server reports joins, rejoins, drops, departures and expired sessions, and the game's binary is its own dedicated server with `-serve` (#1959).
