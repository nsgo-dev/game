package netplay

import "testing"

func TestAuthority(t *testing.T) {
	if PeerAuthority(2).Allows(1) || !PeerAuthority(2).Allows(2) || !ServerAuthority().Allows(9) {
		t.Fatal()
	}
}
