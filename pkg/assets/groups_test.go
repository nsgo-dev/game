package assets_test

import (
	"bytes"
	"testing"

	"github.com/nsgo-dev/game/pkg/assets"
	"github.com/nsgo-dev/game/pkg/loaderr"
)

func TestGroupsRoundTrip(t *testing.T) {
	data := []byte("version: 1\ngroups:\n  - name: shared\n    include: [ui/**/*.png, sounds/click.wav]\n    exclude: [ui/debug/**]\n    labels: [common, menu]\n")
	f, err := assets.ParseGroups(data)
	if err != nil {
		t.Fatal(err)
	}
	got, err := assets.EncodeGroups(f)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(got, data) {
		t.Fatalf("round trip changed bytes:\n%s", got)
	}
}

func TestGroupsRefuseInvalidFields(t *testing.T) {
	tests := []struct{ name, data, field string }{
		{"unknown field", "version: 1\ngroups:\n  - name: ui\n    include: [ui/**]\n    nope: true\n", "groups[0].nope"},
		{"duplicate name", "version: 1\ngroups:\n  - name: ui\n    include: [ui/**]\n  - name: ui\n    include: [other/**]\n", "groups[1].name"},
		{"malformed glob", "version: 1\ngroups:\n  - name: ui\n    include: ['[']\n", "groups[0].include[0]"},
		{"absolute glob", "version: 1\ngroups:\n  - name: ui\n    include: ['/tmp/**']\n", "groups[0].include[0]"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := assets.ParseGroups([]byte(tt.data))
			e, ok := loaderr.As(err)
			field := ""
			if ok {
				field = e.Field
			}
			if !ok || field != tt.field {
				t.Fatalf("field = %q (%v), want %q", field, err, tt.field)
			}
		})
	}
}
