# Agent Note: UDP congestion-control boundary

Status: implemented

## Problem

The netplay package documents reliable relay retransmission and inbox limits, while native UDP intentionally supports only unreliable datagrams. The distinction was easy to miss when planning congestion-control work.

## Decision

Document the current boundary explicitly. Native UDP transports reject reliable ordered channels. RelayTransport provides end-to-end reliability over UDP and bounds reliable queues through inbox limits. Native UDP pacing, piggybacked acknowledgements and congestion control remain a separate protocol change.

## Alternatives considered

Claiming the existing inbox limits were congestion control would misrepresent wire behavior. Adding a partial sender rate limiter without the shared reliable endpoint from #1440 would create inconsistent semantics across UDP and relays.

## Consequences

Users can select a transport with an accurate understanding of reliability and queue behavior. The future congestion-control implementation has a documented boundary and will need wire-level tests before changing native UDP semantics.

## Verification

The existing netplay documentation and relay/UDP tests cover channel support, reliable retransmission and inbox limits. Documentation, changelog and note checks pass.
