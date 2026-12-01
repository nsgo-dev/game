### Added

- `gameserver` rooms gain a lobby: `CreateWith` with a name, a scrypt-hashed password and initial settings, `JoinPassword`, per-member ready flags with `AllReady`, host-only `SetSetting` that clears readiness and reports each changed member, `StartBy`, a deterministic `HostOldest`/`HostServer` host policy, `RoomInfo` name/host/ready/password/settings, `Find` filters and drained `LobbyEvents` (#1320).
