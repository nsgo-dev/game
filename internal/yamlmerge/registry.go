// Package yamlmerge provides a generic keyed three-way merge engine for canonical YAML formats
// (prefabs, screens, state machines, cutscenes, materials, tilesets, data tables, string tables,
// project files, and other keyed YAML documents). Built-in format descriptors are registered by
// internal/yamlmerge/allformats (imported only by tooling packages such as internal/gamecli and
// pkg/editor) so runtime game binaries do not link merge-driver code or unused YAML encoders.
package yamlmerge

import (
	"cmp"
	"path"
	"slices"
	"strings"
	"sync"
)

// ListKeySpec describes how elements of a YAML sequence at Path are matched by identity during
// three-way merging.
type ListKeySpec struct {
	// Path is a dot-separated field path from the document root supporting "*" (any single
	// segment) and "**" (zero or more segments), such as "rows", "nodes", "nodes.**.children",
	// or "tracks.*.clips".
	Path string
	// Fields names the mapping keys whose scalar values form an element's identity key
	// (for example []string{"id"}, []string{"name"}, []string{"type"}, or composite
	// []string{"from", "to", "when"}).
	Fields []string
	// AltFields lists fallback key-field sets tried in order when Fields is absent on items
	// (for example data tables whose primary key column is "key" or "name" instead of "id").
	AltFields [][]string
	// Label is a short singular noun describing an item in this list for UI/diagnostics
	// (for example "row", "node", "state", "track", "clip", "tile", or "component").
	Label string
	// Sort orders surviving items deterministically by key (numerically when every key is
	// a base-10 integer, otherwise lexicographically). When false, surviving items preserve
	// ours's order with new entries from theirs inserted deterministically.
	Sort bool
}

// Format describes how a canonical YAML format is recognized, keyed, validated, and encoded.
type Format struct {
	// Name uniquely identifies the format (for example "prefab", "screen", "datatable").
	Name string
	// Priority breaks ties when multiple formats match the same path or content (higher wins).
	Priority int
	// Patterns lists slash-separated path patterns routed to this format (for example
	// "*.prefab.yaml", "*.prefab.yml", "game.yaml", "data/**/*.yaml").
	Patterns []string
	// MatchPath optionally overrides or extends Patterns for matching slash-separated paths.
	MatchPath func(relPath string) bool
	// MatchContent optionally inspects the parsed root YAML mapping to confirm or detect
	// the format when a file uses a generic .yaml/.yml suffix.
	MatchContent func(root map[string]any) bool
	// Lists declares how sequences at specific paths identify their elements by key.
	Lists []ListKeySpec
	// MapItemPaths names mapping paths whose direct entries are independently keyed items
	// (for example "components", "strings", "plurals", "animations"). Conflicts inside these
	// maps report scope "entry" and target "<mapPath>.<key>".
	MapItemPaths []string
	// VersionField names the integer schema version key merged monotonically (default "version").
	VersionField string
	// Canonicalize optionally parses, validates, and re-encodes a cleanly merged YAML document
	// using the format package's own parser and canonical encoder. Any error becomes a
	// validation conflict.
	Canonicalize func(data []byte) ([]byte, error)
}

var (
	regMu   sync.RWMutex
	formats []Format
)

// Register registers or replaces a Format by Name. Built-in formats are registered by
// internal/yamlmerge/allformats rather than runtime packages' init functions.
func Register(f Format) {
	if f.Name == "" {
		panic("yamlmerge: Register called with empty Format.Name")
	}
	if f.VersionField == "" {
		f.VersionField = "version"
	}
	regMu.Lock()
	defer regMu.Unlock()
	if i := slices.IndexFunc(formats, func(existing Format) bool { return existing.Name == f.Name }); i >= 0 {
		formats[i] = f
	} else {
		formats = append(formats, f)
	}
	slices.SortFunc(formats, func(a, b Format) int {
		if c := cmp.Compare(b.Priority, a.Priority); c != 0 {
			return c
		}
		return cmp.Compare(a.Name, b.Name)
	})
}

// Lookup returns a copy of the registered Format with name, if present.
func Lookup(name string) (*Format, bool) {
	regMu.RLock()
	defer regMu.RUnlock()
	for _, f := range formats {
		if f.Name == name {
			cp := f
			return &cp, true
		}
	}
	return nil, false
}

// RegisteredFormats returns a deterministic snapshot of all registered formats.
func RegisteredFormats() []Format {
	regMu.RLock()
	defer regMu.RUnlock()
	return slices.Clone(formats)
}

// IsRegisteredPath reports whether relPath matches any registered format's path patterns.
func IsRegisteredPath(relPath string) bool {
	if relPath == "" {
		return false
	}
	regMu.RLock()
	defer regMu.RUnlock()
	for _, f := range formats {
		if formatMatchesPath(&f, relPath) {
			return true
		}
	}
	return false
}

