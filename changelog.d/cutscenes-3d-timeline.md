### Added

- `game/cutscene`: timeline cutscenes in version 4+ 3D scenes, adding 3D camera actions (`shot`, `move`, `orbit`, `dolly` along `Path3D`, `useCamera`), top-level `blendOut` back to the gameplay camera via `scene3d.Camera.Lerp`, 3D actor `move3d` (line or `Path3D` with yaw) and `anim3d` `StateMachine`/`Graph` `state` crossfades, `TimelineTarget.Scene3D`, `TimelinePlayer.Camera3D` / `ActorPose3D`, `Player.Camera3D`, `cutscene.v2.json` schema updates, and 2D/3D validation in `game check` (`pkg/tooling/assetcheck`) (#1633).
