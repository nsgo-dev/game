// pkgscan unpacks the editor release packages safely and scans their contents with the repository's privacy rules (internal/repocheck), so a build step that picked up a local credential cannot reach a published package.
package main

import (
	"archive/tar"
	"archive/zip"
	"compress/gzip"
	"errors"
	"fmt"
	"io"
	"os"
	"path"
	"path/filepath"
	"strings"
)

// ErrUnscannable marks a package whose format archive/zip and archive/tar cannot unpack, such as a macOS disk image, a Windows installer or an AppImage; the caller scans the bytes of such a file and the staging directory it was built from instead.
var ErrUnscannable = errors.New("format cannot be unpacked")

// limits cap one archive entry, one package's unpacked contents and its number of entries, so a crafted archive cannot exhaust the disk it unpacks onto. They are variables only so the tests can lower them.
var limits = struct {
	entrySize, totalSize int64
	entries              int
}{entrySize: 256 << 20, totalSize: 1 << 30, entries: 100_000}

// Link is a symbolic or hard link entry of a package. Links are never created on disk, so nothing can be reached through them from the unpack directory; their targets are scanned as text instead.
type Link struct {
	Name, Target string
}

// Unpacked is a package unpacked into Dir, a fresh temporary directory the caller removes, with the links it held.
type Unpacked struct {
	Dir   string
	Links []Link
}

// Unpack unpacks the package file at path into a fresh temporary directory. Formats the standard library cannot unpack return an error wrapping ErrUnscannable; every other refusal (traversal entries, special file types, control characters, oversized or too many entries, an unsupported compression, a broken archive) is a plain error.
func Unpack(path string) (*Unpacked, error) {
	base := filepath.Base(path)
	var unpack func(*unpacker, string) error
	switch {
	case strings.HasSuffix(base, ".zip") || strings.HasSuffix(base, ".apk"):
		unpack = (*unpacker).zip
	case strings.HasSuffix(base, ".tar.gz") || strings.HasSuffix(base, ".tgz"):
		unpack = func(u *unpacker, path string) error { return u.file(path, ".tar.gz") }
	case strings.HasSuffix(base, ".tar"):
		unpack = func(u *unpacker, path string) error { return u.file(path, ".tar") }
	case strings.HasSuffix(base, ".deb"):
		unpack = (*unpacker).deb
	case strings.HasSuffix(base, ".dmg"):
		return nil, fmt.Errorf("%w: %s is a macOS disk image", ErrUnscannable, base)
	case strings.HasSuffix(base, ".exe"):
		return nil, fmt.Errorf("%w: %s is a Windows installer", ErrUnscannable, base)
	case strings.HasSuffix(base, ".AppImage"):
		return nil, fmt.Errorf("%w: %s is a squashfs image", ErrUnscannable, base)
	default:
		return nil, fmt.Errorf("unknown package format: %s", base)
	}
	dir, err := os.MkdirTemp("", "pkgscan-")
	if err != nil {
		return nil, err
	}
	u := &unpacker{dir: dir}
	if err := unpack(u, path); err != nil {
		os.RemoveAll(dir)
		return nil, err
	}
	return &Unpacked{Dir: dir, Links: u.links}, nil
}

// unpacker writes one package's entries under dir and keeps the counts the limits apply to.
type unpacker struct {
	dir     string
	total   int64
	entries int
	links   []Link
}

// entry counts one entry and refuses it when its name could leave the unpack directory or the package has too many entries.
func (u *unpacker) entry(name string) error {
	if u.entries++; u.entries > limits.entries {
		return fmt.Errorf("over %d entries", limits.entries)
	}
	return cleanEntry(name)
}

// reserve refuses an entry of size bytes over the entry cap or one that takes the package over the total cap.
func (u *unpacker) reserve(name string, size int64) error {
	if size < 0 || size > limits.entrySize {
		return fmt.Errorf("entry %q: %d bytes, over the %d-byte cap", name, size, limits.entrySize)
	}
	if u.total += size; u.total > limits.totalSize {
		return fmt.Errorf("unpacked contents over the %d-byte cap", limits.totalSize)
	}
	return nil
}

