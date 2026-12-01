package a11y

import (
	"math"

	"github.com/nsgo-dev/nsgo/core"
)

const (
	defaultSoundIndicatorLabel        = "Sound indicator"
	defaultSoundIndicatorRingFraction = float32(0.42)
	defaultSoundIndicatorMinThickness = float32(4)
	defaultSoundIndicatorMaxThickness = float32(12)
	defaultSoundIndicatorMinSweep     = float32(math.Pi / 10) // 18 deg
	defaultSoundIndicatorMaxSweep     = float32(math.Pi / 3)  // 60 deg
)

// SoundIndicatorStyle configures the appearance and behavior of SoundIndicatorView
// and DrawSoundIndicators.
type SoundIndicatorStyle struct {
	// Assist, when non-nil, automatically applies HighContrast, ColorVision, ReduceMotion,
	// and player caption enablement toggles.
	Assist *Assist
	// IncludeSFX, when true, also draws directional arcs for CaptionSFX entries in addition
	// to CaptionImportant entries (default false: important cues only).
	IncludeSFX bool
	// ImportantColor overrides the arc color for CaptionImportant cues when non-zero
	// (defaults to the active palette's Hazard color).
	ImportantColor core.Color
	// SFXColor overrides the arc color for CaptionSFX cues when non-zero
	// (defaults to the active palette's Player / sky-blue color for clear separation from Hazard).
	SFXColor core.Color
	// RingFraction sets the indicator ring radius as a fraction of min(width, height),
	// in (0, 0.5] (default 0.42).
	RingFraction float32
	// MinThickness is the stroke thickness in points at minimum loudness (default 4).
	MinThickness float32
	// MaxThickness is the stroke thickness in points at full loudness (default 12).
	MaxThickness float32
	// MinSweep is the arc span in radians at minimum loudness (default pi/10).
	MinSweep float32
	// MaxSweep is the arc span in radians at full loudness (default pi/3).
	MaxSweep float32
	// TestID overrides the root view's TestID (default "a11y-sound-indicator").
	TestID string
	// Label overrides the canvas accessible label (default "Sound indicator").
	Label string
	// Style merges additional layout/positioning style onto the overlay container.
	Style core.Style
}

// SoundIndicatorView renders a full-bleed non-interactive overlay drawing directional edge arcs
// toward recent important captioned sounds on track, scaled by loudness and honoring Assist's
// ReduceMotion, HighContrast, ColorVision, and caption toggles.
func SoundIndicatorView(cx *core.Scope, track *CaptionTrack, opts SoundIndicatorStyle) core.Node {
	if track == nil {
		return core.View{}
	}
	if track.rev == nil {
		track.rev = core.NewSignal(cx, track.version)
	}
	if track.indicatorRev == nil {
		track.indicatorRev = core.NewSignal(cx, track.indicatorVersion)
	}

	testID := opts.TestID
	if testID == "" {
		testID = "a11y-sound-indicator"
	}
	label := opts.Label
	if label == "" {
		label = defaultSoundIndicatorLabel
	}
	containerStyle := core.Style{
		Position: core.Absolute,
		Top:      core.Pt(0),
		Left:     core.Pt(0),
		Right:    core.Pt(0),
		Bottom:   core.Pt(0),
	}.Merge(opts.Style)

	return core.View{
		TestID:        testID,
		PointerEvents: core.PointerEventsNone,
		Style:         containerStyle,
		Children: []core.Node{
			core.Canvas{
				TestID: testID + "-canvas",
				Label:  label,
				Style: core.Style{
					Width:  core.Pct(100),
					Height: core.Pct(100),
				},
				Draw: func(d *core.Drawing, size core.Size) {
					if track.indicatorRev != nil {
						_ = track.indicatorRev.Get()
					}
					active := track.Active()
					DrawSoundIndicators(d, float32(size.Width), float32(size.Height), active, opts)
				},
			},
		},
	}
}

