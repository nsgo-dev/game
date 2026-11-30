package refs

import "testing"

func TestLFSPointer(t *testing.T) {
	p, ok := ParseLFSPointer([]byte("version https://git-lfs.github.com/spec/v1\noid sha256:0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef\nsize 12\n"))
	if !ok || p.Size != 12 {
		t.Fatal(p, ok)
	}
	if _, ok := ParseLFSPointer([]byte("version https://git-lfs.github.com/spec/v1\noid sha256:0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef\nsize 12")); !ok {
		t.Fatal("pointer without trailing newline was rejected")
	}
}

func TestLFSPointerRejectsIncompleteOrOverflowedPointers(t *testing.T) {
	base := "version https://git-lfs.github.com/spec/v1\noid sha256:0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef\n"
	for _, data := range []string{
		base,
		base + "size -1\n",
		base + "size 9223372036854775808\n",
		base + "size 1\nsize 2\n",
		"version https://git-lfs.github.com/spec/v1\nsize 12\noid sha256:0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef\n",
	} {
		if _, ok := ParseLFSPointer([]byte(data)); ok {
			t.Fatalf("ParseLFSPointer accepted %q", data)
		}
	}
}
