package modding

import (
	"archive/zip"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

// PackDir validates mod.yaml and writes a deterministic zip containing every
// regular non-hidden file below src with mod.yaml at the archive root. Files
// are sorted in byte order and timestamps are zeroed. Any symlink inside src
// or any output path inside src is refused with [ErrUnsafePath].
func PackDir(src, dst string) error {
	absSrc, err := filepath.Abs(src)
	if err != nil {
		return err
	}
	absDst, err := filepath.Abs(dst)
	if err != nil {
		return err
	}
	if relDst, err := filepath.Rel(absSrc, absDst); err == nil && relDst != ".." && !strings.HasPrefix(relDst, ".."+string(filepath.Separator)) {
		return fmt.Errorf("%w: output archive %q cannot be inside mod directory %q", ErrUnsafePath, dst, src)
	}
	if realSrc, err := filepath.EvalSymlinks(absSrc); err == nil {
		if realParent, err := filepath.EvalSymlinks(filepath.Dir(absDst)); err == nil {
			realDst := filepath.Join(realParent, filepath.Base(absDst))
			if relDst, err := filepath.Rel(realSrc, realDst); err == nil && relDst != ".." && !strings.HasPrefix(relDst, ".."+string(filepath.Separator)) {
				return fmt.Errorf("%w: output archive %q cannot be inside mod directory %q", ErrUnsafePath, dst, src)
			}
		}
	}

	root, err := os.OpenRoot(absSrc)
	if err != nil {
		return err
	}
	defer root.Close()

	data, err := root.ReadFile(ManifestFile)
	if err != nil {
		return err
	}
	manifest, err := ParseManifest(data)
	if err != nil {
		return err
	}
	if err := validateModFiles(root.FS(), manifest, ManifestFile, data); err != nil {
		return err
	}

	var names []string
	err = filepath.WalkDir(absSrc, func(p string, d fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if d.Type()&os.ModeSymlink != 0 {
			return ErrUnsafePath
		}
		if d.IsDir() {
			if p != absSrc && strings.HasPrefix(d.Name(), ".") {
				return filepath.SkipDir
			}
			return nil
		}
		if !d.Type().IsRegular() || strings.HasPrefix(d.Name(), ".") {
			return nil
		}
		rel, e := filepath.Rel(absSrc, p)
		if e != nil {
			return e
		}
		rel = filepath.ToSlash(rel)
		if !fs.ValidPath(rel) || strings.HasPrefix(rel, ".") {
			return nil
		}
		names = append(names, rel)
		return nil
	})
	if err != nil {
		return err
	}
	sort.Strings(names)

	if parent := filepath.Dir(absDst); parent != "." && parent != "" {
		if err := os.MkdirAll(parent, 0o755); err != nil {
			return err
		}
	}
	f, err := os.Create(absDst)
	if err != nil {
		return err
	}
	zw := zip.NewWriter(f)
	for _, name := range names {
		b, e := root.ReadFile(name)
		if e != nil {
			_ = zw.Close()
			_ = f.Close()
			return e
		}
		h := &zip.FileHeader{Name: name, Method: zip.Deflate, Modified: zeroTime}
		w, e := zw.CreateHeader(h)
		if e != nil {
			_ = zw.Close()
			_ = f.Close()
			return e
		}
		if _, e = w.Write(b); e != nil {
			_ = zw.Close()
			_ = f.Close()
			return e
		}
	}
	if err := zw.Close(); err != nil {
		_ = f.Close()
		return err
	}
	return f.Close()
}

var zeroTime = time.Unix(0, 0).UTC()
