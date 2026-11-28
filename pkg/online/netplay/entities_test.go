package netplay

import "testing"

func TestEntitySpawnValidate(t *testing.T) {
	s := EntitySpawn{ID: 1, Kind: "enemy"}
	if e := s.Validate(map[string]bool{"enemy": true}); e != nil {
		t.Fatal(e)
	}
	if s.Validate(nil) == nil {
		t.Fatal("accepted")
	}
}
