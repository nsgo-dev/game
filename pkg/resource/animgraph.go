package resource

import (
	"fmt"

	"github.com/nsgo-dev/game/pkg/loaderr"
)

// AnimGraph is a text-authored 3D animation graph with layers and state machines.
type AnimGraph struct {
	Header `yaml:",inline"`
	Name   string           `yaml:"name,omitempty"`
	Model  string           `yaml:"model"`
	Params []AnimGraphParam `yaml:"params,omitempty"`
	Root   AnimGraphRoot    `yaml:"root"`
}

// AnimGraphParam declares one parameter the game sets to drive the graph, by name and type.
type AnimGraphParam struct {
	Name string `yaml:"name"`
	Type string `yaml:"type"`
}

// AnimGraphRoot is the graph's layers, blended in order.
type AnimGraphRoot struct {
	Layers []AnimGraphLayer `yaml:"layers"`
}

// AnimGraphLayer is one layer of the graph: a state machine or a one-shot clip, optionally masked to a branch of the skeleton, combined with the layers below it by Mode.
type AnimGraphLayer struct {
	Name    string            `yaml:"name"`
	Machine *AnimGraphMachine `yaml:"machine,omitempty"`
	OneShot *AnimGraphOneShot `yaml:"oneShot,omitempty"`
	Mask    *AnimGraphMask    `yaml:"mask,omitempty"`
	Mode    string            `yaml:"mode,omitempty"`
}

// AnimGraphMachine is a state machine that starts in Entry and moves between States along Transitions.
type AnimGraphMachine struct {
	Entry       string                `yaml:"entry"`
	States      []AnimGraphState      `yaml:"states"`
	Transitions []AnimGraphTransition `yaml:"transitions,omitempty"`
}

// AnimGraphState is one state of a machine, playing a clip or a one-dimensional blend of clips.
type AnimGraphState struct {
	Name    string            `yaml:"name"`
	Clip    string            `yaml:"clip,omitempty"`
	Blend1D *AnimGraphBlend1D `yaml:"blend1d,omitempty"`
}

// AnimGraphBlend1D blends the clips of Samples by the value of the parameter Param.
type AnimGraphBlend1D struct {
	Param   string            `yaml:"param"`
	Samples []AnimGraphSample `yaml:"samples"`
}

// AnimGraphSample places a clip at the value At of a blend's parameter.
type AnimGraphSample struct {
	At   float32 `yaml:"at"`
	Clip string  `yaml:"clip"`
}

// AnimGraphTransition moves a machine from one state to another when its condition holds, cross-fading over XFade seconds.
type AnimGraphTransition struct {
	From  string  `yaml:"from"`
	To    string  `yaml:"to"`
	When  string  `yaml:"when,omitempty"`
	XFade float32 `yaml:"xfade,omitempty"`
}

// AnimGraphOneShot plays a clip once when its fire parameter is set, fading in and out over the given seconds.
type AnimGraphOneShot struct {
	Clip    string  `yaml:"clip"`
	Fire    string  `yaml:"fire"`
	FadeIn  float32 `yaml:"fadeIn,omitempty"`
	FadeOut float32 `yaml:"fadeOut,omitempty"`
}

// AnimGraphMask limits a layer to the skeleton branch rooted at Branch, at Weight.
type AnimGraphMask struct {
	Branch string  `yaml:"branch"`
	Weight float32 `yaml:"weight,omitempty"`
}

// Kind returns KindAnimGraph.
func (a *AnimGraph) Kind() Kind { return KindAnimGraph }

