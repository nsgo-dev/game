package netplay

// Authority identifies the peer allowed to publish client-owned state.
type Authority struct {
	Peer   uint64
	Server bool
}

func ServerAuthority() Authority            { return Authority{Server: true} }
func PeerAuthority(peer uint64) Authority   { return Authority{Peer: peer} }
func (a Authority) Allows(peer uint64) bool { return a.Server || a.Peer == peer }
