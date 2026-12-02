package datatable

import "testing"

func mustParseDocument(t *testing.T, name, data string) *Document {
	t.Helper()
	doc, err := ParseDocument(name, []byte(data))
	if err != nil {
		t.Fatalf("ParseDocument(%s): %v", name, err)
	}
	return doc
}

func TestDiffDocumentsReportsRowsAndCells(t *testing.T) {
	before := mustParseDocument(t, "data/enemies.yaml", `version: 1
rows:
  - id: goblin
    name: Cave Goblin
    hp: 45
  - id: dragon
    name: Ancient Wyrm
    hp: 1200
  - id: golem
    name: Stone Golem
    hp: 300
`)
	after := mustParseDocument(t, "data/enemies.yaml", `version: 1
rows:
  - id: goblin
    name: Cave Goblin
    hp: 60
    speed: 3
  - id: slime
    name: Slime
    hp: 20
  - id: golem
    name: Stone Golem
    hp: 300
`)

	changes := DiffDocuments(before, after)
	if len(changes) != 3 {
		t.Fatalf("changes = %+v, want 3", changes)
	}
	// Changed and removed rows come first in the first document's order, then added rows.
	if changes[0].Key != "goblin" || changes[0].Kind != RowChanged {
		t.Fatalf("first change = %+v, want goblin changed", changes[0])
	}
	if changes[1].Key != "dragon" || changes[1].Kind != RowRemoved {
		t.Fatalf("second change = %+v, want dragon removed", changes[1])
	}
	if changes[2].Key != "slime" || changes[2].Kind != RowAdded {
		t.Fatalf("third change = %+v, want slime added", changes[2])
	}
	assertCell(t, changes[0].Cells, "hp", "45", "60")
	assertCell(t, changes[0].Cells, "speed", "", "3")
	if len(changes[0].Cells) != 2 {
		t.Fatalf("goblin cells = %+v, want hp and speed", changes[0].Cells)
	}
}

func TestDiffDocumentsKeysRowsByIdentityAndSuffixesDuplicates(t *testing.T) {
	before := mustParseDocument(t, "data/items.yaml", `version: 1
rows:
  - name: Sword
    damage: 10
  - name: Sword
    damage: 12
`)
	after := mustParseDocument(t, "data/items.yaml", `version: 1
rows:
  - name: Sword
    damage: 10
  - name: Shield
    armor: 2
`)
	changes := DiffDocuments(before, after)
	if len(changes) != 2 {
		t.Fatalf("changes = %+v, want 2", changes)
	}
	if changes[0].Key != "Sword#2" || changes[0].Kind != RowRemoved {
		t.Fatalf("first change = %+v, want the second Sword removed", changes[0])
	}
	if changes[1].Key != "Shield" || changes[1].Kind != RowAdded {
		t.Fatalf("second change = %+v, want Shield added", changes[1])
	}
}

func TestDiffDocumentsFormatsCellValues(t *testing.T) {
	before := mustParseDocument(t, "data/skills.yaml", `version: 1
rows:
  - id: dash
    tags: [air, fire]
    unlock: null
    note: ""
    uses: 0
`)
	after := mustParseDocument(t, "data/skills.yaml", `version: 1
rows:
  - id: dash
    tags: [air]
    unlock: level >= 3
    note: fast
    uses: 2
`)
	changes := DiffDocuments(before, after)
	if len(changes) != 1 || len(changes[0].Cells) != 4 {
		t.Fatalf("changes = %+v, want one row with four cells", changes)
	}
	assertCell(t, changes[0].Cells, "tags", "[air, fire]", "[air]")
	assertCell(t, changes[0].Cells, "unlock", "null", "level >= 3")
	assertCell(t, changes[0].Cells, "note", `""`, "fast")
	assertCell(t, changes[0].Cells, "uses", "0", "2")
}

// assertCell checks that cells holds one change for column, with "" meaning an absent side.
func assertCell(t *testing.T, cells []CellChange, column, before, after string) {
	t.Helper()
	for _, cell := range cells {
		if cell.Column != column {
			continue
		}
		if before == "" {
			if cell.Before != nil {
				t.Fatalf("%s before = %q, want absent", column, *cell.Before)
			}
		} else if cell.Before == nil || *cell.Before != before {
			t.Fatalf("%s before = %v, want %q", column, cell.Before, before)
		}
		if after == "" {
			if cell.After != nil {
				t.Fatalf("%s after = %q, want absent", column, *cell.After)
			}
		} else if cell.After == nil || *cell.After != after {
			t.Fatalf("%s after = %v, want %q", column, cell.After, after)
		}
		return
	}
	t.Fatalf("no change for %q in %+v", column, cells)
}
