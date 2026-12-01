package main

import (
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"strings"
)

type deprecatedSet struct {
	pkgDeprecated bool
	symbols       map[string]bool
}

// allDeprecatedInRelease reports whether every incompatible change line in
// apidiff's -incompatible output refers to an identifier (or enclosing type or
// forwarding package) that carried a Deprecated: paragraph in lastReleaseRoot.
// Any unrecognized line, external package symbol, or added interface method
// fails closed and returns false.
func allDeprecatedInRelease(lastReleaseRoot, packagePath, changes string) (bool, error) {
	if strings.TrimSpace(lastReleaseRoot) == "" {
		return false, nil
	}
	set, ok, err := readDeprecatedSet(lastReleaseRoot, packagePath)
	if err != nil || !ok {
		return false, err
	}
	count := 0
	for _, raw := range strings.Split(changes, "\n") {
		line := strings.TrimSpace(raw)
		if line == "" {
			continue
		}
		count++
		body, ok := strings.CutPrefix(line, "- ")
		if !ok {
			return false, nil
		}
		subject, detail, ok := strings.Cut(body, ": ")
		if !ok {
			return false, nil
		}
		detail = strings.TrimSpace(detail)
		if detail == "added" || strings.HasPrefix(detail, "added ") {
			return false, nil
		}
		symbol, outerType, ok := normalizeApidiffSubject(subject)
		if !ok {
			return false, nil
		}
		if !set.allows(symbol, outerType) {
			return false, nil
		}
	}
	return count > 0, nil
}

// packageDeprecatedInRelease reports whether packagePath existed in
// lastReleaseRoot and carried a package-level Deprecated: doc comment
// paragraph.
func packageDeprecatedInRelease(lastReleaseRoot, packagePath string) (bool, error) {
	if strings.TrimSpace(lastReleaseRoot) == "" {
		return false, nil
	}
	set, ok, err := readDeprecatedSet(lastReleaseRoot, packagePath)
	if err != nil || !ok {
		return false, err
	}
	return set.pkgDeprecated, nil
}

func (s deprecatedSet) allows(symbol, outerType string) bool {
	if s.pkgDeprecated {
		return true
	}
	if outerType != "" && s.symbols[outerType] {
		return true
	}
	if s.symbols[symbol] {
		return true
	}
	if typeName, _, ok := strings.Cut(symbol, "."); ok && s.symbols[typeName] {
		return true
	}
	return false
}

// normalizeApidiffSubject parses the subject before ": " in an apidiff line
// into either "Ident" or "Type.Member" and an optional outer receiver type from
// ", method set of <Type>". External package prefixes (containing "/") return
// ok == false so checks fail closed.
func normalizeApidiffSubject(subject string) (symbol, outerType string, ok bool) {
	subject = strings.TrimSpace(subject)
	if subject == "" {
		return "", "", false
	}
	if base, rest, hasComma := strings.Cut(subject, ","); hasComma {
		subject = strings.TrimSpace(base)
		rest = strings.TrimSpace(rest)
		if ms, hasMS := strings.CutPrefix(rest, "method set of "); hasMS {
			outerType = cleanTypeName(ms)
		}
	}
	if strings.Contains(subject, "/") {
		return "", "", false
	}
	if strings.HasPrefix(subject, "(*") {
		end := strings.Index(subject, ").")
		if end < 0 {
			return "", "", false
		}
		recv := cleanTypeName(subject[2:end])
		member := strings.TrimSpace(subject[end+2:])
		if !isIdent(recv) || !isIdent(member) {
			return "", "", false
		}
		return recv + "." + member, outerType, true
	}
	if left, right, hasDot := strings.Cut(subject, "."); hasDot {
		if strings.Contains(right, ".") {
			return "", "", false
		}
		typeName := cleanTypeName(left)
		member := strings.TrimSpace(right)
		if !isIdent(typeName) || !isIdent(member) {
			return "", "", false
		}
		return typeName + "." + member, outerType, true
	}
	name := cleanTypeName(subject)
	if !isIdent(name) {
		return "", "", false
	}
	return name, outerType, true
}

func cleanTypeName(raw string) string {
	s := strings.TrimSpace(raw)
	if strings.HasPrefix(s, "(") && strings.HasSuffix(s, ")") {
		s = strings.TrimSpace(s[1 : len(s)-1])
	}
	s = strings.TrimPrefix(s, "*")
	if base, _, ok := strings.Cut(s, "["); ok {
		s = base
	}
	return strings.TrimSpace(s)
}

