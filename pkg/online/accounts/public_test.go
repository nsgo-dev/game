package accounts

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"testing"
	"time"
)

func TestPublicDirectoryUniqueBatchAndCooldown(t *testing.T) {
	d := NewPublicDirectory()
	now := time.Unix(100, 0)
	d.Now = func() time.Time { return now }
	d.UsernameCooldown = time.Hour
	if _, e := d.Set(context.Background(), "a", ProfileUpdate{Username: "Ａda"}); e != nil {
		t.Fatal(e)
	}
	if _, e := d.Set(context.Background(), "b", ProfileUpdate{Username: "ada"}); !errors.Is(e, ErrTaken) {
		t.Fatalf("taken=%v", e)
	}
	now = now.Add(time.Minute)
	if _, e := d.Set(context.Background(), "a", ProfileUpdate{Username: "new"}); !errors.Is(e, ErrUsernameCooldown) {
		t.Fatalf("cooldown=%v", e)
	}
	ps, e := d.Users(context.Background(), nil, []string{"ada"})
	if e != nil || len(ps) != 1 || ps[0].AccountID != "a" || ps[0].Metadata != nil {
		t.Fatalf("users=%+v %v", ps, e)
	}
}

func TestPublicDirectoryFilterAndPrivateCopy(t *testing.T) {
	d := NewPublicDirectory()
	d.NameFilter = func(name string) error {
		if name == "bad" {
			return errors.New("filtered")
		}
		return nil
	}
	if _, err := d.Set(context.Background(), "a", ProfileUpdate{Username: "bad", Metadata: map[string]any{"secret": "x"}}); err == nil {
		t.Fatal("filtered name accepted")
	}
	p, err := d.Set(context.Background(), "a", ProfileUpdate{Username: "good", Metadata: map[string]any{"level": 1}})
	if err != nil {
		t.Fatal(err)
	}
	p.Metadata["level"] = 9
	got, err := d.Users(context.Background(), []string{"a"}, nil)
	if err != nil || len(got) != 1 || got[0].Metadata["level"] != 1 {
		t.Fatalf("copy=%+v err=%v", got, err)
	}
}

func TestPublicDirectoryConcurrentClaimsAndOrder(t *testing.T) {
	d := NewPublicDirectory()
	var wg sync.WaitGroup
	errs := make([]error, 16)
	for i := range errs {
		wg.Add(1)
		go func() {
			defer wg.Done()
			_, errs[i] = d.Set(context.Background(), fmt.Sprintf("acct-%02d", i), ProfileUpdate{Username: "Shared"})
		}()
	}
	wg.Wait()
	won := 0
	for _, err := range errs {
		switch {
		case err == nil:
			won++
		case !errors.Is(err, ErrTaken):
			t.Fatalf("claim = %v, want ErrTaken", err)
		}
	}
	if won != 1 {
		t.Fatalf("%d accounts claimed one username, want 1", won)
	}
	for _, id := range []string{"c", "a", "b"} {
		if _, err := d.Set(context.Background(), id, ProfileUpdate{Username: "name-" + id}); err != nil {
			t.Fatal(err)
		}
	}
	got, err := d.Users(context.Background(), []string{"c", "b"}, []string{"NAME-A"})
	if err != nil || len(got) != 3 || got[0].AccountID != "a" || got[1].AccountID != "b" || got[2].AccountID != "c" {
		t.Fatalf("users=%+v err=%v", got, err)
	}
}
