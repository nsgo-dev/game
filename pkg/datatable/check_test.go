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
	if err := datatable.RegisterRowType[item](reg, "data/**/*"); err != nil {
		t.Fatal(err)
	}
	files := fstest.MapFS{
		"data/a.yaml":            {Data: []byte("version: 1\nrows:\n  - id: wolf\n    hp: many\n")},
		"data/forest/b.yaml":     {Data: []byte("version: 2\nrows: []\n")},
		"data/forest/c.YML":      {Data: []byte("version: 1\nrows: [{id: wolf, hp: 8, HP: 9}]\n")},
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
		{File: "data/forest/c.YML", Line: 2, Column: 26, Message: "duplicate field"},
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

func TestRegistryColumnMetadataAndNamedTableBindings(t *testing.T) {
	type boss struct {
		ID string `table:"id,key"`
		HP int    `table:"hp"`
	}
	type dungeon struct {
		ID       string   `table:"id,key"`
		Boss     string   `table:"boss,ref=bosses"`
		Monsters []string `table:"monster_pool,ref=monsters"`
	}

	rt, err := datatable.RowTypeFor[dungeon]()
	if err != nil {
		t.Fatal(err)
	}
	keyCol, ok := rt.KeyColumn()
	if !ok || keyCol.Name != "id" || !keyCol.Key || keyCol.Ref != "" {
		t.Fatalf("KeyColumn = %+v, %t; want id key", keyCol, ok)
	}
	refs := rt.RefColumns()
	if len(refs) != 2 || refs[0].Name != "boss" || refs[0].Ref != "bosses" || refs[1].Name != "monster_pool" || refs[1].Ref != "monsters" {
		t.Fatalf("RefColumns = %+v", refs)
	}

	reg := datatable.NewRegistry()
	if err := datatable.RegisterNamedRowType[boss](reg, "", "data/bosses.yaml"); err == nil {
		t.Fatal("RegisterNamedRowType accepted empty name")
	}
	if err := datatable.RegisterNamedRowType[boss](reg, "bosses", "data/enemy_bosses.yaml"); err != nil {
		t.Fatal(err)
	}
	if err := datatable.RegisterNamedRowType[boss](reg, "bosses", "data/other_bosses.yaml"); err == nil {
		t.Fatal("RegisterNamedRowType accepted duplicate table name on a different pattern")
	}
	if err := datatable.RegisterRowType[dungeon](reg, "data/dungeons.yaml"); err != nil {
		t.Fatal(err)
	}
	if got := reg.TableName("data/enemy_bosses.yaml"); got != "bosses" {
		t.Fatalf("TableName(enemy_bosses.yaml) = %q, want bosses", got)
	}
	if got := reg.TableName("data/dungeons.yaml"); got != "dungeons" {
		t.Fatalf("TableName(dungeons.yaml) = %q, want dungeons", got)
	}
	if got := reg.TableName("data/unregistered.yaml"); got != "" {
		t.Fatalf("TableName(unregistered.yaml) = %q, want empty", got)
	}
}

func TestRegistryCheckFSReferencesAndDuplicateKeyPositions(t *testing.T) {
	type boss struct {
		ID string `table:"id,key"`
		HP int    `table:"hp"`
	}
	type dungeon struct {
		ID       string   `table:"id,key"`
		Boss     string   `table:"boss,ref=bosses"`
		Monsters []string `table:"monster_pool,ref=monsters"`
	}

	reg := datatable.NewRegistry()
	if err := datatable.RegisterNamedRowType[boss](reg, "bosses", "data/enemy_bosses.yaml"); err != nil {
		t.Fatal(err)
	}
	if err := datatable.RegisterRowType[boss](reg, "data/monsters.yaml"); err != nil {
		t.Fatal(err)
	}
	if err := datatable.RegisterRowType[dungeon](reg, "data/dungeons/*.yaml"); err != nil {
		t.Fatal(err)
	}

	files := fstest.MapFS{
		"data/enemy_bosses.yaml":          {Data: []byte("version: 1\nrows:\n  - id: owl\n    hp: 80\n")},
		"data/monsters.yaml":              {Data: []byte("version: 1\nrows:\n  - id: rat\n    hp: 3\n  - id: slime\n    hp: 5\n")},
		"data/dungeons/a_ok.yaml":         {Data: []byte("version: 1\nrows:\n  - id: mine\n    boss: owl\n    monster_pool: [rat, slime]\n")},
		"data/dungeons/b_bad_scalar.yaml": {Data: []byte("version: 1\nrows:\n  - id: crypt\n    boss: dragon\n    monster_pool: [rat]\n")},
		"data/dungeons/c_bad_list.yaml":   {Data: []byte("version: 1\nrows:\n  - id: cave\n    boss: owl\n    monster_pool: [rat, bat]\n")},
		"data/dungeons/d_dup_key.yaml":    {Data: []byte("version: 1\nrows:\n  - id: crypt\n    boss: owl\n    monster_pool: [rat]\n  - id: crypt\n    boss: owl\n    monster_pool: [slime]\n")},
	}

	got := reg.CheckFS(files)
	want := []datatable.Problem{
		{File: "data/dungeons/b_bad_scalar.yaml", Line: 4, Column: 5, Message: `unknown referenced key in table "bosses"`},
		{File: "data/dungeons/c_bad_list.yaml", Line: 5, Column: 5, Message: `unknown referenced key in table "monsters"`},
		{File: "data/dungeons/d_dup_key.yaml", Line: 6, Column: 5, Message: `duplicate primary key: first used on row 1`},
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
}

func TestRegistryCheckFSRefTargetErrorsAndBrokenTargetSkip(t *testing.T) {
	type unkeyed struct {
		ID string `table:"id"`
	}
	type intBoss struct {
		ID int `table:"id,key"`
	}
	type dungeon struct {
		ID   string `table:"id,key"`
		Boss string `table:"boss,ref=bosses"`
	}

	t.Run("missing or unkeyed target", func(t *testing.T) {
		reg := datatable.NewRegistry()
		_ = datatable.RegisterRowType[unkeyed](reg, "data/bosses.yaml")
		_ = datatable.RegisterRowType[dungeon](reg, "data/dungeons.yaml")
		files := fstest.MapFS{
			"data/bosses.yaml":   {Data: []byte("version: 1\nrows: [{id: owl}]\n")},
			"data/dungeons.yaml": {Data: []byte("version: 1\nrows: [{id: mine, boss: owl}]\n")},
		}
		got := reg.CheckFS(files)
		if len(got) != 1 || got[0].File != "data/dungeons.yaml" || !strings.Contains(got[0].Message, "needs a registered primary key") {
			t.Fatalf("CheckFS = %+v", got)
		}
	})

	t.Run("incompatible target key type", func(t *testing.T) {
		reg := datatable.NewRegistry()
		_ = datatable.RegisterRowType[intBoss](reg, "data/bosses.yaml")
		_ = datatable.RegisterRowType[dungeon](reg, "data/dungeons.yaml")
		files := fstest.MapFS{
			"data/bosses.yaml":   {Data: []byte("version: 1\nrows: [{id: 1}]\n")},
			"data/dungeons.yaml": {Data: []byte("version: 1\nrows: [{id: mine, boss: owl}]\n")},
		}
		got := reg.CheckFS(files)
		if len(got) != 1 || got[0].File != "data/dungeons.yaml" || !strings.Contains(got[0].Message, "want int") {
			t.Fatalf("CheckFS = %+v", got)
		}
	})

	t.Run("broken target reports only target error", func(t *testing.T) {
		type keyedBoss struct {
			ID string `table:"id,key"`
			HP int    `table:"hp"`
		}
		reg := datatable.NewRegistry()
		_ = datatable.RegisterRowType[keyedBoss](reg, "data/bosses.yaml")
		_ = datatable.RegisterRowType[dungeon](reg, "data/dungeons.yaml")
		files := fstest.MapFS{
			"data/bosses.yaml":   {Data: []byte("version: 1\nrows: [{id: owl, hp: bad}]\n")},
			"data/dungeons.yaml": {Data: []byte("version: 1\nrows: [{id: mine, boss: owl}]\n")},
		}
		got := reg.CheckFS(files)
		if len(got) != 1 || got[0].File != "data/bosses.yaml" {
			t.Fatalf("CheckFS = %+v, want only bosses.yaml error", got)
		}
	})
}
