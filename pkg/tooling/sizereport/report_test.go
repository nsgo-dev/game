package sizereport

import "testing"

func TestReportBudget(t *testing.T) {
	r := Report{Kind: "web", TotalBytes: 120, BudgetBytes: 100, Packages: []Package{{Name: "game", Bytes: 120}}}
	if r.Passed() || r.OverBudget() == nil {
		t.Fatal("budget passed")
	}
	r.TotalBytes = 90
	if !r.Passed() || r.OverBudget() != nil {
		t.Fatal("budget failed")
	}
}
