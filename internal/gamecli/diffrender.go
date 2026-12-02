package gamecli

import (
	"fmt"
	"io"
	"strings"

	"go.yaml.in/yaml/v3"
)

// writeDiffReport writes report in format: text, markdown or yaml.
func writeDiffReport(w io.Writer, report *diffReport, format string) error {
	switch format {
	case "markdown":
		writeDiffMarkdown(w, report)
	case "yaml":
		return writeDiffYAML(w, report)
	default:
		writeDiffText(w, report)
	}
	return nil
}

// writeDiffText writes the plain text report: one section per file, with one line per changed field, object or row.
func writeDiffText(w io.Writer, report *diffReport) {
	for _, f := range report.Files {
		fmt.Fprintf(w, "%s\n", f.Path)
		if f.OldPath != "" {
			fmt.Fprintf(w, "  renamed from %s\n", f.OldPath)
		}
		fmt.Fprintf(w, "  %s\n", f.Kind)
		if f.Err != "" {
			fmt.Fprintf(w, "    error: %s\n", f.Err)
			continue
		}
		if f.Status == "added" || f.Status == "removed" {
			fmt.Fprintf(w, "    %s\n", f.Status)
		}
		if f.Note != "" {
			fmt.Fprintf(w, "    %s\n", f.Note)
		}
		if f.Status == "changed" && f.Note == "" && len(f.Fields) == 0 && len(f.Objects) == 0 && len(f.Rows) == 0 {
			fmt.Fprintln(w, "    changed")
		}
		for _, field := range f.Fields {
			writeTextField(w, "    ", field)
		}
		for _, obj := range f.Objects {
			fmt.Fprintf(w, "    object %s", obj.ID)
			if obj.Name != "" && obj.Name != obj.ID {
				fmt.Fprintf(w, " (%s)", obj.Name)
			}
			if obj.Layer != "" {
				fmt.Fprintf(w, " layer %s", obj.Layer)
			}
			if obj.Parent != "" {
				fmt.Fprintf(w, " parent %s", obj.Parent)
			}
			fmt.Fprintln(w)
			if obj.Kind == "added" || obj.Kind == "removed" {
				fmt.Fprintf(w, "      %s\n", obj.Kind)
				continue
			}
			for _, field := range obj.Fields {
				writeTextField(w, "      ", field)
			}
		}
		for _, row := range f.Rows {
			fmt.Fprintf(w, "    row %s\n", row.Key)
			if row.Kind == "added" || row.Kind == "removed" {
				fmt.Fprintf(w, "      %s\n", row.Kind)
				continue
			}
			for _, cell := range row.Cells {
				writeTextField(w, "      ", diffField{Path: cell.Column, Before: cell.Before, After: cell.After})
			}
		}
	}
}

// writeTextField writes one changed field as "~ path: before → after", "+ path: value" or "- path: value".
func writeTextField(w io.Writer, indent string, field diffField) {
	switch {
	case field.Before != nil && field.After != nil:
		fmt.Fprintf(w, "%s~ %s: %s → %s\n", indent, field.Path, *field.Before, *field.After)
	case field.After != nil:
		fmt.Fprintf(w, "%s+ %s: %s\n", indent, field.Path, *field.After)
	case field.Before != nil:
		fmt.Fprintf(w, "%s- %s: %s\n", indent, field.Path, *field.Before)
	}
}

// writeDiffMarkdown writes the Markdown report suitable for a pull request comment.
func writeDiffMarkdown(w io.Writer, report *diffReport) {
	rangeText := diffRangeMarkdown(report)
	if len(report.Files) == 0 {
		fmt.Fprintf(w, "No scene, prefab or data table changes%s.\n", rangeText)
		return
	}
	fmt.Fprintf(w, "## Scene, prefab and data table changes%s\n\n", rangeText)
	for _, f := range report.Files {
		fmt.Fprintf(w, "### %s (%s)\n\n", codeSpan(f.Path), f.Kind)
		if f.OldPath != "" {
			fmt.Fprintf(w, "Renamed from %s.\n\n", codeSpan(f.OldPath))
		}
		if f.Err != "" {
			fmt.Fprintf(w, "Could not compare: %s\n\n", mdEscape(f.Err))
			continue
		}
		if f.Status == "added" || f.Status == "removed" {
			fmt.Fprintf(w, "The file was %s.\n\n", f.Status)
		}
		if f.Note != "" {
			fmt.Fprintf(w, "%s.\n\n", capitalizeFirst(f.Note))
		}
		var lines []string
		for _, field := range f.Fields {
			lines = append(lines, "- "+markdownDiffField(field))
		}
		for _, obj := range f.Objects {
			header := fmt.Sprintf("**%s** %s", obj.Kind, codeSpan(obj.ID))
			var details []string
			if obj.Name != "" && obj.Name != obj.ID {
				details = append(details, mdEscape(obj.Name))
			}
			if obj.Layer != "" {
				details = append(details, "layer "+codeSpan(obj.Layer))
			}
			if obj.Parent != "" {
				details = append(details, "parent "+codeSpan(obj.Parent))
			}
			if len(details) > 0 {
				header += " (" + strings.Join(details, ", ") + ")"
			}
			lines = append(lines, "- "+header)
			for _, field := range obj.Fields {
				lines = append(lines, "  - "+markdownDiffField(field))
			}
		}
		for _, row := range f.Rows {
			header := fmt.Sprintf("**%s** row %s", row.Kind, codeSpan(row.Key))
			lines = append(lines, "- "+header)
			for _, cell := range row.Cells {
				lines = append(lines, "  - "+markdownDiffField(diffField{Path: cell.Column, Before: cell.Before, After: cell.After}))
			}
		}
		for _, line := range lines {
			fmt.Fprintln(w, line)
		}
		if len(lines) == 0 && f.Status == "changed" {
			fmt.Fprintln(w, "- Contents changed.")
		}
		fmt.Fprintln(w)
	}
}

