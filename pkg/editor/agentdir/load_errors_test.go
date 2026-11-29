package agentdir_test

import (
	"testing"

	"github.com/nsgo-dev/game/internal/loaderrtest"
	"github.com/nsgo-dev/game/pkg/editor/agentdir"
)

func TestDecodeCacheLoadErrors(t *testing.T) {
	t.Run("unknown field", func(t *testing.T) {
		data := []byte("version: 1\nagents:\n  - name: codex\n    path: /bin/codex\n    signIn: unknown\n    shell: zsh\n    checked: 2026-11-29T10:00:00Z\n")
		_, err := agentdir.DecodeCache(data)
		loaderrtest.Expect(t, err, "", 6)
	})
	t.Run("unsupported version", func(t *testing.T) {
		data := []byte("agents: []\nversion: 2\n")
		_, err := agentdir.DecodeCache(data)
		loaderrtest.ExpectField(t, err, "", data, "version")
	})
	t.Run("second document", func(t *testing.T) {
		_, err := agentdir.DecodeCache([]byte("version: 1\n---\nversion: 1\n"))
		loaderrtest.Expect(t, err, "", 2)
	})
}
