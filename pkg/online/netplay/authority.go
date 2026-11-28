package netplay

// Authority identifies the peer allowed to publish client-owned state.
type Authority struct {
	Peer   uint64
	Server bool
}

// ServerAuthority returns authority owned by the server.
func ServerAuthority() Authority { return Authority{Server: true} }

// PeerAuthority returns authority owned by peer.
func PeerAuthority(peer uint64) Authority { return Authority{Peer: peer} }

// Allows reports whether peer may publish state under a.
func (a Authority) Allows(peer uint64) bool { return a.Server || a.Peer == peer }