func isIdent(s string) bool {
	if s == "" {
		return false
	}
	for i, r := range s {
		isLetter := (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || r == '_'
		isDigit := r >= '0' && r <= '9'
		if i == 0 && !isLetter {
			return false
		}
		if !isLetter && !isDigit {
			return false
		}
	}
	return true
}

func readDeprecatedSet(root, packagePath string) (deprecatedSet, bool, error) {
	dir := packageDir(root, packagePath)
	entries, err := os.ReadDir(dir)
	if err != nil {
		if os.IsNotExist(err) {
			return deprecatedSet{}, false, nil
		}
		return deprecatedSet{}, false, fmt.Errorf("read last release package %s: %w", packagePath, err)
	}
	set := deprecatedSet{symbols: map[string]bool{}}
	fset := token.NewFileSet()
	foundGo := false
	for _, entry := range entries {
		name := entry.Name()
		if entry.IsDir() || !strings.HasSuffix(name, ".go") || strings.HasSuffix(name, "_test.go") {
			continue
		}
		foundGo = true
		f, err := parser.ParseFile(fset, filepath.Join(dir, name), nil, parser.ParseComments)
		if err != nil {
			return deprecatedSet{}, false, fmt.Errorf("parse %s in last release: %w", filepath.Join(packagePath, name), err)
		}
		if hasDeprecatedParagraph(f.Doc) {
			set.pkgDeprecated = true
		}
		collectDeprecatedDecls(f, set.symbols)
	}
	if !foundGo {
		return deprecatedSet{}, false, nil
	}
	return set, true, nil
}

func collectDeprecatedDecls(f *ast.File, symbols map[string]bool) {
	for _, decl := range f.Decls {
		switch d := decl.(type) {
		case *ast.FuncDecl:
			if !hasDeprecatedParagraph(d.Doc) {
				continue
			}
			if d.Recv == nil || len(d.Recv.List) == 0 {
				symbols[d.Name.Name] = true
				continue
			}
			if recv := exprTypeName(d.Recv.List[0].Type); recv != "" {
				symbols[recv+"."+d.Name.Name] = true
			}
		case *ast.GenDecl:
			genDeprecated := hasDeprecatedParagraph(d.Doc)
			for _, spec := range d.Specs {
				switch s := spec.(type) {
				case *ast.TypeSpec:
					if genDeprecated || hasDeprecatedParagraph(s.Doc) {
						symbols[s.Name.Name] = true
					}
					switch t := s.Type.(type) {
					case *ast.StructType:
						if t.Fields == nil {
							continue
						}
						for _, field := range t.Fields.List {
							if !hasDeprecatedParagraph(field.Doc) {
								continue
							}
							if len(field.Names) > 0 {
								for _, n := range field.Names {
									symbols[s.Name.Name+"."+n.Name] = true
								}
							} else if emb := exprTypeName(field.Type); emb != "" {
								symbols[s.Name.Name+"."+emb] = true
							}
						}
					case *ast.InterfaceType:
						if t.Methods == nil {
							continue
						}
						for _, method := range t.Methods.List {
							if !hasDeprecatedParagraph(method.Doc) {
								continue
							}
							for _, n := range method.Names {
								symbols[s.Name.Name+"."+n.Name] = true
							}
						}
					}
				case *ast.ValueSpec:
					if !genDeprecated && !hasDeprecatedParagraph(s.Doc) {
						continue
					}
					for _, n := range s.Names {
						symbols[n.Name] = true
					}
				}
			}
		}
	}
}

func exprTypeName(expr ast.Expr) string {
	switch e := expr.(type) {
	case *ast.Ident:
		return e.Name
	case *ast.StarExpr:
		return exprTypeName(e.X)
	case *ast.IndexExpr:
		return exprTypeName(e.X)
	case *ast.IndexListExpr:
		return exprTypeName(e.X)
	case *ast.SelectorExpr:
		return e.Sel.Name
	default:
		return ""
	}
}

// hasDeprecatedParagraph reports whether doc contains a paragraph beginning
// with "Deprecated:", following Go's deprecation doc comment convention.
func hasDeprecatedParagraph(doc *ast.CommentGroup) bool {
	if doc == nil {
		return false
	}
	startOfParagraph := true
	for _, line := range strings.Split(doc.Text(), "\n") {
		trimmed := strings.TrimSpace(line)
		if trimmed == "" {
			startOfParagraph = true
			continue
		}
		if startOfParagraph && strings.HasPrefix(trimmed, "Deprecated:") {
			return true
		}
		startOfParagraph = false
	}
	return false
}
