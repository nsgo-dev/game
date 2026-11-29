package records

import (
	"context"
	"encoding/json"
	"errors"
	"testing"
)

func TestApplyCASAndPermissions(t *testing.T) {
	s := New(nil)
	r := Record{Owner: "a", Collection: "inv", Key: "gold", Value: json.RawMessage(`1`), Read: OwnerRead}
	if e := s.Apply(context.Background(), Tx{Puts: []Put{{Record: r}}}); e != nil {
		t.Fatal(e)
	}
	got, e := s.Get(context.Background(), "a", "inv", "gold", "a")
	if e != nil || got.Version != 1 {
		t.Fatalf("get=%+v %v", got, e)
	}
	if _, e = s.Get(context.Background(), "a", "inv", "gold", "b"); !errors.Is(e, ErrPermission) {
		t.Fatal(e)
	}
	if e = s.Apply(context.Background(), Tx{Puts: []Put{{Record: r, Expected: 1}}}); e != nil {
		t.Fatal(e)
	}
	if e = s.Apply(context.Background(), Tx{Puts: []Put{{Record: r, Expected: 1}}}); !errors.Is(e, ErrChanged) {
		t.Fatal(e)
	}
}

func TestPermissionsByReader(t *testing.T) {
	s := New(nil)
	ctx := context.Background()
	tx := Tx{Puts: []Put{
		{Record: Record{Owner: "a", Collection: "c", Key: "private", Value: json.RawMessage(`1`), Read: Private}},
		{Record: Record{Owner: "a", Collection: "c", Key: "owner", Value: json.RawMessage(`1`), Read: OwnerRead}},
		{Record: Record{Owner: "a", Collection: "c", Key: "public", Value: json.RawMessage(`1`), Read: PublicRead}},
	}}
	if err := s.Apply(ctx, tx); err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct {
		key, reader string
		ok          bool
	}{
		{"private", "a", false}, {"private", "b", false}, {"private", Server, true},
		{"owner", "a", true}, {"owner", "b", false}, {"owner", Server, true},
		{"public", "a", true}, {"public", "b", true},
	} {
		_, err := s.Get(ctx, "a", "c", c.key, c.reader)
		if (err == nil) != c.ok {
			t.Errorf("Get(%s) as %q = %v, want readable %v", c.key, c.reader, err, c.ok)
		}
	}
	if got := s.List(ctx, "a", "c", "a"); len(got) != 2 || got[0].Key != "owner" || got[1].Key != "public" {
		t.Fatalf("owner list = %+v", got)
	}
}

func TestApplyRefusesMalformedTransactions(t *testing.T) {
	s := New(nil)
	ctx := context.Background()
	r := Record{Owner: "a", Collection: "c", Key: "k", Value: json.RawMessage(`1`)}
	for name, tx := range map[string]Tx{
		"twice":       {Puts: []Put{{Record: r}, {Record: r}}},
		"put delete":  {Puts: []Put{{Record: r}}, Deletes: []Delete{{Owner: "a", Collection: "c", Key: "k", Expected: AnyVersion}}},
		"no key":      {Puts: []Put{{Record: Record{Owner: "a", Collection: "c", Value: json.RawMessage(`1`)}}}},
		"not JSON":    {Puts: []Put{{Record: Record{Owner: "a", Collection: "c", Key: "k", Value: json.RawMessage(`{`)}}}},
		"bad version": {Puts: []Put{{Record: r, Expected: -2}}},
	} {
		if err := s.Apply(ctx, tx); !errors.Is(err, ErrInvalid) {
			t.Errorf("%s: Apply = %v, want ErrInvalid", name, err)
		}
	}
	if _, err := s.Get(ctx, "a", "c", "k", Server); !errors.Is(err, ErrNotFound) {
		t.Fatalf("a refused transaction wrote: %v", err)
	}
	if err := s.Apply(ctx, Tx{Puts: []Put{{Record: r, Expected: AnyVersion}}}); err != nil {
		t.Fatal(err)
	}
	if err := s.Apply(ctx, Tx{Puts: []Put{{Record: r, Expected: AnyVersion}}}); err != nil {
		t.Fatal(err)
	}
	if got, _ := s.Get(ctx, "a", "c", "k", Server); got.Version != 2 {
		t.Fatalf("version after two AnyVersion puts = %d", got.Version)
	}
}
