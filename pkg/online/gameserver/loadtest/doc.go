// Package loadtest is experimental: its API and documented formats may change in a minor release; see https://nsgo.games/docs/stability/.
//
// Package loadtest runs headless network load-test bots against a live game
// server over WebSocket (ws://, wss://) or encrypted UDP (udp://), driving the
// game's real wire protocol through netplay.Transport. It has no NSGo view or
// windowing dependency so bots run in plain Go processes and CI jobs.
//
// A game registers one or more bot scripts implementing Client, loads a
// versioned loadtest.yaml configuration with Load or LoadFile, and runs the
// scenario with Run, RunWith, or Main. The resulting Report is a deterministic
// YAML document recording connection counts, handshake and RTT percentiles,
// per-channel packet and byte counters, server rejection reasons, unexpected
// disconnects, and sampled Prometheus metrics from the server's /metrics
// endpoint.
package loadtest
