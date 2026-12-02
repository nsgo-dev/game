package credits

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
)

// GeneratedContentFileName is the name of the generated-content disclosure summary game release writes beside CREDITS.md when a project ships generated assets (*.source.yaml).
const GeneratedContentFileName = "GENERATED_CONTENT.md"

// GeneratedContentMarkdown formats items as a deterministic Markdown disclosure summary (files, kind, generator, model, license, commercial use) ready for store AI-content disclosures.
func GeneratedContentMarkdown(items []GeneratedAssetLicense) []byte {
	sorted := slices.Clone(items)
	slices.SortStableFunc(sorted, func(a, b GeneratedAssetLicense) int {
		if c := strings.Compare(a.Asset, b.Asset); c != 0 {
			return c
		}
		return strings.Compare(a.SourcePath, b.SourcePath)
	})
	var b bytes.Buffer
	b.WriteString("# Generated Content Disclosure\n\n<!-- Generated from *.source.yaml sidecars. DO NOT EDIT. -->\n\n")
	if len(sorted) == 0 {
		b.WriteString("This release includes no generated assets.\n")
		return b.Bytes()
	}
	totalFiles := 0
	for _, it := range sorted {
		totalFiles += len(coveredFiles(it))
	}
	fmt.Fprintf(&b, "This release includes %d generated asset(s) covering %d file(s).\n\n", len(sorted), totalFiles)
	b.WriteString("| Files | Kind | Generator | Model | License | Commercial use |\n| --- | --- | --- | --- | --- | --- |\n")
	type genKey struct {
		generator string
		model     string
		license   string
	}
	counts := make(map[genKey]int)
	var keys []genKey
	for _, it := range sorted {
		files := coveredFiles(it)
		fileSpans := make([]string, len(files))
		for i, f := range files {
			fileSpans[i] = codeSpan(f, true)
		}
		kind := it.Kind
		if kind == "" {
			kind = "—"
		}
		model := it.Model
		if model == "" {
			model = "—"
		}
		lic := it.License
		if lic == "" {
			lic = "unknown"
		}
		comm := "no"
		if it.CommercialUse {
			comm = "yes"
		}
		fmt.Fprintf(&b, "| %s | %s | %s | %s | %s | %s |\n",
			strings.Join(fileSpans, ", "),
			escape(kind),
			escape(it.Generator),
			escape(model),
			escape(lic),
			comm,
		)
		k := genKey{generator: it.Generator, model: model, license: lic}
		if counts[k] == 0 {
			keys = append(keys, k)
		}
		counts[k]++
	}
	slices.SortFunc(keys, func(a, b genKey) int {
		if c := strings.Compare(a.generator, b.generator); c != 0 {
			return c
		}
		if c := strings.Compare(a.model, b.model); c != 0 {
			return c
		}
		return strings.Compare(a.license, b.license)
	})
	b.WriteString("\n## Generators and licenses\n\n| Generator | Model | License | Assets |\n| --- | --- | --- | --- |\n")
	for _, k := range keys {
		fmt.Fprintf(&b, "| %s | %s | %s | %d |\n", escape(k.generator), escape(k.model), licenseLink(k.license), counts[k])
	}
	return b.Bytes()
}

func coveredFiles(it GeneratedAssetLicense) []string {
	return it.CoveredFiles()
}

// WriteGeneratedContent writes GeneratedContentMarkdown(items) to GeneratedContentFileName in dir, creating dir when missing, and returns the file's path.
func WriteGeneratedContent(dir string, items []GeneratedAssetLicense) (string, error) {
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", fmt.Errorf("credits: %w", err)
	}
	name := filepath.Join(dir, GeneratedContentFileName)
	if err := os.WriteFile(name, GeneratedContentMarkdown(items), 0o644); err != nil {
		return "", fmt.Errorf("credits: %w", err)
	}
	return name, nil
}
