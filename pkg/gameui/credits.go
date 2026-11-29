package gameui

// CreditEntry is one credited asset or third-party notice.
type CreditEntry struct{ Name, Author, License, URL string }

// Credits groups app version/build metadata and acknowledgements.
type Credits struct {
	// Title is the displayed game title.
	Title string
	// Version is the displayed app version.
	Version string
	// Build is an optional build identifier.
	Build string
	// Entries contains third-party acknowledgements.
	Entries []CreditEntry
}

// Valid reports whether the credits have the required title and version.
func (c Credits) Valid() bool { return c.Title != "" && c.Version != "" }

// Sorted returns a copy of the entries sorted by name; entries with the same name keep their order.
func (c Credits) Sorted() []CreditEntry {
	o := append([]CreditEntry(nil), c.Entries...)
	for i := 1; i < len(o); i++ {
		for j := i; j > 0 && o[j].Name < o[j-1].Name; j-- {
			o[j], o[j-1] = o[j-1], o[j]
		}
	}
	return o
}
