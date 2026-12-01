package resource

import (
	"fmt"

	"github.com/nsgo-dev/game/pkg/loaderr"
)

// AnimGraph is a text-authored 3D animation graph with layers, state machines, blend spaces, one-shots, blend/additive nodes, time modifiers and named bone masks.
type AnimGraph struct {
	Header `yaml:",inline"`
	Name   string           `yaml:"name,omitempty"`
	Model  string           `yaml:"model"`
	Params []AnimGraphParam `yaml:"params,omitempty"`
	Root   AnimGraphRoot    `yaml:"root"`
}

// AnimGraphParam declares one parameter the game sets to drive the graph, by name and type ("float", "bool" or "trigger").
type AnimGraphParam struct {
	Name string `yaml:"name"`
	Type string `yaml:"type"`
}

// AnimGraphRoot is the graph's layers, blended in order.
type AnimGraphRoot struct {
	Layers []AnimGraphLayer `yaml:"layers"`
}

// AnimGraphLayer is one layer of the graph: exactly one pose source (machine, oneShot, clip, blend1d, blend2d, blend or add), optionally modified by timeScale/timeSeek, masked to a branch or set of bones by name, weighted, and combined with the layers below it by Mode.
type AnimGraphLayer struct {
	Name        string              `yaml:"name"`
	Machine     *AnimGraphMachine   `yaml:"machine,omitempty"`
	OneShot     *AnimGraphOneShot   `yaml:"oneShot,omitempty"`
	Clip        string              `yaml:"clip,omitempty"`
	Blend1D     *AnimGraphBlend1D   `yaml:"blend1d,omitempty"`
	Blend2D     *AnimGraphBlend2D   `yaml:"blend2d,omitempty"`
	Blend       *AnimGraphBlend     `yaml:"blend,omitempty"`
	Add         *AnimGraphAdd       `yaml:"add,omitempty"`
	Loop        *bool               `yaml:"loop,omitempty"`
	TimeScale   *AnimGraphTimeScale `yaml:"timeScale,omitempty"`
	TimeSeek    *AnimGraphTimeSeek  `yaml:"timeSeek,omitempty"`
	Mask        *AnimGraphMask      `yaml:"mask,omitempty"`
	Mode        string              `yaml:"mode,omitempty"`
	Weight      *float32            `yaml:"weight,omitempty"`
	WeightParam string              `yaml:"weightParam,omitempty"`
}

// AnimGraphMachine is a state machine that starts in Entry and moves between States along Transitions.
type AnimGraphMachine struct {
	Entry       string                `yaml:"entry"`
	States      []AnimGraphState      `yaml:"states"`
	Transitions []AnimGraphTransition `yaml:"transitions,omitempty"`
}

// AnimGraphState is one state of a machine, playing a clip, a 1D blend space, or a 2D blend space, with optional loop override, speed, timeScale and timeSeek modifiers.
type AnimGraphState struct {
	Name      string              `yaml:"name"`
	Clip      string              `yaml:"clip,omitempty"`
	Blend1D   *AnimGraphBlend1D   `yaml:"blend1d,omitempty"`
	Blend2D   *AnimGraphBlend2D   `yaml:"blend2d,omitempty"`
	Loop      *bool               `yaml:"loop,omitempty"`
	Speed     float32             `yaml:"speed,omitempty"`
	TimeScale *AnimGraphTimeScale `yaml:"timeScale,omitempty"`
	TimeSeek  *AnimGraphTimeSeek  `yaml:"timeSeek,omitempty"`
}

// AnimGraphBlend1D blends the clips of Samples by the value of the float parameter Param.
type AnimGraphBlend1D struct {
	Param   string            `yaml:"param"`
	Samples []AnimGraphSample `yaml:"samples"`
}

// AnimGraphSample places a clip at the value At of a 1D blend's parameter, with an optional normalized foot-phase offset.
type AnimGraphSample struct {
	At              float32 `yaml:"at"`
	Clip            string  `yaml:"clip"`
	FootPhaseOffset float32 `yaml:"footPhaseOffset,omitempty"`
}

