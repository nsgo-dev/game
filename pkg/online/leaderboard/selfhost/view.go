package selfhost

import "sort"

// view is one period of a board as one viewer sees it: every entry but those of the accounts hidden from the viewer, ranked among themselves, so the ranks below a hidden account close up. An account is never hidden from itself.
type view struct {
	idx *index
	// skip holds the hidden accounts that have an entry in the period, and ranks their ranks on the whole period, ascending; both are empty when nothing is hidden from the viewer.
	skip  map[string]bool
	ranks []int
}

// newView returns the period idx, which may be nil, as filter sees it; an empty Viewer sees what any player does, and IncludeHidden sees every entry, as an operator does.
func newView(idx *index, hidden map[string]Hidden, filter RankFilter) view {
	v := view{idx: idx}
	if idx == nil || filter.IncludeHidden || len(hidden) == 0 {
		return v
	}
	for account, h := range hidden {
		if account == filter.Viewer || (!filter.Now.IsZero() && !h.Active(filter.Now)) {
			continue
		}
		if r := idx.rank(account); r != 0 {
			if v.skip == nil {
				v.skip = map[string]bool{}
			}
			v.skip[account] = true
			v.ranks = append(v.ranks, r)
		}
	}
	sort.Ints(v.ranks)
	return v
}

// total returns how many entries the viewer sees.
func (v view) total() int {
	if v.idx == nil {
		return 0
	}
	return v.idx.n - len(v.ranks)
}

// get returns the account's entry and its rank as the viewer sees them, and false when the account has no entry or is hidden from the viewer.
func (v view) get(account string) (Entry, bool) {
	if v.idx == nil || v.skip[account] {
		return Entry{}, false
	}
	e, ok := v.idx.get(account)
	if !ok {
		return Entry{}, false
	}
	r := v.idx.rank(account)
	return e.public(r - sort.SearchInts(v.ranks, r)), true
}

// window returns up to limit entries from the viewer's rank first on.
func (v view) window(first, limit int) []Entry {
	if v.idx == nil || len(v.ranks) == 0 {
		if v.idx == nil {
			return []Entry{}
		}
		return v.idx.window(first, limit)
	}
	out := make([]Entry, 0)
	if first < 1 {
		first = 1
	}
	if limit <= 0 || first > v.total() {
		return out
	}
	// The entry at the viewer's rank first sits further down the period by the hidden entries above it.
	pos := first
	for _, h := range v.ranks {
		if h > pos {
			break
		}
		pos++
	}
	for nd, rank := v.idx.at(pos), first; nd != nil && len(out) < limit; nd = nd.next[0].to {
		if v.skip[nd.e.account] {
			continue
		}
		out = append(out, nd.e.public(rank))
		rank++
	}
	return out
}
