package library

import (
	"context"
	"fmt"
	"path/filepath"
	"slices"
	"strings"
)

// Libraries are several libraries read together, in order, such as the ones a project's game.yaml lists: searching them merges their results, and looking up a name another library also lists is refused as ambiguous.
type Libraries []*Library

// PackMatch is a pack a search or lookup across Libraries found, with the library that lists it.
type PackMatch struct {
	// Library is the library whose index lists the pack, which Library.Fetch fetches it from.
	Library *Library
	// Entry is the pack's index entry.
	Entry Entry
}

// PluginMatch is a Go plugin a search or lookup across Libraries found, with the library that lists it.
type PluginMatch struct {
	// Library is the library whose index lists the plugin.
	Library *Library
	// Entry is the plugin's index entry.
	Entry PluginEntry
}

// AmbiguousError is returned by Libraries.Find and Libraries.FindPlugin when more than one library lists the name, so that a caller asks which one is meant rather than picking one silently.
type AmbiguousError struct {
	// Kind is "pack" or "plugin".
	Kind string
	// Name is the name looked up.
	Name string
	// Locations are the locations of the libraries that list the name, in the libraries' order.
	Locations []string
}

// Error names the kind and name looked up and the libraries that list it.
func (e *AmbiguousError) Error() string {
	return fmt.Sprintf("library: %s %q is listed by %d libraries (%s); name the one to use", e.Kind, e.Name, len(e.Locations), strings.Join(e.Locations, ", "))
}

// ProjectLocations returns the locations of the libraries a project in dir reads, in order: official first, unless libraries (a project.File's Libraries) names it, then each of libraries, a relative path resolved from dir. official is normally DefaultIndex.
func ProjectLocations(dir, official string, libraries []string) []string {
	out := make([]string, 0, len(libraries)+1)
	if !slices.Contains(libraries, official) {
		out = append(out, official)
	}
	for _, lib := range libraries {
		if lib != official && !isURL(lib) {
			lib = filepath.Join(dir, filepath.FromSlash(lib))
		}
		out = append(out, lib)
	}
	return out
}

// OpenAll opens the library at each location with Open, in order, and fails on the first that cannot be read. A location that opens the index an earlier one opened, such as a directory and the index.yaml in it, is read once, so that its names are not ambiguous with themselves.
func OpenAll(ctx context.Context, locations []string) (Libraries, error) {
	libs := make(Libraries, 0, len(locations))
	for _, loc := range locations {
		l, err := Open(ctx, loc)
		if err != nil {
			return nil, err
		}
		if slices.ContainsFunc(libs, func(o *Library) bool { return o.Location == l.Location }) {
			continue
		}
		libs = append(libs, l)
	}
	return libs, nil
}

// Search returns the packs every library's Index.Search finds for kind and query, sorted by name and, for a name several libraries list, in the libraries' order.
func (ls Libraries) Search(kind, query string) []PackMatch {
	var out []PackMatch
	for _, l := range ls {
		for _, e := range l.Index.Search(kind, query) {
			out = append(out, PackMatch{Library: l, Entry: e})
		}
	}
	slices.SortStableFunc(out, func(a, b PackMatch) int { return strings.Compare(a.Entry.Name, b.Entry.Name) })
	return out
}

// SearchPlugins returns the plugins every library's Index.SearchPlugins finds for query, sorted by name and, for a name several libraries list, in the libraries' order.
func (ls Libraries) SearchPlugins(query string) []PluginMatch {
	var out []PluginMatch
	for _, l := range ls {
		for _, e := range l.Index.SearchPlugins(query) {
			out = append(out, PluginMatch{Library: l, Entry: e})
		}
	}
	slices.SortStableFunc(out, func(a, b PluginMatch) int { return strings.Compare(a.Entry.Name, b.Entry.Name) })
	return out
}

// Find returns the pack called name and the library that lists it. It fails when no library lists it, and with an *AmbiguousError when more than one does.
func (ls Libraries) Find(name string) (PackMatch, error) {
	var found []PackMatch
	for _, l := range ls {
		if e, ok := l.Index.Find(name); ok {
			found = append(found, PackMatch{Library: l, Entry: e})
		}
	}
	switch len(found) {
	case 0:
		return PackMatch{}, fmt.Errorf("library: no pack %q in %s", name, ls.locations())
	case 1:
		return found[0], nil
	}
	locs := make([]string, len(found))
	for i, m := range found {
		locs[i] = m.Library.Location
	}
	return PackMatch{}, &AmbiguousError{Kind: "pack", Name: name, Locations: locs}
}

// FindPlugin returns the plugin called name and the library that lists it. It fails when no library lists it, and with an *AmbiguousError when more than one does.
func (ls Libraries) FindPlugin(name string) (PluginMatch, error) {
	var found []PluginMatch
	for _, l := range ls {
		if e, ok := l.Index.FindPlugin(name); ok {
			found = append(found, PluginMatch{Library: l, Entry: e})
		}
	}
	switch len(found) {
	case 0:
		return PluginMatch{}, fmt.Errorf("library: no plugin %q in %s", name, ls.locations())
	case 1:
		return found[0], nil
	}
	locs := make([]string, len(found))
	for i, m := range found {
		locs[i] = m.Library.Location
	}
	return PluginMatch{}, &AmbiguousError{Kind: "plugin", Name: name, Locations: locs}
}

// locations lists the libraries' locations for an error message.
func (ls Libraries) locations() string {
	locs := make([]string, len(ls))
	for i, l := range ls {
		locs[i] = l.Location
	}
	return strings.Join(locs, ", ")
}
