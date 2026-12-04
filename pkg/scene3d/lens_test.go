package scene3d

import (
	"math"
	"testing"
)

func TestFOVYFromFocalLength(t *testing.T) {
	wide := FOVYFromFocalLength(50, 36, 24, 16.0/9, SensorFitAuto)
	portrait := FOVYFromFocalLength(50, 36, 24, 9.0/16, SensorFitAuto)
	if got := wide * 180 / math.Pi; math.Abs(float64(got-22.895)) > 0.01 {
		t.Fatalf("wide fov = %v, want about 22.895 degrees", got)
	}
	if got := portrait * 180 / math.Pi; math.Abs(float64(got-39.598)) > 0.01 {
		t.Fatalf("portrait fov = %v, want about 39.598 degrees", got)
	}
}