// Match selects the highest-priority registered Format matching relPath and/or the parsed root maps.
// It returns nil when no specialized format matches (in which case Merge uses generic keyed YAML rules).
func Match(relPath string, roots ...map[string]any) *Format {
	regMu.RLock()
	defer regMu.RUnlock()

	contentMatches := func(f *Format) bool {
		if f.MatchContent == nil {
			return true
		}
		checked := false
		for _, r := range roots {
			if len(r) == 0 {
				continue
			}
			checked = true
			if f.MatchContent(r) {
				return true
			}
		}
		return !checked
	}

	// Pass 1: path-matched formats (confirmed by MatchContent when provided).
	if relPath != "" {
		for _, f := range formats {
			if !formatMatchesPath(&f, relPath) {
				continue
			}
			if contentMatches(&f) {
				cp := f
				return &cp
			}
		}
	}

	// Pass 2: content-detected formats (for generic .yaml/.yml paths such as weapons.yaml or en.yaml).
	for _, f := range formats {
		if f.MatchContent == nil {
			continue
		}
		for _, r := range roots {
			if len(r) > 0 && f.MatchContent(r) {
				cp := f
				return &cp
			}
		}
	}

	return nil
}

func formatMatchesPath(f *Format, relPath string) bool {
	clean := strings.TrimPrefix(path.Clean(strings.ReplaceAll(relPath, `\`, "/")), "./")
	if f.MatchPath != nil && f.MatchPath(clean) {
		return true
	}
	lower := strings.ToLower(clean)
	base := path.Base(lower)
	for _, pat := range f.Patterns {
		lp := strings.ToLower(pat)
		if matchGlobPattern(lp, lower, base) {
			return true
		}
	}
	return false
}

// matchGlobPattern matches a gitattributes-style pattern against a slash-separated path and basename.
func matchGlobPattern(pattern, fullPath, baseName string) bool {
	if !strings.Contains(pattern, "/") {
		ok, _ := path.Match(pattern, baseName)
		return ok
	}
	// Handle patterns containing "**/" (matching zero or more intermediate directories).
	if strings.Contains(pattern, "**/") {
		parts := strings.Split(pattern, "**/")
		if len(parts) == 2 {
			prefix, suffix := parts[0], parts[1]
			if prefix != "" {
				// Match either anchored at root or nested inside a subdirectory (e.g. games/foo/data/weapons.yaml).
				if rest, ok := strings.CutPrefix(fullPath, prefix); ok {
					if matchTrailingGlob(suffix, rest) {
						return true
					}
				}
				if idx := strings.Index(fullPath, "/"+prefix); idx >= 0 {
					rest := fullPath[idx+1+len(prefix):]
					if matchTrailingGlob(suffix, rest) {
						return true
					}
				}
				return false
			}
			return matchTrailingGlob(suffix, fullPath)
		}
	}
	if ok, _ := path.Match(pattern, fullPath); ok {
		return true
	}
	// Also match when the pattern is anchored to a nested project directory (e.g. games/foo/data/weapons.yaml).
	for i := 0; i < len(fullPath); i++ {
		if fullPath[i] == '/' {
			if ok, _ := path.Match(pattern, fullPath[i+1:]); ok {
				return true
			}
		}
	}
	return false
}

func matchTrailingGlob(suffix, rel string) bool {
	if !strings.Contains(suffix, "/") {
		ok, _ := path.Match(suffix, path.Base(rel))
		return ok
	}
	if ok, _ := path.Match(suffix, rel); ok {
		return true
	}
	for i := 0; i < len(rel); i++ {
		if rel[i] == '/' {
			if ok, _ := path.Match(suffix, rel[i+1:]); ok {
				return true
			}
		}
	}
	return false
}

// matchFieldPath reports whether a dot-separated YAML field path matches specPath
// (supporting "*" for any single segment and "**" for zero or more segments).
func matchFieldPath(specPath, fieldPath string) bool {
	if specPath == fieldPath {
		return true
	}
	sp := strings.Split(specPath, ".")
	fp := strings.Split(fieldPath, ".")
	return matchSegments(sp, fp)
}

func matchSegments(pat, segs []string) bool {
	for len(pat) > 0 {
		switch pat[0] {
		case "**":
			if len(pat) == 1 {
				return true
			}
			for i := 0; i <= len(segs); i++ {
				if matchSegments(pat[1:], segs[i:]) {
					return true
				}
			}
			return false
		case "*":
			if len(segs) == 0 {
				return false
			}
			pat = pat[1:]
			segs = segs[1:]
		default:
			if len(segs) == 0 || pat[0] != segs[0] {
				return false
			}
			pat = pat[1:]
			segs = segs[1:]
		}
	}
	return len(segs) == 0
}
