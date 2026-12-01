# Agent Note: count ticks and pick packets by size in the online tests

Status: implemented

## Problem

`TestRunnerRecoversPanickingMatch` and `TestRunnerRecoversPanickingMatchWithoutOnPanic` gave `Runner.Run` a deadline of 200 or 300 ms and then asserted that the match beside the panicking one had ticked at least ten times. The Runner drops the ticks a busy machine delays rather than catching up, so on a loaded runner ten ticks take longer than 300 ms and the test failed with no bug behind it.

`TestWebTransportUnreliableNotBlockedByLostPacket` armed its shaper to drop the next outgoing UDP packet of at least 500 bytes. The packets are encrypted, so size was the only handle on them, and QUIC fills the room a datagram leaves in its packet with stream data it has to send, the lost reliable packet's retransmission included once its probe timeout has queued it. The datagram then went out in a packet under 500 bytes, which the shaper held back with the retransmission, and the test waited out its deadline for a datagram only `release` could deliver. Both parts also ran on one connection, so the second part's "drop the next packet of 500 bytes or more" could take a retransmission of the first part's reliable packet instead of its datagram.

## Decision

The panic tests end `Runner.Run` themselves: the sibling match counts the ticks it takes after `OnPanic` stopped the panicking one and cancels at the tenth, and a 30 s deadline only bounds a sibling that stops ticking, which is the failure the tests look for. No timeout is tuned to a machine's speed; a passing run ends in the first tens of milliseconds.

The transport test's shaper now drops the first packet of a size range and holds back packets below a chosen size (`armDrop(dropMin, dropMax, holdBelow)`). The reliable packet and its retransmissions are 500 to 899 bytes, the datagram is padded past 900 bytes, so the shaper drops and holds only the reliable data and never the datagram's packet. The second part drops the first packet of 500 to 1280 bytes, the largest QUIC sends before path MTU discovery (`quicInitialPacketSize`), so its MTU probes cannot be taken instead; it runs on a connection of its own so a late retransmission of the first part cannot be.

## Alternatives considered

- Raise the panic tests' deadlines to a second or more. That passes on any runner seen so far, but it still measures the machine, and the tests would keep failing on a slower one.
- Give `Runner` a way to run ticks on request. That would test a Runner the game does not run.
- Keep dropping packets of 500 bytes and more and pad the datagram to 899 bytes or less. A packet under 500 bytes still carries the datagram with a retransmission's tail, and the shaper would hold it back.
- Keep both parts on one connection and drop the first packet of the datagram's exact size. The datagram shrinks by a byte per packet QUIC adds to it, so no size range stays exact.

## Consequences

The tests state what they wait for instead of how long they are willing to wait, and a genuine regression still fails: a sibling that stops ticking, a lost datagram that is retransmitted or blocks later datagrams, or a datagram delivered behind the lost reliable packet. A failing run takes up to 30 s for the panic tests and the existing deadlines for the transport test instead of ending in a fraction of a second.
