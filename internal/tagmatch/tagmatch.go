// Package tagmatch provides shared, allocation-free validation and hierarchical parent matching for dotted gameplay tag names.
package tagmatch

import "strings"

const (
	// MaxNameLength is the maximum byte length of a valid gameplay tag name.
	MaxNameLength = 256
	// MaxDepth is the maximum number of dot-separated segments in a valid gameplay tag name.
	MaxDepth = 32
)

// ValidName reports whether name is a valid dotted gameplay tag: 1 to MaxDepth
// dot-separated segments (at most MaxNameLength bytes total), each starting
// with an ASCII letter followed by ASCII letters, digits, '_' or '-'.
func ValidName(name string) bool {
	if len(name) == 0 || len(name) > MaxNameLength {
		return false
	}
	segments := 0
	segStart := true
	for i := 0; i < len(name); i++ {
		c := name[i]
		if c == '.' {
			if segStart {
				return false
			}
			segStart = true
			continue
		}
		if segStart {
			if !isLetter(c) {
				return false
			}
			segments++
			if segments > MaxDepth {
				return false
			}
			segStart = false
			continue
		}
		if !isSegChar(c) {
			return false
		}
	}
	return !segStart
}

func isLetter(c byte) bool {
	return (c >= 'A' && c <= 'Z') || (c >= 'a' && c <= 'z')
}

func isSegChar(c byte) bool {
	return isLetter(c) || (c >= '0' && c <= '9') || c == '_' || c == '-'
}

// Matches reports whether held matches query under gameplay-tag hierarchy:
// held equals query, or held is a descendant of query (starts with query
// followed by '.'). Both held and query must be non-empty.
func Matches(held, query string) bool {
	if held == "" || query == "" {
		return false
	}
	if held == query {
		return true
	}
	return len(held) > len(query) && held[len(query)] == '.' && strings.HasPrefix(held, query)
}

// HasTag reports whether any entry in held matches query under gameplay-tag hierarchy.
func HasTag(held []string, query string) bool {
	if query == "" {
		return false
	}
	for _, t := range held {
		if Matches(t, query) {
			return true
		}
	}
	return false
}

// Parent returns the immediate parent of name (everything before the last '.'),
// or "" when name has no '.'.
func Parent(name string) string {
	i := strings.LastIndexByte(name, '.')
	if i <= 0 {
		return ""
	}
	return name[:i]
}
