package genjob_test

import (
	"testing"

	"github.com/nsgo-dev/game/internal/formattest"
	"github.com/nsgo-dev/game/pkg/tooling/genjob"
)

func TestFormatConformance(t *testing.T) {
	formattest.Run(t, formattest.Format[*genjob.Job]{
		Decode:     genjob.Parse,
		Encode:     genjob.Encode,
		Files:      []string{"testdata/*.yaml"},
		Doc:        "tooling/genjob",
		MaxVersion: genjob.CurrentVersion,
	})
}
