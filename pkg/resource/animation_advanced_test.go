package resource_test

import (
	"testing"

	"github.com/nsgo-dev/game/pkg/loaderr"
	"github.com/nsgo-dev/game/pkg/resource"
)

func TestAnimationAdvancedTracks(t *testing.T) {
	a, err := resource.ParseAs[*resource.Animation]([]byte("type: animation\nversion: 1\nlength: 1\nevents:\n  - {time: 0.2, name: hit, args: {dir: left, count: 2}}\nsounds:\n  - {time: 0.3, sound: sounds/hit.sound.yaml}\nclips:\n  - {time: 0.4, target: weapon, clip: anims/glow.animation.yaml}\n"))
	if err != nil {
		t.Fatal(err)
	}
	if a.Events[0].Args["dir"] != "left" || len(a.Sounds) != 1 || len(a.Clips) != 1 {
		t.Fatal("advanced tracks missing")
	}
}

func TestAnimationAdvancedTracksRefuseInvalidKeys(t *testing.T) {
	const head = "type: animation\nversion: 1\nlength: 1\n"
	for _, tc := range []struct{ name, body, field string }{
		{"NestedArg", "events:\n  - {time: 0.2, name: hit, args: {dir: {x: 1}}}\n", "events[0].args.dir"},
		{"NullArg", "events:\n  - {time: 0.2, name: hit, args: {dir: null}}\n", "events[0].args.dir"},
		{"SoundAfterEnd", "sounds:\n  - {time: 2, sound: sounds/hit.sound.yaml}\n", "sounds[0].time"},
		{"SoundsOutOfOrder", "sounds:\n  - {time: 0.5, sound: a.sound.yaml}\n  - {time: 0.1, sound: b.sound.yaml}\n", "sounds[1].time"},
		{"SoundEscapesProject", "sounds:\n  - {time: 0.5, sound: ../hit.sound.yaml}\n", "sounds[0].sound"},
		{"EmptyClip", "clips:\n  - {time: 0.5, target: weapon}\n", "clips[0].clip"},
		{"NegativeClipTime", "clips:\n  - {time: -1, clip: anims/glow.animation.yaml}\n", "clips[0].time"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			_, err := resource.Parse([]byte(head + tc.body))
			e, ok := loaderr.As(err)
			if !ok || e.Field != tc.field {
				t.Fatalf("Parse err = %v, want a *loaderr.Error at %s", err, tc.field)
			}
		})
	}
}
