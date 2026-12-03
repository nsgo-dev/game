### Added

- `game/pkg/online/social`: `PartyService` over `online/realtime` supporting open and closed parties, join requests and approvals, friend invitations and block checks, deterministic oldest-member leader handover on leave or disconnect grace expiry, single-ticket matchmaking queueing (`Queue`, `CancelQueue`, `DeliverMatch` with seat reservations) cancelled on membership changes, rate-limited `SendData` relay, and cross-process routing over `realtime.Bus` (#1688).
- `game/pkg/online/realtime`: reserved party notification codes (`CodePartyInvite` through `CodePartyData`), `TypeParty` envelope, `RegisterHandler` / `AddStatusListener` hooks, `BusEvent.Payload`, and `client.Client.Request` / `Send` (#1688).
