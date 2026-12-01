//go:build !js

package netplay

// CutWS exposes cutWS to the external netplay_test package: it closes the client's socket without a goodbye or a reconnect, so a test can wait for the server to see the drop before dialing again.
var CutWS = cutWS