// file unpacks a tar archive file, compressed as its suffix says.
func (u *unpacker) file(path, suffix string) error {
	f, err := os.Open(path)
	if err != nil {
		return err
	}
	defer f.Close()
	return u.compressedTar(f, suffix, "")
}

// compressedTar unpacks the tar stream r under prefix, decompressing it as suffix (.tar or .tar.gz) says. Any other compression, such as the xz, zstd or bzip2 a .deb may use, is an error, because a package the scan cannot read must not pass it.
func (u *unpacker) compressedTar(r io.Reader, suffix, prefix string) error {
	switch suffix {
	case ".tar":
		return u.tar(r, prefix)
	case ".tar.gz":
		gz, err := gzip.NewReader(r)
		if err != nil {
			return err
		}
		defer gz.Close()
		return u.tar(gz, prefix)
	}
	return fmt.Errorf("%s compression is not supported", suffix)
}

// zip unpacks every regular entry of a zip archive and records its symbolic links.
func (u *unpacker) zip(path string) error {
	zr, err := zip.OpenReader(path)
	if err != nil {
		return err
	}
	defer zr.Close()
	for _, f := range zr.File {
		if err := u.entry(f.Name); err != nil {
			return err
		}
		mode := f.Mode()
		switch {
		case mode.IsDir():
			continue
		case mode&os.ModeSymlink != 0:
			// A zip symbolic link stores its target as the entry's content.
			target, err := readZipLink(f)
			if err != nil {
				return err
			}
			u.links = append(u.links, Link{Name: f.Name, Target: target})
			continue
		case !mode.IsRegular():
			return fmt.Errorf("entry %q: special file mode %v is refused", f.Name, mode)
		}
		if f.UncompressedSize64 > uint64(limits.entrySize) {
			return fmt.Errorf("entry %q: %d bytes, over the %d-byte cap", f.Name, f.UncompressedSize64, limits.entrySize)
		}
		size := int64(f.UncompressedSize64)
		if err := u.reserve(f.Name, size); err != nil {
			return err
		}
		rc, err := f.Open()
		if err != nil {
			return err
		}
		err = u.write("", f.Name, size, rc)
		rc.Close()
		if err != nil {
			return err
		}
	}
	return nil
}

// readZipLink reads the target of a zip symbolic link entry, refusing one longer than a path can be.
func readZipLink(f *zip.File) (string, error) {
	const maxTarget = 4096
	if f.UncompressedSize64 > maxTarget {
		return "", fmt.Errorf("entry %q: link target over %d bytes", f.Name, maxTarget)
	}
	rc, err := f.Open()
	if err != nil {
		return "", err
	}
	defer rc.Close()
	target, err := io.ReadAll(io.LimitReader(rc, maxTarget+1))
	if err != nil {
		return "", err
	}
	return string(target), nil
}

// deb unpacks the ar archive of a .deb: the control member under control.tar.*/ and the data member under data.tar.*/, so a postinst script is scanned as well as the installed files. The packages nsgo build writes compress both with gzip.
func (u *unpacker) deb(path string) error {
	f, err := os.Open(path)
	if err != nil {
		return err
	}
	defer f.Close()
	const arMagic = "!<arch>\n"
	magic := make([]byte, len(arMagic))
	if _, err := io.ReadFull(f, magic); err != nil || string(magic) != arMagic {
		return errors.New("not an ar archive")
	}
	pos := int64(len(arMagic))
	var sawData bool
	header := make([]byte, 60)
	for {
		if n, err := f.ReadAt(header, pos); n == 0 && err == io.EOF {
			break
		} else if n < len(header) {
			return fmt.Errorf("ar member header at byte %d: %w", pos, err)
		}
		name := strings.TrimRight(string(header[:16]), " /") // ar pads the name with spaces, and GNU ar ends it with a slash
		size, err := parseArSize(string(header[48:58]))
		if err != nil {
			return fmt.Errorf("member %q: %w", name, err)
		}
		if string(header[58:60]) != "`\n" {
			return fmt.Errorf("member %q: bad header terminator", name)
		}
		pos += 60
		body := io.NewSectionReader(f, pos, size)
		pos += size + size%2 // ar members are two-byte aligned
		if strings.HasPrefix(name, "control.tar") || strings.HasPrefix(name, "data.tar") {
			if err := u.compressedTar(body, strings.TrimPrefix(strings.TrimPrefix(name, "control"), "data"), name); err != nil {
				return fmt.Errorf("member %s: %w", name, err)
			}
			sawData = sawData || strings.HasPrefix(name, "data.tar")
		}
	}
	if !sawData {
		return errors.New("no data.tar member")
	}
	return nil
}

