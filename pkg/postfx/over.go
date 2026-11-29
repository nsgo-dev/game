package postfx

import "github.com/nsgo-dev/nsgo/core"

// Over draws Children as one effect target. On platforms whose core shader
// effect accepts the postfx Kage program, Chain and its uniforms are applied
// to that target. Until that platform capability is available, the node keeps
// the children unchanged, preserving layout, input and accessibility behavior.
type Over struct {
	Chain           *Chain
	Uniforms        []core.Uniforms
	UniformsFunc    func() []core.Uniforms
	Children        []core.Node
	MaxSampleOffset float64
	Class           string
	Style           core.Style
	StyleFunc       func() core.Style
	OnLayout        func(core.Bounds)
	Ref             *core.Ref
	TestID          string
}

// Render returns a core.ShaderEffect over the children with the chain's uniforms, or with the uniforms UniformsFunc returns each frame when it is set.
func (o Over) Render(*core.Scope) core.Node {
	s := core.ShaderEffect{
		Children:        o.Children,
		MaxSampleOffset: o.MaxSampleOffset,
		Class:           o.Class,
		Style:           o.Style,
		StyleFunc:       o.StyleFunc,
		OnLayout:        o.OnLayout,
		Ref:             o.Ref,
		TestID:          o.TestID,
	}
	if o.Chain != nil {
		s.Uniforms = o.Chain.Uniforms(o.Uniforms)
		if o.UniformsFunc != nil {
			s.UniformsFunc = func() core.Uniforms { return o.Chain.Uniforms(o.UniformsFunc()) }
		}
	}
	return s
}

// OverScreen applies a chain to the whole surface. It currently keeps the
// platform's existing surface because core.ScreenEffect accepts WGSL while
// Chain stores Kage source. The API is ready for the core Kage bridge.
type OverScreen struct {
	Chain           *Chain
	Uniforms        []core.Uniforms
	UniformsFunc    func() []core.Uniforms
	MaxSampleOffset float64
}

// Render returns a core.ScreenEffect with the chain's uniforms, or with the uniforms UniformsFunc returns each frame when it is set.
func (o OverScreen) Render(*core.Scope) core.Node {
	s := core.ScreenEffect{MaxSampleOffset: o.MaxSampleOffset}
	if o.Chain != nil {
		s.Uniforms = o.Chain.Uniforms(o.Uniforms)
		if o.UniformsFunc != nil {
			s.UniformsFunc = func() core.Uniforms { return o.Chain.Uniforms(o.UniformsFunc()) }
		}
	}
	return s
}