// diffRangeMarkdown names the two sides of the comparison for a Markdown heading.
func diffRangeMarkdown(report *diffReport) string {
	switch {
	case report.Base == "":
		return ""
	case report.Head == "worktree":
		return " between " + codeSpan(report.Base) + " and the working tree"
	default:
		return " between " + codeSpan(report.Base) + " and " + codeSpan(report.Head)
	}
}

// markdownDiffField writes one changed field as "`path`: before → after", with (unset) for an absent side.
func markdownDiffField(field diffField) string {
	before, after := "(unset)", "(unset)"
	if field.Before != nil {
		before = codeSpan(*field.Before)
	}
	if field.After != nil {
		after = codeSpan(*field.After)
	}
	return codeSpan(field.Path) + ": " + before + " → " + after
}

func capitalizeFirst(s string) string {
	if s == "" {
		return s
	}
	return strings.ToUpper(s[:1]) + s[1:]
}

// diffYAMLDocument is the -format yaml report, a versioned deterministic document.
type diffYAMLDocument struct {
	Version int            `yaml:"version"`
	Base    string         `yaml:"base,omitempty"`
	Head    string         `yaml:"head,omitempty"`
	Files   []diffYAMLFile `yaml:"files"`
}

// diffYAMLFile is one file of the YAML report.
type diffYAMLFile struct {
	Path    string           `yaml:"path"`
	OldPath string           `yaml:"oldPath,omitempty"`
	Kind    string           `yaml:"kind"`
	Status  string           `yaml:"status"`
	Note    string           `yaml:"note,omitempty"`
	Error   string           `yaml:"error,omitempty"`
	Fields  []diffYAMLField  `yaml:"fields,omitempty"`
	Objects []diffYAMLObject `yaml:"objects,omitempty"`
	Rows    []diffYAMLRow    `yaml:"rows,omitempty"`
}

// diffYAMLField is one changed field of the YAML report.
type diffYAMLField struct {
	Path   string  `yaml:"path"`
	Before *string `yaml:"before,omitempty"`
	After  *string `yaml:"after,omitempty"`
}

// diffYAMLObject is one changed scene object of the YAML report.
type diffYAMLObject struct {
	ID        string          `yaml:"id"`
	Name      string          `yaml:"name,omitempty"`
	Kind      string          `yaml:"kind"`
	Layer     string          `yaml:"layer,omitempty"`
	OldLayer  string          `yaml:"oldLayer,omitempty"`
	Parent    string          `yaml:"parent,omitempty"`
	OldParent string          `yaml:"oldParent,omitempty"`
	Fields    []diffYAMLField `yaml:"fields,omitempty"`
}

// diffYAMLRow is one changed data table row of the YAML report.
type diffYAMLRow struct {
	Key   string         `yaml:"key"`
	Kind  string         `yaml:"kind"`
	Cells []diffYAMLCell `yaml:"cells,omitempty"`
}

// diffYAMLCell is one changed data table cell of the YAML report.
type diffYAMLCell struct {
	Column string  `yaml:"column"`
	Before *string `yaml:"before,omitempty"`
	After  *string `yaml:"after,omitempty"`
}

// writeDiffYAML writes the report as a version 1 deterministic YAML document for tools.
func writeDiffYAML(w io.Writer, report *diffReport) error {
	out := diffYAMLDocument{Version: 1, Base: report.Base, Head: report.Head, Files: make([]diffYAMLFile, 0, len(report.Files))}
	for _, f := range report.Files {
		file := diffYAMLFile{
			Path:    f.Path,
			OldPath: f.OldPath,
			Kind:    f.Kind,
			Status:  f.Status,
			Note:    f.Note,
			Error:   f.Err,
		}
		for _, field := range f.Fields {
			file.Fields = append(file.Fields, diffYAMLField(field))
		}
		for _, obj := range f.Objects {
			yamlObj := diffYAMLObject{
				ID:        obj.ID,
				Name:      obj.Name,
				Kind:      obj.Kind,
				Layer:     obj.Layer,
				OldLayer:  obj.OldLayer,
				Parent:    obj.Parent,
				OldParent: obj.OldParent,
			}
			for _, field := range obj.Fields {
				yamlObj.Fields = append(yamlObj.Fields, diffYAMLField(field))
			}
			file.Objects = append(file.Objects, yamlObj)
		}
		for _, row := range f.Rows {
			yamlRow := diffYAMLRow{Key: row.Key, Kind: row.Kind}
			for _, cell := range row.Cells {
				yamlRow.Cells = append(yamlRow.Cells, diffYAMLCell(cell))
			}
			file.Rows = append(file.Rows, yamlRow)
		}
		out.Files = append(out.Files, file)
	}
	enc := yaml.NewEncoder(w)
	enc.SetIndent(2)
	if err := enc.Encode(&out); err != nil {
		_ = enc.Close()
		return fmt.Errorf("game diff: write yaml: %w", err)
	}
	return enc.Close()
}
