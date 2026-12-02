package accounts

import (
	"bytes"
	"context"
	"crypto/ed25519"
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

func TestPublicDirectoryDeleteAndZeroValue(t *testing.T) {
	ctx := context.Background()
	var nilDir *PublicDirectory
	if err := nilDir.Delete(ctx, "a"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("nil Delete = %v, want ErrNotFound", err)
	}
	var d PublicDirectory
	if err := d.Delete(ctx, ""); !errors.Is(err, ErrNotFound) {
		t.Fatalf("empty id Delete = %v, want ErrNotFound", err)
	}
	if _, err := d.Set(ctx, "a", ProfileUpdate{Username: "hero"}); err != nil {
		t.Fatal(err)
	}
	if err := d.Delete(ctx, "a"); err != nil {
		t.Fatal(err)
	}
	if err := d.Delete(ctx, "a"); err != nil {
		t.Fatalf("idempotent Delete = %v, want nil", err)
	}
	if _, err := d.Set(ctx, "b", ProfileUpdate{Username: "hero"}); err != nil {
		t.Fatalf("claim after Delete = %v", err)
	}
}

func TestServiceDeleteAccountReleasesPublicUsername(t *testing.T) {
	ctx := context.Background()
	cfg := DefaultConfig("https://accounts.example.com", "my-game")
	cfg.Password.Argon2id = Argon2Params{Time: 1, MemoryKiB: 64, Threads: 1}
	key := ed25519.NewKeyFromSeed(bytes.Repeat([]byte{9}, ed25519.SeedSize))

	t.Run("SharedStore", func(t *testing.T) {
		store := NewMemoryStore()
		svc, err := New(cfg, Options{Store: store, Key: key})
		if err != nil {
			t.Fatal(err)
		}
		dir := NewPublicDirectoryWithStore(store)
		a1, err := svc.CreateGuest(ctx)
		if err != nil {
			t.Fatal(err)
		}
		a2, err := svc.CreateGuest(ctx)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := dir.Set(ctx, a1.AccountID, ProfileUpdate{Username: "pilot", DisplayName: "Pilot"}); err != nil {
			t.Fatal(err)
		}
		if err := svc.DeleteAccount(ctx, a1.AccountID); err != nil {
			t.Fatal(err)
		}
		if got, err := dir.Users(ctx, []string{a1.AccountID}, []string{"pilot"}); err != nil || len(got) != 0 {
			t.Fatalf("after DeleteAccount = %+v, %v; want empty", got, err)
		}
		if _, err := dir.Set(ctx, a2.AccountID, ProfileUpdate{Username: "pilot"}); err != nil {
			t.Fatalf("reclaim username = %v", err)
		}
	})

	t.Run("SeparateDirectory", func(t *testing.T) {
		store := NewMemoryStore()
		dir := NewPublicDirectory()
		svc, err := New(cfg, Options{Store: store, Key: key, PublicDirectory: dir})
		if err != nil {
			t.Fatal(err)
		}
		a1, err := svc.CreateGuest(ctx)
		if err != nil {
			t.Fatal(err)
		}
		a2, err := svc.CreateGuest(ctx)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := dir.Set(ctx, a1.AccountID, ProfileUpdate{Username: "ranger", DisplayName: "Ranger"}); err != nil {
			t.Fatal(err)
		}
		if err := svc.DeleteAccount(ctx, a1.AccountID); err != nil {
			t.Fatal(err)
		}
		if got, err := dir.Users(ctx, []string{a1.AccountID}, []string{"ranger"}); err != nil || len(got) != 0 {
			t.Fatalf("after DeleteAccount = %+v, %v; want empty", got, err)
		}
		if _, err := dir.Set(ctx, a2.AccountID, ProfileUpdate{Username: "ranger"}); err != nil {
			t.Fatalf("reclaim username = %v", err)
		}
	})

	t.Run("SameStoreAndOptionDirectory", func(t *testing.T) {
		store := NewMemoryStore()
		dir := NewPublicDirectoryWithStore(store)
		svc, err := New(cfg, Options{Store: store, Key: key, PublicDirectory: dir})
		if err != nil {
			t.Fatal(err)
		}
		a1, err := svc.CreateGuest(ctx)
		if err != nil {
			t.Fatal(err)
		}
		a2, err := svc.CreateGuest(ctx)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := dir.Set(ctx, a1.AccountID, ProfileUpdate{Username: "scout"}); err != nil {
			t.Fatal(err)
		}
		if err := svc.DeleteAccount(ctx, a1.AccountID); err != nil {
			t.Fatal(err)
		}
		if _, err := dir.Set(ctx, a2.AccountID, ProfileUpdate{Username: "scout"}); err != nil {
			t.Fatalf("reclaim username = %v", err)
		}
	})
}

func TestNewPublicDirectoryWithNilStoreAndMetadataCloning(t *testing.T) {
	ctx := context.Background()
	d := NewPublicDirectoryWithStore(nil)
	tags := []string{"alpha", "beta"}
	labels := map[string]string{"role": "tank"}
	p, err := d.Set(ctx, "a1", ProfileUpdate{
		Username: "ada",
		Metadata: map[string]any{"tags": tags, "labels": labels, "empty": map[string]any{}},
	})
	if err != nil {
		t.Fatal(err)
	}
	// Mutating caller slices/maps and returned profile slices/maps must not corrupt stored state.
	tags[0] = "mutated"
	labels["role"] = "mutated"
	p.Metadata["tags"].([]string)[1] = "mutated"
	p.Metadata["labels"].(map[string]string)["role"] = "mutated"

	got, err := d.Users(ctx, []string{"a1"}, nil)
	if err != nil || len(got) != 1 {
		t.Fatalf("Users = %+v, %v", got, err)
	}
	gotTags := got[0].Metadata["tags"].([]string)
	if len(gotTags) != 2 || gotTags[0] != "alpha" || gotTags[1] != "beta" {
		t.Fatalf("stored tags corrupted = %v", gotTags)
	}
	if got[0].Metadata["labels"].(map[string]string)["role"] != "tank" {
		t.Fatalf("stored labels corrupted = %v", got[0].Metadata["labels"])
	}
	if empty, ok := got[0].Metadata["empty"].(map[string]any); !ok || empty == nil {
		t.Fatalf("empty nested map = %#v, want non-nil empty map", got[0].Metadata["empty"])
	}
}
