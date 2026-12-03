# CC0 Adventurers

<!-- Generated from the models by tools/clipinventory. DO NOT EDIT. -->

Regenerate from the repository root with `go run ./tools/clipinventory -out library/packs/cc0-adventurers/README.md library/packs/cc0-adventurers/knight.gltf library/packs/cc0-adventurers/mage.gltf`.

CC0-1.0 rigged low-poly character models (`knight.gltf` and `mage.gltf`) sharing a 12-bone humanoid skeleton (`Hips`, `Spine`, `Chest`, `Head`, `LeftUpperArm`, `LeftLowerArm`, `RightUpperArm`, `RightLowerArm`, `LeftUpperLeg`, `LeftLowerLeg`, `RightUpperLeg`, `RightLowerLeg`) and the twelve adventurer clips below. Each model includes an import sidecar (`*.gltf.import.yaml`) with per-clip loop settings and CC0-1.0 credits, and `adventurer.animgraph.yaml` wires all twelve clips into a locomotion state machine with Spine-masked one-shot attacks.

## Inspecting and installing

```sh
go tool game library install cc0-adventurers
go tool game check .
go tool game credits
```

## knight

| Metric | Count |
| --- | ---: |
| Meshes | 1 |
| Skins | 1 |
| Bones | 12 |
| Triangles | 300 |

| Clip | Duration (s) |
| --- | ---: |
| `Attack` | 0.600 |
| `AttackHeavy` | 0.950 |
| `Block` | 1.000 |
| `Death` | 1.200 |
| `Defeat` | 1.500 |
| `Dodge` | 0.550 |
| `Hit` | 0.400 |
| `Idle` | 1.600 |
| `Jump` | 0.750 |
| `Run` | 0.500 |
| `Victory` | 1.400 |
| `Walk` | 0.800 |

## mage

| Metric | Count |
| --- | ---: |
| Meshes | 1 |
| Skins | 1 |
| Bones | 12 |
| Triangles | 228 |

| Clip | Duration (s) |
| --- | ---: |
| `Attack` | 0.600 |
| `AttackHeavy` | 0.950 |
| `Block` | 1.000 |
| `Death` | 1.200 |
| `Defeat` | 1.500 |
| `Dodge` | 0.550 |
| `Hit` | 0.400 |
| `Idle` | 1.600 |
| `Jump` | 0.750 |
| `Run` | 0.500 |
| `Victory` | 1.400 |
| `Walk` | 0.800 |

