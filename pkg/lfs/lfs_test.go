package lfs

import (
	"strings"
	"testing"
)

func TestPointer(t *testing.T) {
	p, ok := ParsePointer([]byte("version https://git-lfs.github.com/spec/v1\noid sha256:0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef\nsize 12\n"))
	if !ok || p.Size != 12 {
		t.Fatal(p, ok)
	}
	if _, ok := ParsePointer([]byte("version https://git-lfs.github.com/spec/v1\noid sha256:0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef\nsize 12")); !ok {
		t.Fatal("pointer without trailing newline was rejected")
	}
}

func TestPointerRejectsIncompleteOrOverflowedPointers(t *testing.T) {
	base := "version https://git-lfs.github.com/spec/v1\noid sha256:0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef\n"
	for _, data := range []string{
		base,
		base + "size -1\n",
		base + "size 9223372036854775808\n",
		base + "size 1\nsize 2\n",
		"version https://git-lfs.github.com/spec/v1\nsize 12\noid sha256:0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef\n",
	} {
		if _, ok := ParsePointer([]byte(data)); ok {
			t.Fatalf("ParsePointer accepted %q", data)
		}
	}
}

func TestContentError(t *testing.T) {
	pointer := []byte("version https://git-lfs.github.com/spec/v1\noid sha256:0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef\nsize 12\n")
	err := ContentError(pointer)
	if err == nil {
		t.Fatal("ContentError returned nil for a pointer")
	}
	for _, want := range []string{"Git LFS pointer, content not fetched", `run "git lfs pull" to fetch the content`, "sha256:0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef", "size 12"} {
		if !strings.Contains(err.Error(), want) {
			t.Fatalf("ContentError() = %q, want it to contain %q", err, want)
		}
	}
	if err := ContentError([]byte("not a pointer\n")); err != nil {
		t.Fatalf("ContentError() = %v for ordinary content, want nil", err)
	}
}
