package resource_test

import (
	"testing"

	"github.com/nsgo-dev/game/pkg/loaderr"
	"github.com/nsgo-dev/game/pkg/resource"
)

func TestMusicRoundTrip(t *testing.T) {
	m, err := resource.ParseAs[*resource.Music]([]byte("type: music\nversion: 1\nbpm: 120\nbeatsPerBar: 4\nclips:\n  - {name: explore, source: music/explore.wav, loop: true}\n  - {name: combat, stems: [music/drums.wav, music/lead.wav]}\nplaylist: {order: shuffle, crossfade: 2, seed: 9}\n"))
	if err != nil {
		t.Fatal(err)
	}
	if len(m.Clips) != 2 || m.Playlist.Seed != 9 {
		t.Fatal("music not decoded")
	}
	if _, err := resource.Encode(m); err != nil {
		t.Fatal(err)
	}
}

func TestMusicRefusesInvalidPieces(t *testing.T) {
	const head = "type: music\nversion: 1\nbpm: 120\nbeatsPerBar: 4\n"
	const clips = "clips:\n  - {name: explore, source: music/explore.wav}\n  - {name: combat, source: music/combat.wav}\n"
	for _, tc := range []struct{ name, body, field string }{
		{"NaNBPM", "type: music\nversion: 1\nbpm: .nan\nbeatsPerBar: 4\n" + clips, "bpm"},
		{"NoClips", head, "clips"},
		{"ClipWithoutAudio", head + "clips:\n  - {name: explore}\n", "clips[0]"},
		{"ClipWithSourceAndStems", head + "clips:\n  - {name: explore, source: a.wav, stems: [b.wav]}\n", "clips[0]"},
		{"UnknownNext", head + "clips:\n  - {name: sting, source: music/sting.wav, next: boss}\n", "clips[0].next"},
		{"UnknownFrom", head + clips + "transitions:\n  - {from: boss, to: combat, at: bar}\n", "transitions[0].from"},
		{"UnknownTo", head + clips + "transitions:\n  - {from: explore, to: boss, at: bar}\n", "transitions[0].to"},
		{"UnknownVia", head + clips + "transitions:\n  - {from: explore, to: combat, at: bar, via: sting}\n", "transitions[0].via"},
		{"BadAt", head + clips + "transitions:\n  - {from: '*', to: combat, at: soon}\n", "transitions[0].at"},
		{"NegativeFade", head + clips + "transitions:\n  - {from: explore, to: combat, at: beat, fadeIn: -1}\n", "transitions[0].fadeIn"},
		{"NegativeCrossfade", head + clips + "playlist: {order: linear, crossfade: -2}\n", "playlist.crossfade"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			_, err := resource.Parse([]byte(tc.body))
			e, ok := loaderr.As(err)
			if !ok || e.Field != tc.field {
				t.Fatalf("Parse err = %v, want a *loaderr.Error at %s", err, tc.field)
			}
		})
	}
	if _, err := resource.Parse([]byte(head + clips + "transitions:\n  - {from: '*', to: explore, at: clipEnd, fadeIn: 1}\n")); err != nil {
		t.Fatalf("wildcard transition: %v", err)
	}
}
