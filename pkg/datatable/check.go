package datatable

import (
	"errors"
	"io/fs"
	"path"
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

// CheckFS checks the .yaml and .yml data tables matched by r, returning problems
// in filesystem walk order. It reports the first problem per matching file and any
// errors walking fsys. It skips directories whose names start with a dot or an
// underscore, and directories named testdata. A nil or empty registry does no work.
func (r *Registry) CheckFS(fsys fs.FS) []Problem {
	if r == nil || len(r.entries) == 0 {
		return nil
	}
	var problems []Problem
	_ = fs.WalkDir(fsys, ".", func(file string, entry fs.DirEntry, err error) error {
		if err != nil {
			problems = append(problems, tableProblem(file, err))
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
		if rt := r.Match(file); rt != nil {
			if err := rt.checkFile(fsys, file); err != nil {
				problems = append(problems, tableProblem(file, err))
			}
		}
		return nil
	})
	return problems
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

func (rt *RowType) checkFile(fsys fs.FS, file string) error {
	data, err := fs.ReadFile(fsys, file)
	if err != nil {
		return err
	}
	doc, err := ParseDocument(file, data)
	if err != nil {
		return err
	}
	err = rt.ValidateDocument(file, doc)
	if cell, ok := err.(*CellError); ok {
		line, col := doc.cellErrorPosition(cell.Row-1, cell.Field, cell.Err)
		return cell.located(line, col, "", "")
	}
	return err
}
