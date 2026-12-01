// Package deck is experimental: its API and documented formats may change in a minor release; see https://nsgo.games/docs/stability/.
//
// Package deck provides deterministic draw, hand, discard, and exhaust piles.
package deck

import (
	"errors"
	"fmt"
	"github.com/nsgo-dev/game/pkg/random"
)

// Card identifies a card in a deck.
type Card struct {
	ID       string
	Cost     int
	Keywords map[string]bool
}

// Deck manages deterministic draw and discard piles.
type Deck struct {
	draw, hand, discard, exhaust []Card
	limit                        int
	rng                          *random.Stream
}

// New creates a deck from cards.
func New(cards []Card, seed uint64, handLimit int) *Deck {
	d := &Deck{draw: append([]Card(nil), cards...), limit: handLimit, rng: random.New(seed)}
	d.shuffle()
	return d
}
func (d *Deck) shuffle() {
	for i := len(d.draw) - 1; i > 0; i-- {
		j := d.rng.Intn(i + 1)
		d.draw[i], d.draw[j] = d.draw[j], d.draw[i]
	}
}

// Draw draws cards from the deck.
func (d *Deck) Draw(n int) []Card {
	if n <= 0 {
		return nil
	}
	out := make([]Card, 0, min(n, len(d.draw)+len(d.discard)))
	for len(out) < n && len(d.hand) < d.limit {
		if len(d.draw) == 0 {
			if len(d.discard) == 0 {
				break
			}
			d.draw = append(d.draw, d.discard...)
			d.discard = nil
			d.shuffle()
		}
		c := d.draw[len(d.draw)-1]
		d.draw = d.draw[:len(d.draw)-1]
		d.hand = append(d.hand, c)
		out = append(out, c)
	}
	return out
}

// Discard moves the first card in hand with id to the discard pile.
func (d *Deck) Discard(id string) error { return d.move(id, &d.discard) }

// Exhaust moves the first card in hand with id to the exhaust pile, out of future draws.
func (d *Deck) Exhaust(id string) error { return d.move(id, &d.exhaust) }

func (d *Deck) move(id string, dst *[]Card) error {
	for i, c := range d.hand {
		if c.ID == id {
			d.hand = append(d.hand[:i], d.hand[i+1:]...)
			*dst = append(*dst, c)
			return nil
		}
	}
	return fmt.Errorf("deck: card %q is not in hand", id)
}

// EndTurn applies end-of-turn pile transitions.
func (d *Deck) EndTurn() {
	kept := d.hand[:0]
	for _, c := range d.hand {
		if c.Keywords["retain"] {
			kept = append(kept, c)
		} else if c.Keywords["ethereal"] {
			d.exhaust = append(d.exhaust, c)
		} else {
			d.discard = append(d.discard, c)
		}
	}
	d.hand = kept
}

// Hand returns a copy of the cards currently held.
func (d *Deck) Hand() []Card { return append([]Card(nil), d.hand...) }

// Piles returns copies of the draw, discard, and exhaust piles.
func (d *Deck) Piles() (draw, discard, exhaust []Card) {
	return append([]Card(nil), d.draw...), append([]Card(nil), d.discard...), append([]Card(nil), d.exhaust...)
}

// ErrEmpty reports that neither the draw pile nor the discard pile has a card left. Draw does not return it: it returns fewer cards than asked for instead.
var ErrEmpty = errors.New("deck: no cards available")
