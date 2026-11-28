package netplay

import "testing"

func TestReplicatorConfig(t *testing.T) {
	if err := (ReplicatorConfig{Prefabs: map[uint16]string{1: "soldier"}}).Validate(); err != nil {
		t.Fatal(err)
	}
	if (ReplicatorConfig{SpawnLimit: -1}).Validate() == nil {
		t.Fatal()
	}
}
