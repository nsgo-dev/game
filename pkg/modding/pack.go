package modding

import (
	"archive/zip"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

// PackDir validates mod.yaml and writes a deterministic zip containing every
// regular file below src. Files are sorted and timestamps are zeroed.
func PackDir(src, dst string) error {
	data, err := os.ReadFile(filepath.Join(src, ManifestFile))
	if err != nil {
		return err
	}
	if _, err = ParseManifest(data); err != nil {
		return err
	}
	var names []string
	err = filepath.WalkDir(src, func(path string, d fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if d.Type()&os.ModeSymlink != 0 {
			return ErrUnsafePath
		}
		if d.IsDir() {
			return nil
		}
		if !d.Type().IsRegular() {
			return nil
		}
		rel, e := filepath.Rel(src, path)
		if e != nil {
			return e
		}
		rel = filepath.ToSlash(rel)
		if strings.HasPrefix(rel, ".") || strings.Contains(rel, "..") && strings.HasPrefix(rel, "../") {
			return nil
		}
		names = append(names, rel)
		return nil
	})
	if err != nil {
		return err
	}
	sort.Strings(names)
	f, err := os.Create(dst)
	if err != nil {
		return err
	}
	defer f.Close()
	zw := zip.NewWriter(f)
	defer zw.Close()
	for _, name := range names {
		b, e := os.ReadFile(filepath.Join(src, filepath.FromSlash(name)))
		if e != nil {
			return e
		}
		h := &zip.FileHeader{Name: name, Method: zip.Deflate}
		h.SetModTime(zeroTime)
		w, e := zw.CreateHeader(h)
		if e != nil {
			return e
		}
		if _, e = w.Write(b); e != nil {
			return e
		}
	}
	return nil
}

var zeroTime = time.Unix(0, 0).UTC()