// DrawSoundIndicators draws directional sound indicator arcs for captions into d for a viewport
// of width x height points. Important directional captions are always drawn (subject to Assist's
// caption toggles); SFX captions are also drawn when opts.IncludeSFX is true.
func DrawSoundIndicators(d *core.Drawing, width, height float32, captions []Caption, opts SoundIndicatorStyle) {
	if d == nil || !(width > 0) || !(height > 0) || math.IsInf(float64(width), 0) || math.IsInf(float64(height), 0) || len(captions) == 0 {
		return
	}

	showImportant := true
	showSFX := opts.IncludeSFX
	reduceMotion := false
	highContrast := false
	vision := VisionNormal
	if opts.Assist != nil {
		showCaptions := opts.Assist.CaptionsEnabled()
		showDialogue := showCaptions && opts.Assist.DialogueCaptionsEnabled()
		showChatter := showCaptions && opts.Assist.ChatterCaptionsEnabled()
		showSounds := opts.Assist.SFXCaptionsEnabled()
		showImportant = showDialogue || showChatter || showSounds
		showSFX = opts.IncludeSFX && showSounds
		reduceMotion = opts.Assist.ReduceMotion()
		highContrast = opts.Assist.HighContrast()
		if highContrast {
			vision = VisionHighContrast
		} else {
			vision = opts.Assist.ColorVision()
		}
	}
	if !showImportant && !showSFX {
		return
	}

	ringFrac := opts.RingFraction
	if ringFrac <= 0 || ringFrac > 0.5 || math.IsNaN(float64(ringFrac)) {
		ringFrac = defaultSoundIndicatorRingFraction
	}
	minThick := opts.MinThickness
	if minThick <= 0 || math.IsNaN(float64(minThick)) || math.IsInf(float64(minThick), 0) {
		minThick = defaultSoundIndicatorMinThickness
	}
	maxThick := opts.MaxThickness
	if maxThick <= 0 || math.IsNaN(float64(maxThick)) || math.IsInf(float64(maxThick), 0) {
		maxThick = defaultSoundIndicatorMaxThickness
	}
	if maxThick < minThick {
		maxThick = minThick
	}
	minSweep := opts.MinSweep
	if minSweep <= 0 || math.IsNaN(float64(minSweep)) || math.IsInf(float64(minSweep), 0) {
		minSweep = defaultSoundIndicatorMinSweep
	}
	maxSweep := opts.MaxSweep
	if maxSweep <= 0 || math.IsNaN(float64(maxSweep)) || math.IsInf(float64(maxSweep), 0) {
		maxSweep = defaultSoundIndicatorMaxSweep
	}
	if maxSweep < minSweep {
		maxSweep = minSweep
	}

	pal := PaletteFor(vision)
	impColor := opts.ImportantColor
	if impColor == 0 {
		impColor = pal.Hazard
	}
	sfxColor := opts.SFXColor
	if sfxColor == 0 {
		sfxColor = pal.Player
	}

	backingColor := core.RGBA(0x0B0D12, 0.78)
	backingPad := float32(4)
	if highContrast {
		backingColor = pal.Background
		backingPad = 6
		impColor = EnsureContrast(impColor, pal.Background, 7.0)
		sfxColor = EnsureContrast(sfxColor, pal.Background, 7.0)
	}

	cx := width * 0.5
	cy := height * 0.5
	minDim := min(width, height)
	pointerHead := float32(8)
	baseRadius := minDim * ringFrac
	maxAllowedRadius := minDim*0.5 - maxThick*0.5 - backingPad - pointerHead - 2
	if maxAllowedRadius > 8 && baseRadius > maxAllowedRadius {
		baseRadius = maxAllowedRadius
	}
	if baseRadius < 8 {
		return
	}

	for _, c := range captions {
		var col core.Color
		switch c.Kind {
		case CaptionImportant:
			if !showImportant {
				continue
			}
			col = impColor
		case CaptionSFX:
			if !showSFX {
				continue
			}
			col = sfxColor
		default:
			continue
		}

		angle, ok := captionIndicatorAngle(c)
		if !ok {
			continue
		}

		loudness := c.Loudness
		if loudness <= 0 || math.IsNaN(float64(loudness)) {
			loudness = 1
		}
		loudness = clampFloat32(loudness, 0.15, 1)

		life := float32(1)
		if c.Duration > 0 {
			life = clampFloat32(float32(c.Remaining)/float32(c.Duration), 0, 1)
		}

		radius := baseRadius
		alpha := float32(0.95)
		if !reduceMotion {
			alpha = 0.25 + 0.75*life
			age := 1 - life
			if age < 0.15 {
				pulse := (1 - age/0.15) * 4 * loudness
				radius += pulse
			}
		}

		thick := minThick + (maxThick-minThick)*loudness
		if highContrast {
			thick += 2
		}
		sweep := minSweep + (maxSweep-minSweep)*loudness
		a0 := angle - sweep*0.5
		a1 := angle + sweep*0.5

		// Draw dark backing arc, colored arc, and outward directional chevron.
		d.Save()
		d.SetAlpha(alpha)
		d.SetLineCap(core.CapRound)

		d.SetLineWidth(thick + backingPad)
		d.SetStrokeColor(backingColor)
		d.BeginPath()
		d.Arc(cx, cy, radius, a0, a1, false)
		d.Stroke()

		d.SetLineWidth(thick)
		d.SetStrokeColor(col)
		d.BeginPath()
		d.Arc(cx, cy, radius, a0, a1, false)
		d.Stroke()

		drawIndicatorChevron(d, cx, cy, radius, angle, thick, backingPad, pointerHead*(0.65+0.35*loudness), backingColor, col)
		d.Restore()
	}
}

