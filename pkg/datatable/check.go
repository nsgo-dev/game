package datatable

import (
	"errors"
	"fmt"
	"io/fs"
	"path"
	"reflect"
	"strings"

	"github.com/nsgo-dev/game/internal/projectwalk"
	"github.com/nsgo-dev/game/pkg/loaderr"
)

// Problem describes a file read or validation error from Registry.CheckFS.
type Problem struct {
	// File is the slash-separated path relative to the checked filesystem root.
	File string
	// Line and Column are 1-based, or zero if the location is unknown.
	Line, Column int
	// Message describes the problem without the file position.
	Message string
}

type checkedFile struct {
	file      string
	tableName string
	rt        *RowType
	doc       *Document
	problem   *Problem
}

type fsTableKeys struct {
	keys     keyIndex
	conflict error
}

// CheckFS checks the .yaml and .yml data tables matched by r, returning problems
// in filesystem walk order. It validates each file against its matched RowType
// and then checks cross-table `ref=<table>` columns across all matched tables
// using each table's registered name (or filename stem). It reports the first
// problem per matching file and any errors walking fsys. It skips directories
// whose names start with a dot or an underscore, and directories named testdata.
// A nil or empty registry does no work.
func (r *Registry) CheckFS(fsys fs.FS) []Problem {
	if r == nil || len(r.entries) == 0 {
		return nil
	}
	var checked []checkedFile
	tableKeys := make(map[string]*fsTableKeys)
	brokenTables := make(map[string]bool)

	_ = fs.WalkDir(fsys, ".", func(file string, entry fs.DirEntry, err error) error {
		if err != nil {
			p := tableProblem(file, err)
			checked = append(checked, checkedFile{file: file, problem: &p})
			return nil
		}
		if entry.IsDir() {
			if file != "." && projectwalk.SkipDir(entry.Name()) {
				return fs.SkipDir
			}
			return nil
		}
		ext := strings.ToLower(path.Ext(file))
		if ext != ".yaml" && ext != ".yml" {
			return nil
		}
		rt, explicitName := r.matchEntry(file)
		if rt == nil {
			return nil
		}
		tableName := explicitName
		if tableName == "" {
			tableName = defaultTableName(file)
		}
		doc, checkErr := rt.checkFileDoc(fsys, file)
		if checkErr != nil {
			p := tableProblem(file, checkErr)
			checked = append(checked, checkedFile{file: file, tableName: tableName, rt: rt, problem: &p})
			brokenTables[tableName] = true
			return nil
		}
		checked = append(checked, checkedFile{file: file, tableName: tableName, rt: rt, doc: doc})
		if rt.plan.key != nil {
			indexDocumentKeys(tableKeys, tableName, file, rt, doc)
		}
		return nil
	})

	var problems []Problem
	for i := range checked {
		cf := &checked[i]
		if cf.problem == nil && cf.rt != nil && len(cf.rt.plan.refs) > 0 {
			if err := checkDocumentReferences(cf, tableKeys, brokenTables); err != nil {
				p := tableProblem(cf.file, err)
				cf.problem = &p
			}
		}
		if cf.problem != nil {
			problems = append(problems, *cf.problem)
		}
	}
	return problems
}

func indexDocumentKeys(tableKeys map[string]*fsTableKeys, tableName, file string, rt *RowType, doc *Document) {
	entry := tableKeys[tableName]
	if entry == nil {
		entry = &fsTableKeys{keys: newKeyIndex(rt.plan.key)}
		tableKeys[tableName] = entry
	} else if entry.keys.field.typ != rt.plan.key.typ {
		if entry.conflict == nil {
			entry.conflict = fmt.Errorf("datatable: table %q has incompatible primary key types %v and %v", tableName, entry.keys.field.typ, rt.plan.key.typ)
		}
		return
	}
	keyField := rt.plan.key
	for rowIdx, row := range doc.rows {
		keyVal := reflect.Zero(keyField.typ).Interface()
		for _, c := range row.Cells {
			fb, ok := rt.plan.lookup(c.Key)
			if !ok || fb.pos != keyField.pos {
				continue
			}
			if decoded, err := decodeCell(file, rowIdx, c.Key, c.Value, fb); err == nil {
				keyVal = decoded.Interface()
			}
			break
		}
		entry.keys.rows[keyVal] = rowIdx
	}
}

func checkDocumentReferences(cf *checkedFile, tableKeys map[string]*fsTableKeys, brokenTables map[string]bool) error {
	for _, fb := range cf.rt.plan.refs {
		if brokenTables[fb.ref] {
			continue
		}
		target := tableKeys[fb.ref]
		if target == nil || target.keys.field == nil {
			return fmt.Errorf("datatable: %q column %q references %q, which needs a registered primary key", cf.tableName, fb.name, fb.ref)
		}
		if target.conflict != nil {
			return target.conflict
		}
		if typ := referenceType(fb.typ); typ != target.keys.field.typ {
			return fmt.Errorf("datatable: %q column %q references %q with Go type %v, want %v", cf.tableName, fb.name, fb.ref, typ, target.keys.field.typ)
		}
		for rowIdx, row := range cf.doc.rows {
			fieldName := fb.name
			fv := reflect.Zero(fb.typ)
			for _, c := range row.Cells {
				matched, ok := cf.rt.plan.lookup(c.Key)
				if !ok || matched.pos != fb.pos {
					continue
				}
				fieldName = c.Key
				decoded, err := decodeCell(cf.file, rowIdx, c.Key, c.Value, matched)
				if err != nil {
					return err
				}
				fv = decoded
				break
			}
			if ce := checkRefValue(cf.file, rowIdx, fieldName, fb.ref, fv, target.keys); ce != nil {
				line, col := cf.doc.cellErrorPosition(rowIdx, fieldName, ce.Err)
				return ce.located(line, col, "", "")
			}
		}
	}
	return nil
}

func checkRefValue(file string, row int, fieldName, refTable string, value reflect.Value, target keyIndex) *CellError {
	check := func(v reflect.Value) *CellError {
		key := v.Interface()
		if _, ok := target.lookup(key); ok {
			return nil
		}
		return &CellError{
			File: file, Row: row + 1, Field: fieldName, Value: fmt.Sprint(key),
			Err: fmt.Errorf("%w in table %q", ErrDanglingReference, refTable),
		}
	}
	if value.Kind() != reflect.Slice {
		return check(value)
	}
	for i := range value.Len() {
		if ce := check(value.Index(i)); ce != nil {
			return ce
		}
	}
	return nil
}

func tableProblem(file string, err error) Problem {
	p := Problem{File: file}
	if located, ok := loaderr.As(err); ok {
		p.Line, p.Column = located.Line, located.Column
		message := *located
		message.File, message.Line, message.Column = "", 0, 0
		p.Message = message.Error()
		return p
	}
	if pathErr, ok := errors.AsType[*fs.PathError](err); ok {
		err = pathErr.Err
	}
	p.Message = err.Error()
	return p
}

func (rt *RowType) checkFileDoc(fsys fs.FS, file string) (*Document, error) {
	data, err := fs.ReadFile(fsys, file)
	if err != nil {
		return nil, err
	}
	doc, err := ParseDocument(file, data)
	if err != nil {
		return nil, err
	}
	err = rt.ValidateDocument(file, doc)
	if cell, ok := err.(*CellError); ok {
		line, col := doc.cellErrorPosition(cell.Row-1, cell.Field, cell.Err)
		return nil, cell.located(line, col, "", "")
	}
	if err != nil {
		return nil, err
	}
	return doc, nil
}
