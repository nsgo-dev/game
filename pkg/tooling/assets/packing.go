// Package assets is experimental: its API and documented formats may change in a minor release; see https://nsgo.games/docs/stability/.
//
// Package assets lays out a game's measured asset groups into the main package, named subpackages and remote files as a project's asset delivery settings place them, and checks the result against the delivery's byte caps, for deterministic export-time package reports.
package assets

import (
	"fmt"
	"sort"
	"strings"

	"github.com/nsgo-dev/game/pkg/project"
)

// File is one shipped asset with its byte size.
type File struct {
	Path  string
	Bytes int64
}

// Group is the measured output of one named asset group.
type Group struct {
	Name  string
	Files []File
}

// Package is one package in a deterministic delivery report.
type Package struct {
	Name  string
	Files []File
	Bytes int64
}

// Report is the package layout and cap evaluation for one export preset.
type Report struct {
	Main        Package
	Subpackages []Package
	Remote      []File
	TotalBytes  int64
	Violations  []string
}

// CapExceededError reports package limits with a deterministic report attached.
type CapExceededError struct{ Report Report }

// Error lists the report's violations.
func (e *CapExceededError) Error() string {
	return fmt.Sprintf("assets: package caps exceeded: %s", strings.Join(e.Report.Violations, "; "))
}

// Layout places each measured group according to delivery. Unmentioned groups stay in main. The files of each package and the remote files are sorted by path, and subpackages by name, so reports are stable across filesystem traversal order; the groups passed in are not modified. A subpackage may not be named main.
func Layout(delivery *project.AssetDelivery, groups []Group) (Report, error) {
	var out Report
	placements := map[string]string{}
	if delivery != nil {
		claim := func(g, where string) error {
			if g == "" {
				return fmt.Errorf("assets: empty delivery group in %s", where)
			}
			if prior, ok := placements[g]; ok {
				return fmt.Errorf("assets: group %q appears in both %s and %s", g, prior, where)
			}
			placements[g] = where
			return nil
		}
		for _, g := range delivery.Main {
			if err := claim(g, "main"); err != nil {
				return out, err
			}
		}
		subpackageNames := make([]string, 0, len(delivery.Subpackages))
		for name := range delivery.Subpackages {
			subpackageNames = append(subpackageNames, name)
		}
		sort.Strings(subpackageNames)
		for _, name := range subpackageNames {
			if name == "" || name == "main" {
				return out, fmt.Errorf("assets: subpackage name %q is reserved or empty", name)
			}
			gs := delivery.Subpackages[name]
			for _, g := range gs {
				if err := claim(g, "subpackage:"+name); err != nil {
					return out, err
				}
			}
		}
		for _, g := range delivery.Remote {
			if err := claim(g, "remote"); err != nil {
				return out, err
			}
		}
	}
	byName := map[string]Group{}
	for _, g := range groups {
		if g.Name == "" {
			return out, fmt.Errorf("assets: empty group name")
		}
		if _, ok := byName[g.Name]; ok {
			return out, fmt.Errorf("assets: duplicate group %q", g.Name)
		}
		// Copy the files so sorting them below leaves the caller's slices as they were.
		g.Files = append([]File(nil), g.Files...)
		byName[g.Name] = g
	}
	for name := range placements {
		if _, ok := byName[name]; !ok {
			return out, fmt.Errorf("assets: delivery references unknown group %q", name)
		}
	}
	names := make([]string, 0, len(byName))
	for name := range byName {
		names = append(names, name)
	}
	sort.Strings(names)
	packages := map[string]*Package{}
	for _, name := range names {
		g := byName[name]
		where := placements[name]
		if where == "" {
			where = "main"
		}
		if where == "remote" {
			out.Remote = append(out.Remote, g.Files...)
			continue
		}
		pkgName := "main"
		if strings.HasPrefix(where, "subpackage:") {
			pkgName = strings.TrimPrefix(where, "subpackage:")
		}
		p := packages[pkgName]
		if p == nil {
			p = &Package{Name: pkgName}
			packages[pkgName] = p
		}
		p.Files = append(p.Files, g.Files...)
	}
	for _, p := range packages {
		sortFiles(p.Files)
	}
	if mainPackage := packages["main"]; mainPackage != nil {
		out.Main = *mainPackage
	} else {
		out.Main.Name = "main"
	}
	for _, name := range sortedPackageNames(packages) {
		if name == "main" {
			continue
		}
		out.Subpackages = append(out.Subpackages, *packages[name])
	}
	sortFiles(out.Remote)
	for i := range out.Main.Files {
		out.Main.Bytes += max(out.Main.Files[i].Bytes, 0)
	}
	for i := range out.Subpackages {
		for _, f := range out.Subpackages[i].Files {
			out.Subpackages[i].Bytes += max(f.Bytes, 0)
		}
	}
	for _, f := range out.Remote {
		out.TotalBytes += max(f.Bytes, 0)
	}
	out.TotalBytes += out.Main.Bytes
	for _, p := range out.Subpackages {
		out.TotalBytes += p.Bytes
	}
	if delivery != nil && delivery.Caps != nil {
		if delivery.Caps.Main > 0 && out.Main.Bytes > delivery.Caps.Main {
			out.Violations = append(out.Violations, fmt.Sprintf("main is %d bytes over %d", out.Main.Bytes-delivery.Caps.Main, delivery.Caps.Main))
		}
		if delivery.Caps.Total > 0 && out.TotalBytes > delivery.Caps.Total {
			out.Violations = append(out.Violations, fmt.Sprintf("total is %d bytes over %d", out.TotalBytes-delivery.Caps.Total, delivery.Caps.Total))
		}
	}
	if len(out.Violations) > 0 {
		return out, &CapExceededError{Report: out}
	}
	return out, nil
}

// sortFiles orders files by path, and files with the same path, which two groups may both list, by size, so the order never depends on the order of the groups or of their files.
func sortFiles(files []File) {
	sort.Slice(files, func(i, j int) bool {
		if files[i].Path != files[j].Path {
			return files[i].Path < files[j].Path
		}
		return files[i].Bytes < files[j].Bytes
	})
}

func sortedPackageNames(m map[string]*Package) []string {
	out := make([]string, 0, len(m))
	for n := range m {
		out = append(out, n)
	}
	sort.Strings(out)
	return out
}
