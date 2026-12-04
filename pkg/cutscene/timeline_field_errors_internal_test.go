package cutscene

import (
	"errors"
	"testing"
	"time"
)

// NewTimelinePlayer validates the cutscene before it builds tracks, so an unregistered custom kind is refused there first; this covers the player's own guard, which only a kind unknown to the registry at build time reaches.
func TestInitExtendedTracksRefusesAnUnregisteredKindWithItsFieldPath(t *testing.T) {
	p := &TimelinePlayer{c: Cutscene{
		Version: 2, Kind: KindTimeline, Length: Duration(time.Second),
		Tracks: []Track{{Kind: "testfield.unregistered"}},
	}}
	err := p.initExtendedTracks(false, &nestingState{visited: map[string]bool{}, totalNested: new(int)})
	const want = `cutscene: track 0: track kind "testfield.unregistered" is not registered`
	if err == nil || err.Error() != want {
		t.Fatalf("initExtendedTracks error = %v, want %q", err, want)
	}
	var fieldErr *TimelineFieldError
	if !errors.As(err, &fieldErr) || fieldErr.Field != "tracks[0].kind" {
		t.Fatalf("TimelineFieldError = %#v, want field %q", fieldErr, "tracks[0].kind")
	}
}
