package gamedebug

import "testing"

func TestProfileHeap(t *testing.T) {
	b, e := ProfileHeap()
	if e != nil || len(b) == 0 {
		t.Fatalf("profile %d %v", len(b), e)
	}
}
