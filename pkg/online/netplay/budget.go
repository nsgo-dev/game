package netplay

import "sort"

// BudgetItem is one changed entity candidate with relevance priority and encoded size.
type BudgetItem struct {
	ID       uint64
	Priority float32
	Bytes    int
}

// SelectBudget returns deterministic highest-priority items that fit bytes. Ties use entity ID.
func SelectBudget(items []BudgetItem, bytes int) []BudgetItem {
	if bytes <= 0 {
		return nil
	}
	cp := append([]BudgetItem(nil), items...)
	sort.SliceStable(cp, func(i, j int) bool {
		if cp[i].Priority != cp[j].Priority {
			return cp[i].Priority > cp[j].Priority
		}
		return cp[i].ID < cp[j].ID
	})
	out := make([]BudgetItem, 0, len(cp))
	used := 0
	for _, it := range cp {
		if it.Bytes < 0 || used+it.Bytes > bytes {
			continue
		}
		out = append(out, it)
		used += it.Bytes
	}
	return out
}
