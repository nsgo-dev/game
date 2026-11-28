package lan

import "testing"

func TestGameTXT(t *testing.T) {
	g := Game{Name: "Host", Type: "_game._udp", Port: 1234, Players: 1, Capacity: 4}
	if err := g.Validate(); err != nil {
		t.Fatal(err)
	}
	if g.TXT()["players"] != "1/4" {
		t.Fatal()
	}
}
