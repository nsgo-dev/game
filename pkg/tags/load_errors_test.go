package tags_test

import (
	"strings"
	"testing"

	"github.com/nsgo-dev/game/internal/loaderrtest"
	"github.com/nsgo-dev/game/pkg/tags"
)

func TestParseLoadErrors(t *testing.T) {
	t.Run("unknown field", func(t *testing.T) {
		data := []byte("version: 1\ntags:\n  - name: status\n    color: red\n")
		_, err := tags.Parse(data)
		loaderrtest.Expect(t, err, "", 4)
	})

	t.Run("unsupported version", func(t *testing.T) {
		data := []byte("version: 2\ntags: []\n")
		_, err := tags.Parse(data)
		loaderrtest.ExpectField(t, err, "", data, "version")
	})

	t.Run("invalid name", func(t *testing.T) {
		data := []byte("version: 1\ntags:\n  - name: status\n  - name: status..stun\n")
		_, err := tags.Parse(data)
		loaderrtest.ExpectField(t, err, "", data, "tags[1].name")
	})

	t.Run("duplicate name", func(t *testing.T) {
		data := []byte("version: 1\ntags:\n  - name: status\n  - name: ability\n  - name: status\n")
		_, err := tags.Parse(data)
		loaderrtest.ExpectField(t, err, "", data, "tags[2].name")
	})
}

func TestParseQueryDocLoadErrors(t *testing.T) {
	t.Run("unknown field", func(t *testing.T) {
		data := []byte("all: [status.debuff]\nextra: [ability.fire]\n")
		_, err := tags.ParseQueryDoc(data)
		loaderrtest.Expect(t, err, "", 2)
	})

	t.Run("duplicate key", func(t *testing.T) {
		data := []byte("all: [status.debuff]\nall: [ability.fire]\n")
		_, err := tags.ParseQueryDoc(data)
		loaderrtest.Expect(t, err, "", 2)
	})

	t.Run("invalid nested tag", func(t *testing.T) {
		data := []byte("all:\n  - status.debuff\n  - any:\n      - bad..tag\n")
		_, err := tags.ParseQueryDoc(data)
		loaderrtest.ExpectField(t, err, "", data, "all[1].any[0]")
	})

	t.Run("non-string term", func(t *testing.T) {
		data := []byte("any:\n  - 42\n")
		_, err := tags.ParseQueryDoc(data)
		loaderrtest.Expect(t, err, "", 2)
	})

	t.Run("nesting depth exceeded", func(t *testing.T) {
		var b strings.Builder
		for i := range tags.MaxQueryDepth + 2 {
			b.WriteString(strings.Repeat("  ", i))
			b.WriteString("all:\n")
			b.WriteString(strings.Repeat("  ", i))
			b.WriteString("- ")
		}
		b.WriteString("status\n")
		_, err := tags.ParseQueryDoc([]byte(b.String()))
		if err == nil {
			t.Fatal("expected error for excessive query nesting")
		}
	})
}