// Validate checks the header, the model path, that parameters have unique names and a type of float, bool or trigger, and that layers have unique names and exactly one of a machine and a one-shot whose states, transitions, blends, parameters, masks and modes are consistent, returning a *loaderr.Error naming the field at fault.
func (a *AnimGraph) Validate() error {
	if a == nil {
		return loaderr.Errorf("", "provide animgraph", "resource: nil animgraph")
	}
	if err := a.Header.validate(KindAnimGraph); err != nil {
		return err
	}
	if !validResourcePath(a.Model) {
		return loaderr.Errorf("model", "set model to the slash-separated project-relative path of a model", "resource: animgraph model path %q is invalid", a.Model)
	}
	params := make(map[string]string, len(a.Params))
	for i, p := range a.Params {
		path := fmt.Sprintf("params[%d]", i)
		if _, dup := params[p.Name]; p.Name == "" || dup {
			return loaderr.Errorf(path+".name", "give every parameter a unique non-empty name", "resource: animgraph parameter %d has an empty or duplicate name %q", i, p.Name)
		}
		switch p.Type {
		case "float", "bool", "trigger":
		default:
			return loaderr.Errorf(path+".type", "set type to float, bool or trigger", "resource: animgraph parameter %q type %q is invalid", p.Name, p.Type)
		}
		params[p.Name] = p.Type
	}
	if len(a.Root.Layers) == 0 {
		return loaderr.Errorf("root.layers", "add at least one layer", "resource: animgraph has no layers")
	}
	layers := make(map[string]bool, len(a.Root.Layers))
	for i, l := range a.Root.Layers {
		path := fmt.Sprintf("root.layers[%d]", i)
		if l.Name == "" || layers[l.Name] {
			return loaderr.Errorf(path+".name", "give every layer a unique non-empty name", "resource: animgraph layer %d has an empty or duplicate name %q", i, l.Name)
		}
		layers[l.Name] = true
		if (l.Machine == nil) == (l.OneShot == nil) {
			return loaderr.Errorf(path, "give the layer either a machine or a oneShot, not both", "resource: animgraph layer %q must have exactly one of machine and oneShot", l.Name)
		}
		if l.Machine != nil {
			if err := l.Machine.validate(path+".machine", params); err != nil {
				return err
			}
		}
		if o := l.OneShot; o != nil {
			if o.Clip == "" {
				return loaderr.Errorf(path+".oneShot.clip", "set clip to the name of an animation in the model", "resource: animgraph layer %q one-shot has no clip", l.Name)
			}
			if params[o.Fire] != "trigger" {
				return loaderr.Errorf(path+".oneShot.fire", "set fire to a parameter declared with type trigger", "resource: animgraph layer %q one-shot fire %q is not a trigger parameter", l.Name, o.Fire)
			}
			if err := checkNonNegative(path+".oneShot.fadeIn", "animgraph one-shot fadeIn", o.FadeIn); err != nil {
				return err
			}
			if err := checkNonNegative(path+".oneShot.fadeOut", "animgraph one-shot fadeOut", o.FadeOut); err != nil {
				return err
			}
		}
		if m := l.Mask; m != nil {
			if m.Branch == "" {
				return loaderr.Errorf(path+".mask.branch", "set branch to the name of the bone that roots the masked branch", "resource: animgraph layer %q mask has no branch", l.Name)
			}
			if !isFinite(m.Weight) || m.Weight < 0 || m.Weight > 1 {
				return loaderr.Errorf(path+".mask.weight", "set weight to a number in [0, 1]", "resource: animgraph layer %q mask weight %v must be in [0, 1]", l.Name, m.Weight)
			}
		}
		switch l.Mode {
		case "", "override", "additive":
		default:
			return loaderr.Errorf(path+".mode", "set mode to override or additive, or omit it", "resource: animgraph layer %q mode %q is invalid", l.Name, l.Mode)
		}
	}
	return nil
}

// validate checks that the machine's states have unique names and exactly one of a clip and a blend, that Entry and every transition name a state, and that blends read declared float parameters with finite samples in increasing order.
func (m *AnimGraphMachine) validate(path string, params map[string]string) error {
	if len(m.States) == 0 {
		return loaderr.Errorf(path+".states", "add at least one state", "resource: animgraph machine has no states")
	}
	states := make(map[string]bool, len(m.States))
	for i, st := range m.States {
		sPath := fmt.Sprintf("%s.states[%d]", path, i)
		if st.Name == "" || states[st.Name] {
			return loaderr.Errorf(sPath+".name", "give every state a unique non-empty name", "resource: animgraph state %d has an empty or duplicate name %q", i, st.Name)
		}
		states[st.Name] = true
		if (st.Clip == "") == (st.Blend1D == nil) {
			return loaderr.Errorf(sPath, "give the state either a clip or a blend1d, not both", "resource: animgraph state %q must have exactly one of clip and blend1d", st.Name)
		}
		if b := st.Blend1D; b != nil {
			if params[b.Param] != "float" {
				return loaderr.Errorf(sPath+".blend1d.param", "set param to a parameter declared with type float", "resource: animgraph state %q blends by %q, which is not a float parameter", st.Name, b.Param)
			}
			if len(b.Samples) == 0 {
				return loaderr.Errorf(sPath+".blend1d.samples", "add at least one sample", "resource: animgraph state %q blend has no samples", st.Name)
			}
			for j, smp := range b.Samples {
				smpPath := fmt.Sprintf("%s.blend1d.samples[%d]", sPath, j)
				if smp.Clip == "" {
					return loaderr.Errorf(smpPath+".clip", "set clip to the name of an animation in the model", "resource: animgraph state %q sample %d has no clip", st.Name, j)
				}
				if !isFinite(smp.At) || (j > 0 && smp.At <= b.Samples[j-1].At) {
					return loaderr.Errorf(smpPath+".at", "give samples finite positions in increasing order", "resource: animgraph state %q sample %d at %v must be finite and after the previous sample", st.Name, j, smp.At)
				}
			}
		}
	}
	if !states[m.Entry] {
		return loaderr.Errorf(path+".entry", "set entry to the name of a state in this machine", "resource: animgraph machine entry %q is not a state", m.Entry)
	}
	for i, t := range m.Transitions {
		tPath := fmt.Sprintf("%s.transitions[%d]", path, i)
		if !states[t.From] {
			return loaderr.Errorf(tPath+".from", "set from to the name of a state in this machine", "resource: animgraph transition %d from %q is not a state", i, t.From)
		}
		if !states[t.To] {
			return loaderr.Errorf(tPath+".to", "set to to the name of a state in this machine", "resource: animgraph transition %d to %q is not a state", i, t.To)
		}
		if err := checkNonNegative(tPath+".xfade", "animgraph transition xfade", t.XFade); err != nil {
			return err
		}
	}
	return nil
}
