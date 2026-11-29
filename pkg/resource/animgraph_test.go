package resource_test

import (
	"testing"

	"github.com/nsgo-dev/game/pkg/loaderr"
	"github.com/nsgo-dev/game/pkg/resource"
)

func TestAnimGraphRoundTrip(t *testing.T) {
	g, err := resource.ParseAs[*resource.AnimGraph]([]byte("type: animgraph\nversion: 1\nmodel: models/hero.glb\nparams: [{name: speed, type: float}]\nroot:\n  layers:\n    - name: base\n      machine:\n        entry: locomotion\n        states:\n          - {name: locomotion, blend1d: {param: speed, samples: [{at: 0, clip: Idle}, {at: 2, clip: Walk}]}}\n"))
	if err != nil {
		t.Fatal(err)
	}
	if g.Root.Layers[0].Machine.States[0].Blend1D == nil {
		t.Fatal("graph not decoded")
	}
	if _, err := resource.Encode(g); err != nil {
		t.Fatal(err)
	}
}

func TestAnimGraphRefusesInconsistentGraphs(t *testing.T) {
	const head = "type: animgraph\nversion: 1\nmodel: models/hero.glb\nparams: [{name: speed, type: float}, {name: attack, type: trigger}]\nroot:\n  layers:\n"
	const base = "    - name: base\n      machine:\n        entry: idle\n        states:\n          - {name: idle, clip: Idle}\n"
	for _, tc := range []struct{ name, body, field string }{
		{"NoLayers", "type: animgraph\nversion: 1\nmodel: models/hero.glb\nroot: {layers: []}\n", "root.layers"},
		{"BadParamType", "type: animgraph\nversion: 1\nmodel: models/hero.glb\nparams: [{name: speed, type: vector}]\nroot:\n  layers:\n" + base, "params[0].type"},
		{"DuplicateLayer", head + base + base, "root.layers[1].name"},
		{"LayerWithoutContent", head + "    - name: base\n", "root.layers[0]"},
		{"UnknownEntry", head + "    - name: base\n      machine:\n        entry: run\n        states:\n          - {name: idle, clip: Idle}\n", "root.layers[0].machine.entry"},
		{"StateWithoutClip", head + "    - name: base\n      machine:\n        entry: idle\n        states:\n          - {name: idle}\n", "root.layers[0].machine.states[0]"},
		{"TransitionToUnknownState", head + base + "        transitions:\n          - {from: idle, to: jump}\n", "root.layers[0].machine.transitions[0].to"},
		{"BlendByTrigger", head + "    - name: base\n      machine:\n        entry: move\n        states:\n          - {name: move, blend1d: {param: attack, samples: [{at: 0, clip: Idle}]}}\n", "root.layers[0].machine.states[0].blend1d.param"},
		{"SamplesOutOfOrder", head + "    - name: base\n      machine:\n        entry: move\n        states:\n          - {name: move, blend1d: {param: speed, samples: [{at: 2, clip: Walk}, {at: 0, clip: Idle}]}}\n", "root.layers[0].machine.states[0].blend1d.samples[1].at"},
		{"FireByFloat", head + "    - name: upper\n      oneShot: {clip: Slash, fire: speed}\n", "root.layers[0].oneShot.fire"},
		{"MaskWeight", head + base + "      mask: {branch: Spine, weight: 2}\n", "root.layers[0].mask.weight"},
		{"BadMode", head + base + "      mode: multiply\n", "root.layers[0].mode"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			_, err := resource.Parse([]byte(tc.body))
			e, ok := loaderr.As(err)
			if !ok || e.Field != tc.field {
				t.Fatalf("Parse err = %v, want a *loaderr.Error at %s", err, tc.field)
			}
		})
	}
}
