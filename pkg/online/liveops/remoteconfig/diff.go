package remoteconfig

import (
	"fmt"
	"reflect"
	"slices"
	"strings"
)

// ChangeKind classifies one entry in a DiffResult.
type ChangeKind string

const (
	ChangeAdded   ChangeKind = "added"
	ChangeRemoved ChangeKind = "removed"
	ChangeChanged ChangeKind = "changed"
)

// ItemChange describes an addition, removal or modification of a named config item.
type ItemChange struct {
	Kind    ChangeKind
	ID      string
	Summary string
}

// DiffResult summarizes the semantic differences between two remoteconfig Documents,
// ignoring signature text so comparing unsigned and signed revisions focuses on config behavior.
type DiffResult struct {
	SerialChanged        bool
	OldSerial            int64
	NewSerial            int64
	MinAppVersionChanged bool
	OldMinAppVersion     *MinAppVersion
	NewMinAppVersion     *MinAppVersion
	Keys                 []ItemChange
	Rules                []ItemChange
	Experiments          []ItemChange
}

// Empty reports whether before and after have identical configuration semantics.
func (d DiffResult) Empty() bool {
	return !d.SerialChanged &&
		!d.MinAppVersionChanged &&
		len(d.Keys) == 0 &&
		len(d.Rules) == 0 &&
		len(d.Experiments) == 0
}

// Diff computes a deterministic semantic diff from before to after.
func Diff(before, after *Document) DiffResult {
	var out DiffResult
	if before == nil {
		before = &Document{}
	}
	if after == nil {
		after = &Document{}
	}
	if before.Serial != after.Serial {
		out.SerialChanged = true
		out.OldSerial = before.Serial
		out.NewSerial = after.Serial
	}
	if !reflect.DeepEqual(before.MinAppVersion, after.MinAppVersion) {
		out.MinAppVersionChanged = true
		if before.MinAppVersion != nil {
			cp := *before.MinAppVersion
			cp.Platforms = append([]PlatformMinVersion(nil), before.MinAppVersion.Platforms...)
			out.OldMinAppVersion = &cp
		}
		if after.MinAppVersion != nil {
			cp := *after.MinAppVersion
			cp.Platforms = append([]PlatformMinVersion(nil), after.MinAppVersion.Platforms...)
			out.NewMinAppVersion = &cp
		}
	}

	// Keys
	oldKeys := make(map[string]Key, len(before.Keys))
	for _, k := range before.Keys {
		oldKeys[k.Name] = k
	}
	newKeys := make(map[string]Key, len(after.Keys))
	for _, k := range after.Keys {
		newKeys[k.Name] = k
	}
	for _, k := range after.Keys {
		prev, existed := oldKeys[k.Name]
		if !existed {
			out.Keys = append(out.Keys, ItemChange{
				Kind:    ChangeAdded,
				ID:      k.Name,
				Summary: fmt.Sprintf("type=%s default=%v", k.Type, k.Default),
			})
			continue
		}
		if prev.Type != k.Type || !reflect.DeepEqual(prev.Default, k.Default) || prev.Description != k.Description {
			out.Keys = append(out.Keys, ItemChange{
				Kind:    ChangeChanged,
				ID:      k.Name,
				Summary: fmt.Sprintf("%s(%v) -> %s(%v)", prev.Type, prev.Default, k.Type, k.Default),
			})
		}
	}
	for _, k := range before.Keys {
		if _, exists := newKeys[k.Name]; !exists {
			out.Keys = append(out.Keys, ItemChange{
				Kind:    ChangeRemoved,
				ID:      k.Name,
				Summary: fmt.Sprintf("type=%s default=%v", k.Type, k.Default),
			})
		}
	}

	// Rules (order matters because rules are first-match-wins)
	oldRules := make(map[string]struct {
		idx  int
		rule Rule
	}, len(before.Rules))
	for i, r := range before.Rules {
		oldRules[r.ID] = struct {
			idx  int
			rule Rule
		}{idx: i, rule: r}
	}
	newRules := make(map[string]Rule, len(after.Rules))
	for _, r := range after.Rules {
		newRules[r.ID] = r
	}
	for i, r := range after.Rules {
		prev, existed := oldRules[r.ID]
		if !existed {
			out.Rules = append(out.Rules, ItemChange{
				Kind:    ChangeAdded,
				ID:      r.ID,
				Summary: fmt.Sprintf("overrides=%s", sortedMapKeys(r.Values)),
			})
			continue
		}
		var reasons []string
		if prev.idx != i {
			reasons = append(reasons, fmt.Sprintf("order %d -> %d", prev.idx, i))
		}
		if !reflect.DeepEqual(prev.rule.When, r.When) {
			reasons = append(reasons, "condition changed")
		}
		if !reflect.DeepEqual(prev.rule.Values, r.Values) {
			reasons = append(reasons, fmt.Sprintf("values %s -> %s", formatValues(prev.rule.Values), formatValues(r.Values)))
		}
		if len(reasons) > 0 {
			out.Rules = append(out.Rules, ItemChange{
				Kind:    ChangeChanged,
				ID:      r.ID,
				Summary: strings.Join(reasons, "; "),
			})
		}
	}
	for _, r := range before.Rules {
		if _, exists := newRules[r.ID]; !exists {
			out.Rules = append(out.Rules, ItemChange{
				Kind:    ChangeRemoved,
				ID:      r.ID,
				Summary: fmt.Sprintf("overrides=%s", sortedMapKeys(r.Values)),
			})
		}
	}

	// Experiments
	oldExps := make(map[string]Experiment, len(before.Experiments))
	for _, e := range before.Experiments {
		oldExps[e.ID] = e
	}
	newExps := make(map[string]Experiment, len(after.Experiments))
	for _, e := range after.Experiments {
		newExps[e.ID] = e
	}
	for _, e := range after.Experiments {
		prev, existed := oldExps[e.ID]
		if !existed {
			out.Experiments = append(out.Experiments, ItemChange{
				Kind:    ChangeAdded,
				ID:      e.ID,
				Summary: formatVariants(e.Variants),
			})
			continue
		}
		var reasons []string
		if prev.Salt != e.Salt {
			reasons = append(reasons, fmt.Sprintf("salt %q -> %q", prev.Salt, e.Salt))
		}
		if !reflect.DeepEqual(prev.When, e.When) {
			reasons = append(reasons, "eligibility changed")
		}
		if !prev.Start.Equal(e.Start) || !prev.End.Equal(e.End) || prev.Event != e.Event {
			reasons = append(reasons, "window changed")
		}
		if !reflect.DeepEqual(prev.Variants, e.Variants) {
			reasons = append(reasons, fmt.Sprintf("variants %s -> %s", formatVariants(prev.Variants), formatVariants(e.Variants)))
		}
		if len(reasons) > 0 {
			out.Experiments = append(out.Experiments, ItemChange{
				Kind:    ChangeChanged,
				ID:      e.ID,
				Summary: strings.Join(reasons, "; "),
			})
		}
	}
	for _, e := range before.Experiments {
		if _, exists := newExps[e.ID]; !exists {
			out.Experiments = append(out.Experiments, ItemChange{
				Kind:    ChangeRemoved,
				ID:      e.ID,
				Summary: formatVariants(e.Variants),
			})
		}
	}

	return out
}

