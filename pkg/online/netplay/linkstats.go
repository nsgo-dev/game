package netplay

import "time"

// LinkStats summarizes one peer's recent transport quality.
type LinkStats struct {
	RTT, RTTVar                                    time.Duration
	Loss                                           float64
	BytesSent, BytesRecv, PacketsSent, PacketsRecv uint64
}

// LossFraction computes packet loss from sent and received counts.
func LossFraction(sent, received uint64) float64 {
	if sent == 0 {
		return 0
	}
	if received >= sent {
		return 0
	}
	return float64(sent-received) / float64(sent)
}
