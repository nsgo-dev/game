package deck_test

import (
	"testing"

	"github.com/nsgo-dev/game/internal/formattest"
	"github.com/nsgo-dev/game/pkg/cards/deck"
)

func TestCardSetFormatConformance(t *testing.T) {
	formattest.Run(t, formattest.Format[*deck.CardSet]{
		Decode: deck.ParseCardSet,
		Encode: deck.EncodeCardSet,
		Files:  []string{"testdata/*.yaml"},
		Doc:    "cards/deck",
	})
}
