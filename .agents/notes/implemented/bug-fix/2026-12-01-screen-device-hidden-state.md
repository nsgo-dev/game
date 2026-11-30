# Agent Note: Keep application visibility separate from screen device filtering

Status: implemented

## Problem

`BuiltScreen.SetDeviceClass` wrote the result of each node's device-class filter directly into the widget's public `Hidden` field. This made unrestricted nodes visible after every device-class update and cleared an application's explicit hide on restricted nodes when they became eligible.

## Decision

`builtNodeRecord` stores the previous device-filter result independently from the widget's public `Hidden` state. `SetDeviceClass` only updates restricted records. Before changing a restricted record, it treats a public hidden value that was not supplied by the previous device filter as application state, then combines that state with the new filter result. Unrestricted widgets are never touched by device-class updates.

## Alternatives considered

- Add a new exported visibility field to every widget type: rejected because screen filtering is an internal concern and would expand the public widget API.
- Leave `Hidden` as the only state and infer application intent from each transition: rejected because an application-hidden widget and a device-hidden widget are indistinguishable while the device filter is hiding it.

## Consequences

Application code can continue assigning `Hidden` directly, while device-class changes preserve that state for unrestricted and restricted nodes. The record tracks one additional boolean per built node. An application change made while a restricted node is already device-hidden cannot be observed until the node becomes eligible, matching the existing direct-field API limitation.
