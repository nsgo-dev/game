package dlc_test

import (
	"testing"

	"github.com/nsgo-dev/game/internal/loaderrtest"
	"github.com/nsgo-dev/game/pkg/tooling/dlc"
)

func TestParseDefinitionLoadErrors(t *testing.T) {
	t.Run("unknown field", func(t *testing.T) {
		_, err := dlc.ParseDefinition([]byte("version: 1\nid: forest\npackVersion: 1.0.0\nunknown: true\n"))
		loaderrtest.Expect(t, err, "", 4)
	})
	t.Run("unsupported version", func(t *testing.T) {
		data := []byte("id: forest\npackVersion: 1.0.0\nversion: 2\n")
		_, err := dlc.ParseDefinition(data)
		loaderrtest.ExpectField(t, err, "", data, "version")
	})
	t.Run("missing packVersion", func(t *testing.T) {
		data := []byte("version: 1\nid: forest\n")
		_, err := dlc.ParseDefinition(data)
		loaderrtest.ExpectField(t, err, "", data, "packVersion")
	})
	t.Run("build bounds", func(t *testing.T) {
		data := []byte("version: 1\nid: forest\npackVersion: 1.0.0\nminBuild: 9\nmaxBuild: 3\n")
		_, err := dlc.ParseDefinition(data)
		loaderrtest.ExpectField(t, err, "", data, "minBuild")
	})
	t.Run("second document", func(t *testing.T) {
		_, err := dlc.ParseDefinition([]byte("version: 1\nid: forest\npackVersion: 1.0.0\n---\nid: other\n"))
		loaderrtest.Expect(t, err, "", 4)
	})
}
