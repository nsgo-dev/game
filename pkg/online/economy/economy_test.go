package economy

import (
	"errors"
	"math"
	"sync"
	"testing"
)

func TestWalletIdempotencySpendAndExchange(t *testing.T) {
	w, _ := NewWallet(Config{Version: 1, Currencies: []Currency{{ID: "coins", Cap: 100}, {ID: "gems"}}})
	if _, e := w.Grant("coins", 10, "g"); e != nil {
		t.Fatal(e)
	}
	r, _ := w.Spend("coins", 4, "s")
	r2, _ := w.Spend("coins", 4, "s")
	if r.Balance != r2.Balance || r.Balance != 6 {
		t.Fatal(r, r2)
	}
	if _, _, e := w.Exchange("coins", "gems", 7, 1, "x"); e == nil {
		t.Fatal("overdraw exchange accepted")
	}
}
func TestConcurrentSpendNeverOverdraws(t *testing.T) {
	w, _ := NewWallet(Config{Version: 1, Currencies: []Currency{{ID: "coins"}}})
	w.Grant("coins", 100, "grant")
	var wg sync.WaitGroup
	var mu sync.Mutex
	spent := 0
	for i := 0; i < 20; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			if r, e := w.Spend("coins", 10, "s"+string(rune(i))); e == nil {
				mu.Lock()
				spent += -int(r.Amount)
				mu.Unlock()
			}
		}(i)
	}
	wg.Wait()
	if spent != 100 {
		t.Fatalf("spent %d", spent)
	}
}

func TestWalletRefusesNegativeAmounts(t *testing.T) {
	w, _ := NewWallet(Config{Version: 1, Currencies: []Currency{{ID: "coins", Cap: 100}}})
	if _, e := w.Grant("coins", 10, "g"); e != nil {
		t.Fatal(e)
	}
	// A negative spend would otherwise mint coins past the cap, and a negative grant drain them past zero.
	if _, e := w.Spend("coins", -1000, "s"); !errors.Is(e, ErrInvalidAmount) {
		t.Fatalf("negative spend = %v, want ErrInvalidAmount", e)
	}
	if _, e := w.Grant("coins", -1000, "g2"); !errors.Is(e, ErrInvalidAmount) {
		t.Fatalf("negative grant = %v, want ErrInvalidAmount", e)
	}
	if b, _ := w.Balance("coins"); b != 10 {
		t.Fatalf("balance = %d, want 10", b)
	}
}

func TestWalletGrantRefusesOverflow(t *testing.T) {
	w, _ := NewWallet(Config{Version: 1, Currencies: []Currency{{ID: "coins"}}})
	if _, e := w.Grant("coins", math.MaxInt64, "a"); e != nil {
		t.Fatal(e)
	}
	if _, e := w.Grant("coins", 1, "b"); !errors.Is(e, ErrCapExceeded) {
		t.Fatalf("overflowing grant = %v, want ErrCapExceeded", e)
	}
}

func TestWalletKeyReusedForAnotherChangeIsDuplicate(t *testing.T) {
	w, _ := NewWallet(Config{Version: 1, Currencies: []Currency{{ID: "coins"}, {ID: "gems"}}})
	if _, e := w.Grant("coins", 10, "k"); e != nil {
		t.Fatal(e)
	}
	if _, e := w.Grant("coins", 50, "k"); !errors.Is(e, ErrDuplicateKey) {
		t.Fatalf("same key, other amount = %v, want ErrDuplicateKey", e)
	}
	if _, e := w.Spend("coins", 10, "k"); !errors.Is(e, ErrDuplicateKey) {
		t.Fatalf("same key, spend = %v, want ErrDuplicateKey", e)
	}
	if _, _, e := w.Exchange("coins", "gems", 10, 1, "k"); !errors.Is(e, ErrDuplicateKey) {
		t.Fatalf("same key, exchange = %v, want ErrDuplicateKey", e)
	}
}

func TestWalletExchangeReplayReturnsFirstResults(t *testing.T) {
	w, _ := NewWallet(Config{Version: 1, Currencies: []Currency{{ID: "coins"}, {ID: "gems"}}})
	if _, e := w.Grant("coins", 10, "g"); e != nil {
		t.Fatal(e)
	}
	sp, gr, e := w.Exchange("coins", "gems", 5, 2, "x")
	if e != nil {
		t.Fatal(e)
	}
	if _, e := w.Grant("gems", 3, "g2"); e != nil {
		t.Fatal(e)
	}
	sp2, gr2, e := w.Exchange("coins", "gems", 5, 2, "x")
	if e != nil || sp2 != sp || gr2 != gr {
		t.Fatalf("replay = %+v %+v %v, want %+v %+v", sp2, gr2, e, sp, gr)
	}
	if b, _ := w.Balance("gems"); b != 5 {
		t.Fatalf("gems = %d, want 5", b)
	}
}