// AnimGraphBlend2D blends the clips of Samples by two float parameters ParamX and ParamY.
type AnimGraphBlend2D struct {
	ParamX  string              `yaml:"paramX"`
	ParamY  string              `yaml:"paramY"`
	Samples []AnimGraphSample2D `yaml:"samples"`
}

// AnimGraphSample2D places a clip at the 2D coordinate (X, Y) of a 2D blend space, with an optional normalized foot-phase offset.
type AnimGraphSample2D struct {
	X               float32 `yaml:"x"`
	Y               float32 `yaml:"y"`
	Clip            string  `yaml:"clip"`
	FootPhaseOffset float32 `yaml:"footPhaseOffset,omitempty"`
}

// AnimGraphBlend blends between two clips A and B by Weight (in [0, 1]) or a float parameter Param.
type AnimGraphBlend struct {
	A      string   `yaml:"a"`
	B      string   `yaml:"b"`
	Param  string   `yaml:"param,omitempty"`
	Weight *float32 `yaml:"weight,omitempty"`
	Loop   *bool    `yaml:"loop,omitempty"`
}

// AnimGraphAdd applies an additive clip (optionally computed relative to the reference clip Ref at time 0) at Amount (in [0, 1]) or a float parameter Param.
type AnimGraphAdd struct {
	Clip   string   `yaml:"clip"`
	Ref    string   `yaml:"ref,omitempty"`
	Param  string   `yaml:"param,omitempty"`
	Amount *float32 `yaml:"amount,omitempty"`
	Loop   *bool    `yaml:"loop,omitempty"`
}

// AnimGraphTimeScale scales playback speed by a fixed non-negative Scale, a float parameter Param, or both multiplied together.
type AnimGraphTimeScale struct {
	Scale *float32 `yaml:"scale,omitempty"`
	Param string   `yaml:"param,omitempty"`
}

// AnimGraphTimeSeek seeks playback to a fixed non-negative Time (in seconds) or a float parameter Param.
type AnimGraphTimeSeek struct {
	Time  *float32 `yaml:"time,omitempty"`
	Param string   `yaml:"param,omitempty"`
}

// AnimGraphTransition moves a machine from From (a state name or "*" for any state) to To when its condition holds, cross-fading over XFade seconds.
type AnimGraphTransition struct {
	From  string  `yaml:"from"`
	To    string  `yaml:"to"`
	When  string  `yaml:"when,omitempty"`
	XFade float32 `yaml:"xfade,omitempty"`
}

// AnimGraphOneShot plays a clip once when its fire trigger parameter is set, fading in and out over the given seconds and returning automatically when done.
type AnimGraphOneShot struct {
	Clip    string  `yaml:"clip"`
	Fire    string  `yaml:"fire"`
	FadeIn  float32 `yaml:"fadeIn,omitempty"`
	FadeOut float32 `yaml:"fadeOut,omitempty"`
}

// AnimGraphMask limits a layer to the skeleton branch rooted at Branch (at Weight) and/or explicit per-bone weights in Bones, all addressed by bone name.
type AnimGraphMask struct {
	Branch string                `yaml:"branch,omitempty"`
	Weight float32               `yaml:"weight,omitempty"`
	Bones  []AnimGraphBoneWeight `yaml:"bones,omitempty"`
}

// AnimGraphBoneWeight sets the blend weight (in [0, 1]) of one named bone in an AnimGraphMask.
type AnimGraphBoneWeight struct {
	Bone   string  `yaml:"bone"`
	Weight float32 `yaml:"weight"`
}

// Kind returns KindAnimGraph.
func (a *AnimGraph) Kind() Kind { return KindAnimGraph }

