package netplay

import "testing"

func TestLossFraction(t *testing.T) {
	if LossFraction(10, 8) != .2 || LossFraction(0, 0) != 0 {
		t.Fatal()
	}
}
