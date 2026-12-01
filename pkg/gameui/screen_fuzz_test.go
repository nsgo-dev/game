package gameui_test

import (
	"testing"

	"github.com/nsgo-dev/game/internal/fuzztest"
	"github.com/nsgo-dev/game/pkg/gameui"
)

func FuzzParseScreen(f *testing.F) {
	fuzztest.SeedGlob(f, "testdata/*.screen.yaml")
	f.Add([]byte(""))
	f.Add([]byte("version: 1\nname: minimal\n"))

	f.Fuzz(func(t *testing.T, data []byte) {
		fuzztest.RoundTripYAML(
			t,
			"ParseScreen",
			data,
			fuzztest.DefaultAllocMult,
			fuzztest.DefaultAllocFloor,
			gameui.ParseScreen,
			gameui.EncodeScreen,
		)
	})
}