// Validate checks the header, the model path, that parameters have unique names and a type of float, bool or trigger, and that layers have unique names and exactly one pose source whose states, transitions, blends, parameters, time modifiers, masks, weights and modes are consistent, returning a *loaderr.Error naming the field at fault.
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
		sources := 0
		if l.Machine != nil {
			sources++
		}
		if l.OneShot != nil {
			sources++
		}
		if l.Clip != "" {
			sources++
		}
		if l.Blend1D != nil {
			sources++
		}
		if l.Blend2D != nil {
			sources++
		}
		if l.Blend != nil {
			sources++
		}
		if l.Add != nil {
			sources++
		}
		if sources != 1 {
			return loaderr.Errorf(path, "give the layer exactly one of machine, oneShot, clip, blend1d, blend2d, blend or add", "resource: animgraph layer %q must have exactly one pose source", l.Name)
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
		if l.Blend1D != nil {
			if err := l.Blend1D.validate(path+".blend1d", fmt.Sprintf("layer %q", l.Name), params); err != nil {
				return err
			}
		}
		if l.Blend2D != nil {
			if err := l.Blend2D.validate(path+".blend2d", fmt.Sprintf("layer %q", l.Name), params); err != nil {
				return err
			}
		}
		if b := l.Blend; b != nil {
			if err := b.validate(path+".blend", l.Name, params); err != nil {
				return err
			}
		}
		if ad := l.Add; ad != nil {
			if err := ad.validate(path+".add", l.Name, params); err != nil {
				return err
			}
		}
		if l.TimeScale != nil {
			if err := l.TimeScale.validate(path+".timeScale", fmt.Sprintf("layer %q", l.Name), params); err != nil {
				return err
			}
		}
		if l.TimeSeek != nil {
			if err := l.TimeSeek.validate(path+".timeSeek", fmt.Sprintf("layer %q", l.Name), params); err != nil {
				return err
			}
		}
		if m := l.Mask; m != nil {
			if m.Branch == "" && len(m.Bones) == 0 {
				return loaderr.Errorf(path+".mask.branch", "set branch to the name of the bone that roots the masked branch, or list explicit bones", "resource: animgraph layer %q mask has no branch or bones", l.Name)
			}
			if !isFinite(m.Weight) || m.Weight < 0 || m.Weight > 1 {
				return loaderr.Errorf(path+".mask.weight", "set weight to a number in [0, 1]", "resource: animgraph layer %q mask weight %v must be in [0, 1]", l.Name, m.Weight)
			}
			for j, bw := range m.Bones {
				bPath := fmt.Sprintf("%s.mask.bones[%d]", path, j)
				if bw.Bone == "" {
					return loaderr.Errorf(bPath+".bone", "set bone to a bone name in the model's skeleton", "resource: animgraph layer %q mask bone %d has no name", l.Name, j)
				}
				if !isFinite(bw.Weight) || bw.Weight < 0 || bw.Weight > 1 {
					return loaderr.Errorf(bPath+".weight", "set weight to a number in [0, 1]", "resource: animgraph layer %q mask bone %q weight %v must be in [0, 1]", l.Name, bw.Bone, bw.Weight)
				}
			}
		}
		switch l.Mode {
		case "", "override", "additive":
		default:
			return loaderr.Errorf(path+".mode", "set mode to override or additive, or omit it", "resource: animgraph layer %q mode %q is invalid", l.Name, l.Mode)
		}
		if l.Weight != nil && (!isFinite(*l.Weight) || *l.Weight < 0 || *l.Weight > 1) {
			return loaderr.Errorf(path+".weight", "set weight to a number in [0, 1]", "resource: animgraph layer %q weight %v must be in [0, 1]", l.Name, *l.Weight)
		}
		if l.WeightParam != "" && params[l.WeightParam] != "float" {
			return loaderr.Errorf(path+".weightParam", "set weightParam to a parameter declared with type float", "resource: animgraph layer %q weightParam %q is not a float parameter", l.Name, l.WeightParam)
		}
	}
	return nil
}

