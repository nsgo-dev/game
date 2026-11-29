package resource

import (
	"fmt"
	"github.com/nsgo-dev/game/pkg/loaderr"
	"io/fs"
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

// Validate checks the header, that the model path is a valid relative path, that parameter names are unique and non-empty and that every layer has a name.
func (a *AnimGraph) Validate() error {
	if a == nil {
		return loaderr.Errorf("", "provide animgraph", "resource: nil animgraph")
	}
	if err := a.Header.validate(KindAnimGraph); err != nil {
		return err
	}
	if !fs.ValidPath(a.Model) || a.Model == "." {
		return fmt.Errorf("resource: animgraph model path is invalid")
	}
	seen := map[string]bool{}
	for _, p := range a.Params {
		if p.Name == "" || seen[p.Name] {
			return fmt.Errorf("resource: animgraph duplicate parameter")
		}
		seen[p.Name] = true
	}
	for _, l := range a.Root.Layers {
		if l.Name == "" {
			return fmt.Errorf("resource: animgraph layer has empty name")
		}
	}
	return nil
}