// Format renders a deterministic human-readable summary of d.
func (d DiffResult) Format() string {
	if d.Empty() {
		return "no changes\n"
	}
	var b strings.Builder
	if d.SerialChanged {
		fmt.Fprintf(&b, "~ serial: %d -> %d\n", d.OldSerial, d.NewSerial)
	}
	if d.MinAppVersionChanged {
		fmt.Fprintf(&b, "~ minAppVersion: %s -> %s\n", formatMinApp(d.OldMinAppVersion), formatMinApp(d.NewMinAppVersion))
	}
	writeSection(&b, "keys", d.Keys)
	writeSection(&b, "rules", d.Rules)
	writeSection(&b, "experiments", d.Experiments)
	return b.String()
}

func writeSection(b *strings.Builder, label string, items []ItemChange) {
	if len(items) == 0 {
		return
	}
	fmt.Fprintf(b, "%s:\n", label)
	for _, item := range items {
		prefix := "~"
		switch item.Kind {
		case ChangeAdded:
			prefix = "+"
		case ChangeRemoved:
			prefix = "-"
		}
		fmt.Fprintf(b, "  %s %s: %s\n", prefix, item.ID, item.Summary)
	}
}

func formatMinApp(m *MinAppVersion) string {
	if m == nil {
		return "<none>"
	}
	if m.StoreURL != "" {
		return fmt.Sprintf("%s (%s)", m.Version, m.StoreURL)
	}
	return m.Version
}

func sortedMapKeys(m map[string]any) string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	slices.Sort(keys)
	return strings.Join(keys, ",")
}

func formatValues(m map[string]any) string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	slices.Sort(keys)
	parts := make([]string, len(keys))
	for i, k := range keys {
		parts[i] = fmt.Sprintf("%s=%v", k, m[k])
	}
	return "{" + strings.Join(parts, ", ") + "}"
}

func formatVariants(vs []Variant) string {
	parts := make([]string, len(vs))
	for i, v := range vs {
		parts[i] = fmt.Sprintf("%s:%d", v.ID, v.Weight)
	}
	return "[" + strings.Join(parts, ", ") + "]"
}
