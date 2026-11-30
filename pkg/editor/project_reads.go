package editor

import (
	"context"
	"io"
	"io/fs"
	"path/filepath"
)

// sharedDirFS is os.DirFS(dir) for the editor's background readers, the problem check and the disk watcher, with every file and directory opened through openShared: on Windows a project file one of them is reading can still be renamed, replaced by an atomic save or deleted, which a file os.Open opened cannot.
type sharedDirFS string

// Open opens name, a slash-separated path inside the directory, as os.DirFS does.
func (dir sharedDirFS) Open(name string) (fs.File, error) {
	if !fs.ValidPath(name) {
		return nil, &fs.PathError{Op: "open", Path: name, Err: fs.ErrInvalid}
	}
	local, err := filepath.Localize(name)
	if err != nil {
		return nil, &fs.PathError{Op: "open", Path: name, Err: fs.ErrInvalid}
	}
	f, err := openShared(filepath.Join(string(dir), local))
	if err != nil {
		return nil, &fs.PathError{Op: "open", Path: name, Err: underlyingError(err)}
	}
	return f, nil
}

// underlyingError returns the error a *fs.PathError wraps, or err itself.
func underlyingError(err error) error {
	if pe, ok := err.(*fs.PathError); ok {
		return pe.Err
	}
	return err
}

// readFileShared reads the file at path as os.ReadFile does, opened through openShared.
func readFileShared(path string) ([]byte, error) {
	f, err := openShared(path)
	if err != nil {
		return nil, err
	}
	defer func() { _ = f.Close() }()
	return io.ReadAll(f)
}

// cancelFS refuses to open anything once ctx is done, so a problem check that holdProjectReads cancels stops at its next file instead of reading the rest of the project.
type cancelFS struct {
	fs.FS
	ctx context.Context
}

// Open opens name in the wrapped file system unless ctx is done.
func (c cancelFS) Open(name string) (fs.File, error) {
	if err := c.ctx.Err(); err != nil {
		return nil, &fs.PathError{Op: "open", Path: name, Err: err}
	}
	return c.FS.Open(name)
}

// holdProjectReads keeps the editor's background readers out of the project's files until release runs: it cancels a problem check under way, and waits for every check and disk-watcher scan still reading to close what it has open, while a check or scan that starts meanwhile waits for release. Windows refuses to rename or remove a directory while any file below it is open, whatever the share mode it was opened with, so an operation that moves or removes directories, such as MoveFile, its undo and redo, and installing or removing a pack, holds them first. Release starts the check again when it cancelled one. Call it on the editor's goroutine.
func (e *Editor) holdProjectReads() (release func()) {
	cancelled := e.cancelProblemCheckForHold()
	e.projectReads.Lock()
	return func() {
		e.projectReads.Unlock()
		if cancelled {
			e.CheckProblems()
		}
	}
}