func drawIndicatorChevron(d *core.Drawing, cx, cy, radius, angle, thick, backingPad, headLen float32, backing, fill core.Color) {
	ux := float32(math.Cos(float64(angle)))
	uy := float32(math.Sin(float64(angle)))
	tx := -uy
	ty := ux

	baseR := radius + thick*0.5 + backingPad*0.5 + 2
	tipR := baseR + headLen
	halfW := headLen * 0.75

	// Backing triangle for contrast against arbitrary game art.
	pad := float32(2)
	bTipX := cx + ux*(tipR+pad)
	bTipY := cy + uy*(tipR+pad)
	bLeftX := cx + ux*(baseR-1) + tx*(halfW+pad)
	bLeftY := cy + uy*(baseR-1) + ty*(halfW+pad)
	bRightX := cx + ux*(baseR-1) - tx*(halfW+pad)
	bRightY := cy + uy*(baseR-1) - ty*(halfW+pad)

	d.SetFillColor(backing)
	d.BeginPath()
	d.MoveTo(bTipX, bTipY)
	d.LineTo(bLeftX, bLeftY)
	d.LineTo(bRightX, bRightY)
	d.ClosePath()
	d.Fill()

	// Foreground colored triangle.
	tipX := cx + ux*tipR
	tipY := cy + uy*tipR
	leftX := cx + ux*baseR + tx*halfW
	leftY := cy + uy*baseR + ty*halfW
	rightX := cx + ux*baseR - tx*halfW
	rightY := cy + uy*baseR - ty*halfW

	d.SetFillColor(fill)
	d.BeginPath()
	d.MoveTo(tipX, tipY)
	d.LineTo(leftX, leftY)
	d.LineTo(rightX, rightY)
	d.ClosePath()
	d.Fill()
}

func captionIndicatorAngle(c Caption) (float32, bool) {
	if c.HasAngle && !math.IsNaN(float64(c.Angle)) && !math.IsInf(float64(c.Angle), 0) {
		return c.Angle, true
	}
	if c.Has3D {
		if math.Hypot(float64(c.Direction), float64(c.Front)) >= float64(directionalThreshold) {
			return float32(math.Atan2(float64(-c.Front), float64(c.Direction))), true
		}
		return 0, false
	}
	if c.Direction <= -directionalThreshold {
		return float32(math.Pi), true
	}
	if c.Direction >= directionalThreshold {
		return 0, true
	}
	return 0, false
}
