package gameui

// CreditEntry describes one attribution shown by a Credits/About screen.
type CreditEntry struct{ Name, License, URL string }

// CreditsModel is a deterministic, render-neutral credits/about model.
type CreditsModel struct {
	Title, Version, Build string
	Entries               []CreditEntry
}

// Sorted returns a copy of the entries sorted by name; entries with the same name keep their order.
func (m CreditsModel) Sorted() []CreditEntry {
	o := append([]CreditEntry(nil), m.Entries...)
	for i := 1; i < len(o); i++ {
		for j := i; j > 0 && o[j].Name < o[j-1].Name; j-- {
			o[j], o[j-1] = o[j-1], o[j]
		}
	}
	return o
}
