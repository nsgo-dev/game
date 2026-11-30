package datatable_test

import (
	"strings"
	"testing"
	"testing/fstest"

	"github.com/nsgo-dev/game/pkg/datatable"
)

func TestRegistryCheckFS(t *testing.T) {
	type item struct {
		ID string `table:"id"`
		HP int    `table:"hp"`
	}
	reg := datatable.NewRegistry()
	if err := datatable.RegisterRowType[item](reg, "data/**/*.yaml"); err != nil {
		t.Fatal(err)
	}
	files := fstest.MapFS{
		"data/a.yaml":            {Data: []byte("version: 1\nrows:\n  - id: wolf\n    hp: many\n")},
		"data/forest/b.yaml":     {Data: []byte("version: 2\nrows: []\n")},
		"data/forest/c.yaml":     {Data: []byte("version: 1\nrows: [{id: wolf, hp: 8, HP: 9}]\n")},
		"data/good.yaml":         {Data: []byte("version: 1\nrows: [{id: wolf, hp: 8}]\n")},
		"data/testdata/bad.yaml": {Data: []byte("broken")},
		"data/.hidden/bad.yaml":  {Data: []byte("broken")},
		"data/_ignored/bad.yaml": {Data: []byte("broken")},
		"data/skip.txt":          {Data: []byte("broken")},
		"elsewhere/bad.yaml":     {Data: []byte("broken")},
	}
	got := reg.CheckFS(files)
	want := []datatable.Problem{
		{File: "data/a.yaml", Line: 4, Column: 5, Message: `row 1, field "hp"`},
		{File: "data/forest/b.yaml", Line: 1, Column: 10, Message: "unsupported version 2"},
		{File: "data/forest/c.yaml", Line: 2, Column: 26, Message: "duplicate field"},
	}
	if len(got) != len(want) {
		t.Fatalf("CheckFS = %+v, want %d problems", got, len(want))
	}
	for i, p := range got {
		w := want[i]
		if p.File != w.File || p.Line != w.Line || p.Column != w.Column || !strings.Contains(p.Message, w.Message) {
			t.Errorf("problem %d = %+v, want %+v", i, p, w)
		}
	}
	var none *datatable.Registry
	if got := none.CheckFS(files); len(got) != 0 {
		t.Fatalf("nil registry returned problems: %+v", got)
	}
}
