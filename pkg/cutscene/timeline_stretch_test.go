package cutscene_test

import (
	"errors"
	"testing"

	"github.com/nsgo-dev/game/pkg/cutscene"
	"github.com/nsgo-dev/game/pkg/loaderr"
	"github.com/nsgo-dev/game/pkg/scene3d"
	"github.com/nsgo-dev/game/pkg/sceneformat"
	"github.com/nsgo-dev/game/pkg/scenemodel"
)

func TestTimelineStretchIsRefusedUntilPlayable(t *testing.T) {
	doc := &sceneformat.SceneDoc{Version: sceneformat.CurrentVersion, Layers: []sceneformat.LayerDoc{{Name: "world", Objects: []sceneformat.ObjectDoc{
		{ID: "rod_pivot", Mesh: "sphere", Children: []sceneformat.ObjectDoc{{ID: "rod", Mesh: "box", Y: 0.5}}},
		{ID: "crank_pin", Mesh: "sphere", Y: 1},
	}}}}
	built, err := scenemodel.Build(doc, scene3d.NewNode("root"), nil)
	if err != nil {
		t.Fatal(err)
	}
	c, err := cutscene.Parse([]byte(`version: 2
kind: timeline
length: 2s
tracks:
  - kind: actor
    target: crank_pin
    clips:
      - {start: 0s, duration: 2s, action: move3d, fromPos: [0, 1, 0], toPos: [1, 2, 0]}
  - kind: stretch
    object: rod_pivot
    clips:
      - {start: 0s, duration: 2s, target: crank_pin}
`))
	if err != nil {
		t.Fatal(err)
	}
	for name, target := range map[string]cutscene.TimelineTarget{
		"built scene": {Scene3D: &cutscene.Scene3DTarget{Built: built}},
		"no scene":    {},
	} {
		t.Run(name, func(t *testing.T) {
			_, err := cutscene.NewTimelinePlayer(c, target)
			if err == nil {
				t.Fatal("NewTimelinePlayer played a stretch track")
			}
			const want = "cutscene: track 1 (stretch): stretch tracks are not playable yet"
			if err.Error() != want {
				t.Fatalf("err = %q, want %q", err, want)
			}
			var le *loaderr.Error
			if !errors.As(err, &le) || le.Field != "tracks[1].kind" {
				t.Fatalf("err = %#v, want field tracks[1].kind", err)
			}
		})
	}
}