// validate checks that the machine's states have unique names and exactly one of a clip, blend1d or blend2d, that Entry and every transition name a state (or "*" for transition From), and that blends and modifiers read declared float parameters with valid values.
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
		sources := 0
		if st.Clip != "" {
			sources++
		}
		if st.Blend1D != nil {
			sources++
		}
		if st.Blend2D != nil {
			sources++
		}
		if sources != 1 {
			return loaderr.Errorf(sPath, "give the state exactly one of clip, blend1d or blend2d", "resource: animgraph state %q must have exactly one of clip, blend1d and blend2d", st.Name)
		}
		if !isFinite(st.Speed) {
			return loaderr.Errorf(sPath+".speed", "set speed to a finite number", "resource: animgraph state %q speed %v must be finite", st.Name, st.Speed)
		}
		if st.Blend1D != nil {
			if err := st.Blend1D.validate(sPath+".blend1d", fmt.Sprintf("state %q", st.Name), params); err != nil {
				return err
			}
		}
		if st.Blend2D != nil {
			if err := st.Blend2D.validate(sPath+".blend2d", fmt.Sprintf("state %q", st.Name), params); err != nil {
				return err
			}
		}
		if st.TimeScale != nil {
			if err := st.TimeScale.validate(sPath+".timeScale", fmt.Sprintf("state %q", st.Name), params); err != nil {
				return err
			}
		}
		if st.TimeSeek != nil {
			if err := st.TimeSeek.validate(sPath+".timeSeek", fmt.Sprintf("state %q", st.Name), params); err != nil {
				return err
			}
		}
	}
	if !states[m.Entry] {
		return loaderr.Errorf(path+".entry", "set entry to the name of a state in this machine", "resource: animgraph machine entry %q is not a state", m.Entry)
	}
	for i, t := range m.Transitions {
		tPath := fmt.Sprintf("%s.transitions[%d]", path, i)
		if t.From != "*" && !states[t.From] {
			return loaderr.Errorf(tPath+".from", "set from to the name of a state in this machine, or * for any state", "resource: animgraph transition %d from %q is not a state", i, t.From)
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

func (b *AnimGraphBlend1D) validate(path, owner string, params map[string]string) error {
	if params[b.Param] != "float" {
		return loaderr.Errorf(path+".param", "set param to a parameter declared with type float", "resource: animgraph %s blends by %q, which is not a float parameter", owner, b.Param)
	}
	if len(b.Samples) == 0 {
		return loaderr.Errorf(path+".samples", "add at least one sample", "resource: animgraph %s blend has no samples", owner)
	}
	for j, smp := range b.Samples {
		smpPath := fmt.Sprintf("%s.samples[%d]", path, j)
		if smp.Clip == "" {
			return loaderr.Errorf(smpPath+".clip", "set clip to the name of an animation in the model", "resource: animgraph %s sample %d has no clip", owner, j)
		}
		if !isFinite(smp.At) || (j > 0 && smp.At <= b.Samples[j-1].At) {
			return loaderr.Errorf(smpPath+".at", "give samples finite positions in increasing order", "resource: animgraph %s sample %d at %v must be finite and after the previous sample", owner, j, smp.At)
		}
		if !isFinite(smp.FootPhaseOffset) {
			return loaderr.Errorf(smpPath+".footPhaseOffset", "set footPhaseOffset to a finite number", "resource: animgraph %s sample %d footPhaseOffset %v must be finite", owner, j, smp.FootPhaseOffset)
		}
	}
	return nil
}

func (b *AnimGraphBlend2D) validate(path, owner string, params map[string]string) error {
	if params[b.ParamX] != "float" {
		return loaderr.Errorf(path+".paramX", "set paramX to a parameter declared with type float", "resource: animgraph %s blend2d paramX %q is not a float parameter", owner, b.ParamX)
	}
	if params[b.ParamY] != "float" {
		return loaderr.Errorf(path+".paramY", "set paramY to a parameter declared with type float", "resource: animgraph %s blend2d paramY %q is not a float parameter", owner, b.ParamY)
	}
	if len(b.Samples) == 0 {
		return loaderr.Errorf(path+".samples", "add at least one sample", "resource: animgraph %s blend2d has no samples", owner)
	}
	for j, smp := range b.Samples {
		smpPath := fmt.Sprintf("%s.samples[%d]", path, j)
		if smp.Clip == "" {
			return loaderr.Errorf(smpPath+".clip", "set clip to the name of an animation in the model", "resource: animgraph %s blend2d sample %d has no clip", owner, j)
		}
		if !isFinite(smp.X) {
			return loaderr.Errorf(smpPath+".x", "set x to a finite number", "resource: animgraph %s blend2d sample %d x %v must be finite", owner, j, smp.X)
		}
		if !isFinite(smp.Y) {
			return loaderr.Errorf(smpPath+".y", "set y to a finite number", "resource: animgraph %s blend2d sample %d y %v must be finite", owner, j, smp.Y)
		}
		if !isFinite(smp.FootPhaseOffset) {
			return loaderr.Errorf(smpPath+".footPhaseOffset", "set footPhaseOffset to a finite number", "resource: animgraph %s blend2d sample %d footPhaseOffset %v must be finite", owner, j, smp.FootPhaseOffset)
		}
	}
	return nil
}

func (b *AnimGraphBlend) validate(path, layerName string, params map[string]string) error {
	if b.A == "" {
		return loaderr.Errorf(path+".a", "set a to the name of an animation in the model", "resource: animgraph layer %q blend has no clip a", layerName)
	}
	if b.B == "" {
		return loaderr.Errorf(path+".b", "set b to the name of an animation in the model", "resource: animgraph layer %q blend has no clip b", layerName)
	}
	if b.Param != "" && params[b.Param] != "float" {
		return loaderr.Errorf(path+".param", "set param to a parameter declared with type float", "resource: animgraph layer %q blend param %q is not a float parameter", layerName, b.Param)
	}
	if b.Weight != nil && (!isFinite(*b.Weight) || *b.Weight < 0 || *b.Weight > 1) {
		return loaderr.Errorf(path+".weight", "set weight to a number in [0, 1]", "resource: animgraph layer %q blend weight %v must be in [0, 1]", layerName, *b.Weight)
	}
	return nil
}

func (a *AnimGraphAdd) validate(path, layerName string, params map[string]string) error {
	if a.Clip == "" {
		return loaderr.Errorf(path+".clip", "set clip to the name of an animation in the model", "resource: animgraph layer %q add has no clip", layerName)
	}
	if a.Param != "" && params[a.Param] != "float" {
		return loaderr.Errorf(path+".param", "set param to a parameter declared with type float", "resource: animgraph layer %q add param %q is not a float parameter", layerName, a.Param)
	}
	if a.Amount != nil && (!isFinite(*a.Amount) || *a.Amount < 0 || *a.Amount > 1) {
		return loaderr.Errorf(path+".amount", "set amount to a number in [0, 1]", "resource: animgraph layer %q add amount %v must be in [0, 1]", layerName, *a.Amount)
	}
	return nil
}

func (ts *AnimGraphTimeScale) validate(path, owner string, params map[string]string) error {
	if ts.Scale == nil && ts.Param == "" {
		return loaderr.Errorf(path, "set scale, param, or both on timeScale", "resource: animgraph %s timeScale sets neither scale nor param", owner)
	}
	if ts.Scale != nil {
		if err := checkNonNegative(path+".scale", "animgraph timeScale scale", *ts.Scale); err != nil {
			return err
		}
	}
	if ts.Param != "" && params[ts.Param] != "float" {
		return loaderr.Errorf(path+".param", "set param to a parameter declared with type float", "resource: animgraph %s timeScale param %q is not a float parameter", owner, ts.Param)
	}
	return nil
}

func (ts *AnimGraphTimeSeek) validate(path, owner string, params map[string]string) error {
	if ts.Time == nil && ts.Param == "" {
		return loaderr.Errorf(path, "set time, param, or both on timeSeek", "resource: animgraph %s timeSeek sets neither time nor param", owner)
	}
	if ts.Time != nil {
		if err := checkNonNegative(path+".time", "animgraph timeSeek time", *ts.Time); err != nil {
			return err
		}
	}
	if ts.Param != "" && params[ts.Param] != "float" {
		return loaderr.Errorf(path+".param", "set param to a parameter declared with type float", "resource: animgraph %s timeSeek param %q is not a float parameter", owner, ts.Param)
	}
	return nil
}
