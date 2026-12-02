package render3d

import (
	"sync"
	"sync/atomic"

	"github.com/nsgo-dev/nsgo/gpu"
)

// FrameCaptureVersion is the schema version written to [CapturedFrame.Version].
const FrameCaptureVersion = 1

const (
	defaultCaptureThumbWidth  = 256
	defaultCaptureThumbHeight = 144
	maxCaptureThumbDim        = 512
)

// FrameCaptureOptions configures a single captured frame armed via [FrameCapture.Arm].
type FrameCaptureOptions struct {
	// MaxThumbnailWidth caps the width in pixels of read-back pass target thumbnails (defaults to 256 when <= 0; hard-capped at 512).
	MaxThumbnailWidth int `json:"max_thumbnail_width,omitempty"`
	// MaxThumbnailHeight caps the height in pixels of read-back pass target thumbnails (defaults to 144 when <= 0; hard-capped at 512).
	MaxThumbnailHeight int `json:"max_thumbnail_height,omitempty"`
	// MaxDraws, when > 0, stops executing GPU draw calls after this many draws across the captured frame ("draw up to here" scrubbing). Zero or negative draws the full frame.
	MaxDraws int `json:"max_draws,omitempty"`
	// SkipTargetReadback disables GPU pass target readback thumbnails when true.
	SkipTargetReadback bool `json:"skip_target_readback,omitempty"`
}

// CapturedTarget describes the render target of a captured pass and holds its downsampled thumbnail PNG.
type CapturedTarget struct {
	Label           string `json:"label"`
	Width           int    `json:"width"`
	Height          int    `json:"height"`
	ColorFormat     string `json:"color_format,omitempty"`
	DepthFormat     string `json:"depth_format,omitempty"`
	SampleCount     int    `json:"sample_count,omitempty"`
	LoadColor       string `json:"load_color,omitempty"`
	LoadDepth       string `json:"load_depth,omitempty"`
	ThumbnailWidth  int    `json:"thumbnail_width,omitempty"`
	ThumbnailHeight int    `json:"thumbnail_height,omitempty"`
	PNG             []byte `json:"png,omitempty"`
}

// CapturedDraw records one draw call submitted inside a [CapturedPass].
type CapturedDraw struct {
	// Index is the 1-based sequential draw index across the captured frame.
	Index int `json:"index"`
	// ObjectID is the numeric draw item / object ID.
	ObjectID uint64 `json:"object_id,omitempty"`
	// ObjectName is the human-readable object or node name.
	ObjectName string `json:"object_name,omitempty"`
	// Mesh identifies the mesh name or ID.
	Mesh string `json:"mesh,omitempty"`
	// Material identifies the material name or ID.
	Material string `json:"material,omitempty"`
	// Shader identifies the shader or shading model name.
	Shader string `json:"shader,omitempty"`
	// Keywords lists active shader or material keywords.
	Keywords []string `json:"keywords,omitempty"`
	// PipelineKey identifies the pipeline key or ID.
	PipelineKey string `json:"pipeline_key,omitempty"`
	// BlendState describes the active blend mode ("opaque", "alpha_mask", "alpha_blend", etc.).
	BlendState string `json:"blend_state,omitempty"`
	// DepthState describes depth testing and writing (for example "less/write", "less_equal/read", "disabled").
	DepthState string `json:"depth_state,omitempty"`
	// InstanceCount is the number of instances drawn (>= 1).
	InstanceCount int `json:"instance_count"`
	// Triangles is the triangle count submitted by this draw call.
	Triangles uint64 `json:"triangles"`
	// Vertices is the vertex count submitted by this draw call.
	Vertices uint64 `json:"vertices,omitempty"`
	// Skipped is true when the draw was omitted because of [FrameCaptureOptions.MaxDraws].
	Skipped bool `json:"skipped,omitempty"`
}

// CapturedPass records one render pass in execution order.
type CapturedPass struct {
	Index          int            `json:"index"`
	Label          string         `json:"label"`
	Kind           string         `json:"kind,omitempty"`
	DurationMs     float64        `json:"duration_ms,omitempty"`
	Target         CapturedTarget `json:"target"`
	Draws          []CapturedDraw `json:"draws,omitempty"`
	TotalTriangles uint64         `json:"total_triangles,omitempty"`
	TotalDraws     int            `json:"total_draws,omitempty"`
}

// CapturedFrame is an immutable, JSON-serializable capture of one 3D frame: its ordered render passes, per-draw state, downsampled pass target thumbnails, and live GPU resources.
type CapturedFrame struct {
	Version        int            `json:"version"`
	Frame          uint64         `json:"frame"`
	Width          int            `json:"width"`
	Height         int            `json:"height"`
	MaxDraws       int            `json:"max_draws,omitempty"`
	TotalPasses    int            `json:"total_passes"`
	TotalDraws     int            `json:"total_draws"`
	ExecutedDraws  int            `json:"executed_draws"`
	TotalTriangles uint64         `json:"total_triangles"`
	TextureBytes   uint64         `json:"texture_bytes"`
	BufferBytes    uint64         `json:"buffer_bytes"`
	Passes         []CapturedPass `json:"passes"`
	Resources      []GPUResource  `json:"resources"`
}

type pendingPassReadback struct {
	passIndex int
	tex       *gpu.Texture
	width     int
	height    int
	isDepth   bool
	done      bool
}

// FrameCapture records one 3D frame pass by pass and draw by draw when armed, reads back reduced-size pass target thumbnails via [gpu.Device.ReadTexture], and snapshots live GPU resources from [Resources].
//
// When unarmed, FrameCapture imposes zero allocations and only an atomic boolean check. In release builds (-tags release), FrameCapture compiles to zero-cost no-ops.
type FrameCapture struct {
	armed  atomic.Bool
	active atomic.Bool

	mu          sync.Mutex
	opts        FrameCaptureOptions
	frameSeq    uint64
	current     *CapturedFrame
	currentPass int
	pending     []pendingPassReadback
	last        *CapturedFrame
	onComplete  func(*CapturedFrame)
}

// Clone returns an independent deep copy of f, or nil when f is nil.
func (f *CapturedFrame) Clone() *CapturedFrame {
	if f == nil {
		return nil
	}
	cp := *f
	if len(f.Passes) > 0 {
		cp.Passes = make([]CapturedPass, len(f.Passes))
		for i, p := range f.Passes {
			if len(p.Target.PNG) > 0 {
				p.Target.PNG = append([]byte(nil), p.Target.PNG...)
			}
			if len(p.Draws) > 0 {
				p.Draws = make([]CapturedDraw, len(p.Draws))
				for j, d := range f.Passes[i].Draws {
					if len(d.Keywords) > 0 {
						d.Keywords = append([]string(nil), d.Keywords...)
					}
					p.Draws[j] = d
				}
			}
			cp.Passes[i] = p
		}
	}
	if len(f.Resources) > 0 {
		cp.Resources = append([]GPUResource(nil), f.Resources...)
	}
	return &cp
}
