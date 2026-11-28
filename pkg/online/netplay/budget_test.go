package netplay

import "testing"

func TestSelectBudgetPriorityAndTieBreak(t *testing.T) {
	got := SelectBudget([]BudgetItem{{ID: 2, Priority: 1, Bytes: 5}, {ID: 1, Priority: 1, Bytes: 5}, {ID: 3, Priority: 2, Bytes: 8}}, 13)
	if len(got) != 2 || got[0].ID != 3 || got[1].ID != 1 {
		t.Fatalf("got=%+v", got)
	}
}
