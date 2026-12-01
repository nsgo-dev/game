package playtest_test

import (
	"testing"

	"github.com/nsgo-dev/game/internal/fuzztest"
	"github.com/nsgo-dev/game/pkg/tooling/playtest"
)

func FuzzParseConfig(f *testing.F) {
	fuzztest.SeedGlob(f, "testdata/*.playtest.yaml")
	f.Add([]byte(""))
	f.Add([]byte("version: 1\n"))

	f.Fuzz(func(t *testing.T, data []byte) {
		fuzztest.RoundTripYAML(
			t,
			"playtest.ParseConfig",
			data,
			fuzztest.DefaultAllocMult,
			fuzztest.DefaultAllocFloor,
			playtest.ParseConfig,
			playtest.EncodeConfig,
		)
	})
}

func FuzzParseReport(f *testing.F) {
	fuzztest.SeedGlob(f, "testdata/*.report.yaml")
	f.Add([]byte(""))
	f.Add([]byte("version: 1\n"))

	f.Fuzz(func(t *testing.T, data []byte) {
		fuzztest.RoundTripYAML(
			t,
			"playtest.ParseReport",
			data,
			fuzztest.DefaultAllocMult,
			fuzztest.DefaultAllocFloor,
			playtest.ParseReport,
			playtest.EncodeReport,
		)
	})
}
