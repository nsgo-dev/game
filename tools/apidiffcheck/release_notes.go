package main

import (
	"fmt"
	"os"
	"strings"
	"unicode/utf8"
)

const maxReleaseNotesAPIChars = 2000

// insertIntoReleaseNotes inserts the API compatibility summary under the
// "### Changed" heading of notesPath, creating "### Changed" at the end when
// absent. When the detailed diff exceeds maxReleaseNotesAPIChars, a compact
// per-package summary is inserted so the GitHub release body stays within its
// character limit.
func insertIntoReleaseNotes(notesPath, baseLabel string, res compareResult) error {
	data, err := os.ReadFile(notesPath)
	if err != nil {
		return fmt.Errorf("read release notes %s: %w", notesPath, err)
	}
	block := formatReleaseNotesSection(baseLabel, res, maxReleaseNotesAPIChars)
	updated := spliceUnderChangedHeading(string(data), block)
	if err := os.WriteFile(notesPath, []byte(updated), 0o644); err != nil {
		return fmt.Errorf("write release notes %s: %w", notesPath, err)
	}
	return nil
}

func formatReleaseNotesSection(baseLabel string, res compareResult, maxChars int) string {
	heading := "#### Exported API compatibility"
	if strings.TrimSpace(baseLabel) != "" {
		heading = fmt.Sprintf("#### Exported API compatibility (since %s)", strings.TrimSpace(baseLabel))
	}
	if !res.breaking {
		return heading + "\n\nNo incompatible exported API changes."
	}

	var detailed strings.Builder
	detailed.WriteString(heading)
	detailed.WriteString("\n")
	for _, entry := range res.entries {
		detailed.WriteString("\n##### ")
		detailed.WriteString(entry.heading())
		detailed.WriteString("\n\n")
		if entry.body != "" {
			detailed.WriteString(entry.body)
			detailed.WriteString("\n")
		}
		if strings.TrimSpace(entry.changes) != "" {
			if entry.body != "" {
				detailed.WriteString("\n")
			}
			detailed.WriteString("```text\n")
			detailed.WriteString(entry.changes)
			if !strings.HasSuffix(entry.changes, "\n") {
				detailed.WriteString("\n")
			}
			detailed.WriteString("```\n")
		}
	}
	full := strings.TrimRight(detailed.String(), "\n")
	if maxChars <= 0 || utf8.RuneCountInString(full) <= maxChars {
		return full
	}

	var compact strings.Builder
	compact.WriteString(heading)
	compact.WriteString("\n\n")
	for _, entry := range res.entries {
		compact.WriteString("- `")
		compact.WriteString(entry.path)
		compact.WriteString("`")
		if entry.movedTo != "" {
			compact.WriteString(" -> `")
			compact.WriteString(entry.movedTo)
			compact.WriteString("`")
		}
		compact.WriteString(" (")
		compact.WriteString(entry.status)
		compact.WriteString(", ")
		compact.WriteString(entry.label)
		compact.WriteString("): ")
		compact.WriteString(entry.summary())
		compact.WriteString("\n")
	}
	compact.WriteString("\n_Full API diff is attached to the release workflow summary._")
	return strings.TrimRight(compact.String(), "\n")
}

func spliceUnderChangedHeading(content, block string) string {
	content = strings.ReplaceAll(content, "\r\n", "\n")
	lines := strings.Split(content, "\n")
	changedIdx := -1
	for i, line := range lines {
		if strings.TrimSpace(line) == "### Changed" {
			changedIdx = i
			break
		}
	}
	if changedIdx < 0 {
		trimmed := strings.TrimRight(content, "\n")
		if trimmed == "" {
			return "### Changed\n\n" + block + "\n"
		}
		return trimmed + "\n\n### Changed\n\n" + block + "\n"
	}

	insertAt := len(lines)
	for i := changedIdx + 1; i < len(lines); i++ {
		trimmed := strings.TrimSpace(lines[i])
		if strings.HasPrefix(trimmed, "### ") || strings.HasPrefix(trimmed, "## ") || trimmed == "---" {
			insertAt = i
			break
		}
	}
	for insertAt > changedIdx+1 && strings.TrimSpace(lines[insertAt-1]) == "" {
		insertAt--
	}

	var out strings.Builder
	out.WriteString(strings.Join(lines[:insertAt], "\n"))
	out.WriteString("\n\n")
	out.WriteString(block)
	rest := strings.TrimLeft(strings.Join(lines[insertAt:], "\n"), "\n")
	if rest != "" {
		out.WriteString("\n\n")
		out.WriteString(rest)
	}
	result := out.String()
	if !strings.HasSuffix(result, "\n") {
		result += "\n"
	}
	return result
}
