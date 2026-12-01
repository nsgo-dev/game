# Agent Note: AI smart-object slots

Status: implemented

## Problem

Agents in a town or base need to find and take usable places in the world, such as a seat on a bench or a place at a workstation (#1726). Without a shared registry each game writes its own search and reservation code, two agents can end up on the same seat, a destroyed or disabled object leaves agents holding slots that no longer exist, and the occupancy is not part of the save.

## Decision

`pkg/ai` gains `SmartObjects`, a registry keyed by object ID. Each `SmartObject` has a position, an enabled flag and `SmartSlot`s with an ID, an offset, tags, a `Behavior` name and the holding agent's ID.

- Occupancy lives on the slot (`SmartSlot.Agent`), so `Snapshot` and `Restore` copy one structure and a restored registry cannot hold a claim for a slot that does not exist.
- `Register` copies the slots and their tags and sorts slots by ID, so the caller's slice is neither reordered nor written by later claims, and `Snapshot`/`Restore` deep-copy for the same reason.
- `FindInRadius(x, y, r, query)` scans the objects and sorts the result by object ID and then slot ID, so the same world gives the same answer in every run and on every peer, whatever the map's iteration order.
- `Claim(agent, object, slot)` takes the object and slot IDs separately and refuses an empty agent, a disabled object, an unknown slot or a held slot. `Use` lets a behavior check every step that its claim still stands; `Release` frees only a claim the caller holds.
- `Disable` frees every claim on the object, stores the disabled object first and then runs the `SetOnReleased` callback once per claim in slot order, so a callback that queries the registry sees the object gone. `Enable` brings it back with free slots.

The tests cover tag and radius filtering and ordering, exclusive claims and release by a non-holder, disable callbacks and their order, re-enabling, a snapshot round trip that is independent of the snapshot value afterwards, and `Register` not aliasing the caller's slots.

## Alternatives considered

### A separate claims map keyed by `"object/slot"`

Strongest argument: objects stay immutable after registration and claims are a small map that is cheap to snapshot. Rejected: the composite key breaks when an ID contains `/`, a restored claims map can name slots that no longer exist, and finding a slot by its composite key scanned every object.

### Reusing attack tokens or tactical reservations

Strongest argument: `pkg/ai` already arbitrates exclusive use. Rejected: tokens carry no position, tags or behavior name, and tactical reservations are points with a lifetime, not slots on an object that disable together.

## Consequences

Games can share deterministic slot discovery and save occupancy with the rest of their state. The spatial-hash index, hierarchical tag queries, timed leases, concurrency safety, `smart_object` scene component and editor slot handles, behavior-tree actions (`find_smart_object`, `claim_slot`, `use_slot`), 3D `pkg/ai/smart3d` variant, and `template/rpg2d` town benches landed in [Smart-object scene component, spatial index, BT actions, editor slots, and 3D registry](./2026-12-02-smart-object-scene-component.md).