// tar unpacks every regular entry of a tar stream under prefix and records its symbolic and hard links. Special file types, absolute paths, .. segments, backslashes, control characters and oversized entries are refused, so nothing can leave the unpack directory.
func (u *unpacker) tar(r io.Reader, prefix string) error {
	tr := tar.NewReader(r)
	for {
		hdr, err := tr.Next()
		if err == io.EOF {
			return nil
		}
		if err != nil {
			return err
		}
		if err := u.entry(hdr.Name); err != nil {
			return err
		}
		switch hdr.Typeflag {
		case tar.TypeDir:
			continue
		case tar.TypeSymlink, tar.TypeLink:
			u.links = append(u.links, Link{Name: joinPrefix(prefix, hdr.Name), Target: hdr.Linkname})
			continue
		case tar.TypeReg:
		default:
			return fmt.Errorf("entry %q: special file type %q is refused", hdr.Name, string(hdr.Typeflag))
		}
		if err := u.reserve(hdr.Name, hdr.Size); err != nil {
			return err
		}
		if err := u.write(prefix, hdr.Name, hdr.Size, tr); err != nil {
			return err
		}
	}
}

// joinPrefix names an entry of a nested archive, such as a .deb's data member, after the member, and drops the ./ the Linux packages put before every name.
func joinPrefix(prefix, name string) string {
	return path.Join(prefix, name)
}

// cleanEntry refuses the entry names that could leave the unpack directory: absolute paths, .. segments, backslashes, and control characters.
func cleanEntry(name string) error {
	if name == "" {
		return errors.New("empty entry name")
	}
	if strings.HasPrefix(name, "/") {
		return fmt.Errorf("entry %q: absolute path", name)
	}
	for seg := range strings.SplitSeq(name, "/") {
		if seg == ".." {
			return fmt.Errorf("entry %q: .. segment", name)
		}
	}
	for _, r := range name {
		if r == '\\' || r < 0x20 || r == 0x7f {
			return fmt.Errorf("entry %q: control character or backslash", name)
		}
	}
	return nil
}

// write writes one archive entry into dir/prefix/name, reading at most size bytes plus one from r, and refuses it when the content's length differs from the size its header declared.
func (u *unpacker) write(prefix, name string, size int64, r io.Reader) error {
	target := filepath.Join(u.dir, filepath.FromSlash(joinPrefix(prefix, name)))
	if !strings.HasPrefix(target, u.dir+string(filepath.Separator)) {
		return fmt.Errorf("entry %q: resolves outside the unpack directory", name)
	}
	if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
		return err
	}
	f, err := os.OpenFile(target, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o644)
	if err != nil {
		return err
	}
	n, err := io.Copy(f, io.LimitReader(r, size+1))
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		return fmt.Errorf("entry %q: %w", name, err)
	}
	if n != size {
		return fmt.Errorf("entry %q: holds %d bytes, its header declared %d", name, n, size)
	}
	return nil
}

// parseArSize reads the ten-byte decimal size field of an ar member header.
func parseArSize(field string) (int64, error) {
	field = strings.TrimSpace(field)
	if field == "" {
		return 0, errors.New("empty size")
	}
	var n int64
	for _, c := range field {
		if c < '0' || c > '9' {
			return 0, fmt.Errorf("size %q is not a number", field)
		}
		n = n*10 + int64(c-'0')
	}
	return n, nil
}
