package battle

import "testing"

func TestEvaluateFormula(t *testing.T) {
	a, b := Fighter{Attack: 8, Defense: 3}, Fighter{Attack: 2, Defense: 5}
	for formula, want := range map[string]int{"a.attack * 2 - b.defense": 11, "(a.attack + b.attack) / 2": 5, "-b.defense + 10": 5} {
		got, err := EvaluateFormula(formula, a, b)
		if err != nil || got != want {
			t.Errorf("EvaluateFormula(%q) = %d, %v, want %d", formula, got, err, want)
		}
	}
	for _, formula := range []string{"a.speed + 1", "a.attack / 0", "a.attack +"} {
		if _, err := EvaluateFormula(formula, a, b); err == nil {
			t.Errorf("EvaluateFormula(%q) accepted invalid formula", formula)
		}
	}
}

func TestFormulaDrivesDamage(t *testing.T) {
	r := New([]Fighter{{HP: 20, Attack: 8}}, []Fighter{{HP: 20, Defense: 3}}, Rules{}, nil)
	r.Resolve([]Command{{Actor: Ref{PartySide, 0}, Action: Action{Scope: OneEnemy, Formula: "a.attack * 2 - b.defense"}, Target: 0}})
	if r.Troop[0].HP != 7 {
		t.Fatalf("formula damage left HP %d, want 7", r.Troop[0].HP)
	}
}

func TestEvaluateFormulaRefusesNonFiniteAndOutOfRangeResults(t *testing.T) {
	a, b := Fighter{Attack: 8}, Fighter{Defense: 5}
	for _, formula := range []string{"inf", "nan", "-Inf", "1e300 * 1e300", "1e300 * 1e300 - 1e300 * 1e300", "a.attack * 1e10"} {
		if got, err := EvaluateFormula(formula, a, b); err == nil {
			t.Errorf("EvaluateFormula(%q) = %d, want an error", formula, got)
		}
	}
}

func TestInvalidFormulaFallsBackToPower(t *testing.T) {
	r := New([]Fighter{{HP: 20, Attack: 8}}, []Fighter{{HP: 20, Defense: 3}}, Rules{}, nil)
	r.Resolve([]Command{{Actor: Ref{PartySide, 0}, Action: Action{Scope: OneEnemy, Power: 2, Formula: "a.speed * 2"}, Target: 0}})
	if r.Troop[0].HP != 13 {
		t.Fatalf("invalid formula left HP %d, want 13 from Power + Attack - Defense", r.Troop[0].HP)
	}
}
