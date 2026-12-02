# Agent Note: Player-hosted port mapping contract

Status: implemented

## Problem

Player-hosted servers need a common request and lease lifecycle before native
UPnP, NAT-PMP, and PCP providers can be added. Without one contract, games must
couple themselves to a gateway protocol or skip directly to a relay.

## Decision

`pkg/online/portmap` defines validated `Request`, `Provider`, and `Mapping`
interfaces plus explicit no-gateway, refusal, double-NAT, and unsupported errors.
A provider is installed through `SetProvider`, while the default provider fails
closed so callers can fall back to `RelayTransport`.

## Alternatives considered

- Coupling the API directly to UPnP was rejected because NAT-PMP and PCP are
  common on gateways where UPnP is disabled.
- Returning a nil mapping without an error was rejected because hosts need to
  distinguish a temporary gateway failure from a successful external address.

## Consequences

Games can adopt one lease lifecycle and fallback policy ahead of protocol
implementations. Native PCP, NAT-PMP, and UPnP IGD support plus background
renewal are now implemented in [online-portmap-1446](./2026-12-02-online-portmap-1446.md).
