package l10n

import (
	"bytes"
	"os"
	"testing"
)

func FuzzParseYAML(f *testing.F) {
	f.Add([]byte("version: 1\nlocale: en\nstrings:\n  hello: Hello\n"))
	f.Add([]byte(""))
	seed, err := os.ReadFile("testdata/en.yaml")
	if err != nil {
		f.Fatal(err)
	}
	f.Add(seed)
	f.Fuzz(func(t *testing.T, b []byte) {
		cat, err := ParseYAML(b)
		if err != nil {
			return
		}
		out, err := EncodeYAML(cat)
		if err != nil {
			t.Fatalf("encode: %v", err)
		}
		parsed, err := ParseYAML(out)
		if err != nil {
			t.Fatalf("roundtrip: %v", err)
		}
		again, err := EncodeYAML(parsed)
		if err != nil {
			t.Fatalf("re-encode: %v", err)
		}
		if !bytes.Equal(again, out) {
			t.Fatalf("non-deterministic canonical output:\nfirst:\n%s\nsecond:\n%s", out, again)
		}
	})
}
