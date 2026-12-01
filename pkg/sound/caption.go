package sound

import (
	"math"
	"strings"
	"time"
)

// CaptionKind classifies a sound's accessibility caption.
type CaptionKind string

const (
	// CaptionSFX is a standard non-speech sound effect cue (footsteps, door, explosion).
	CaptionSFX CaptionKind = "sfx"
	// CaptionImportant is a critical gameplay or hazard audio cue highlighted assertively
	// and shown by visual sound indicators.
	CaptionImportant CaptionKind = "important"
	// CaptionMusic is a musical cue or track mood indicator.
	CaptionMusic CaptionKind = "music"
	// CaptionChatter is ambient or background character speech.
	CaptionChatter CaptionKind = "chatter"
)

// Caption describes the accessibility caption attached to a sound Effect, Cue, or
// resource.Sound file. Key is an l10n lookup key (or literal fallback label when no
// catalog entry matches), Kind classifies the cue (defaults to CaptionSFX when empty),
// and MinInterval sets a per-sound repeat debounce interval (0 uses the receiver's default).
type Caption struct {
	Key         string
	Kind        CaptionKind
	MinInterval time.Duration
}

// CaptionEvent reports one played captioned sound to a Mixer's caption handler.
type CaptionEvent struct {
	// Caption is the sound's Caption metadata (from PlayOptions, Effect, or Cue).
	Caption Caption
	// Pan is the listener stereo pan in [-1, 1] (-1 left, 0 center, +1 right),
	// computed before the mixer's mono and balance overrides so captions keep the true direction.
	Pan float32
	// Front is the 3D forward projection dot(dir, forward) in [-1, 1] (+1 directly ahead,
	// -1 directly behind), populated when Has3D is true.
	Front float32
	// Angle is the screen-space bearing in radians from the listener toward the source
	// (0 right, +pi/2 down/behind, pi/-pi left, -pi/2 up/ahead), populated when HasAngle is true.
	Angle float32
	// Loudness is the audible playback level in [0, 1] (voice volume * spatial gain * bus * master).
	Loudness float32
	// Positional reports whether the sound was played with a 2D or 3D world position.
	Positional bool
	// Has3D reports whether the playback used a Listener3D (Front is meaningful).
	Has3D bool
	// HasAngle reports whether Angle carries a meaningful bearing (the source was not
	// directly on top of the listener or purely overhead/underfoot).
	HasAngle bool
}

// SetCaptionHandler installs fn to receive a CaptionEvent each time a captioned Effect or Cue
// starts a playback on m. A nil fn removes the handler.
//
// Pair with a11y.BindSoundCaptions to feed an a11y.CaptionTrack (and a11y.SoundIndicatorView)
// automatically without package sound importing package a11y.
func (m *Mixer) SetCaptionHandler(fn func(CaptionEvent)) {
	if m == nil {
		return
	}
	m.captionHandler = fn
}

func (s *Effect) effectiveCaption(opts PlayOptions) Caption {
	if strings.TrimSpace(opts.Caption.Key) != "" {
		return opts.Caption
	}
	return s.Caption
}

func (s *Effect) emitCaptionEvent(opts PlayOptions, pan, front, angle, loudness float32, positional, has3D, hasAngle bool) {
	if s == nil || s.m == nil || s.m.captionHandler == nil {
		return
	}
	cap := s.effectiveCaption(opts)
	if strings.TrimSpace(cap.Key) == "" {
		return
	}
	if cap.Kind == "" {
		cap.Kind = CaptionSFX
	}
	if loudness != loudness || loudness < 0 {
		loudness = 0
	} else if loudness > 1 {
		loudness = 1
	}
	if math.IsNaN(float64(angle)) || math.IsInf(float64(angle), 0) {
		angle = 0
		hasAngle = false
	}
	s.m.captionHandler(CaptionEvent{
		Caption:    cap,
		Pan:        clampPan(pan),
		Front:      clampPan(front),
		Angle:      angle,
		Loudness:   loudness,
		Positional: positional,
		Has3D:      has3D,
		HasAngle:   hasAngle,
	})
}
