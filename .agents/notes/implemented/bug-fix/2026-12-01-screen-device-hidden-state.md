# Agent Note: Keep application visibility separate from screen device filtering

Status: implemented

## Problem

`BuiltScreen.SetDeviceClass` wrote the result of each node's device-class filter directly into the widget's public `Hidden` field. This made unrestricted nodes visible after every device-class update and cleared an application's explicit hide on restricted nodes when they became eligible. A direct write made while a restricted node was filtered out was indistinguishable from the filter itself, so it could not be retained.

## Decision

`builtNodeRecord` stores the device-filter result and application visibility independently. `SetDeviceClass` only updates restricted records. When a restricted record is currently device-visible, it snapshots the widget's public `Hidden` value as application state, then combines that state with the new filter result. `BuiltScreen.SetHidden` writes the application state directly, so the value is retained while the node is filtered out. Unrestricted widgets are never touched by device-class updates.

## Alternatives considered

- Add a new exported visibility field to every widget type: rejected because screen filtering is an internal concern and would expand the public widget API.
- Leave `Hidden` as the only state and infer application intent from each transition: rejected because an application-hidden widget and a device-hidden widget are indistinguishable while the device filter is hiding it.

## Consequences

Application code can continue assigning `Hidden` directly while a restricted node matches the current class. Each restricted record tracks one boolean for each visibility source. Code that changes visibility while a restricted node is filtered out uses `SetHidden`, which preserves the setting for the next matching class.
