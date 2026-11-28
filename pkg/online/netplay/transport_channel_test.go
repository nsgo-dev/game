package netplay

import "testing"

func TestChannelUnreliableSequenced(t *testing.T) {
	if ChannelUnreliableSequenced.String() != "unreliable-sequenced" {
		t.Fatal()
	}
}
