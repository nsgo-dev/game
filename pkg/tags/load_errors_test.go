package tags_test

import (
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
