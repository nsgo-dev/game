package resource

import (
	"fmt"
	"maps"
	"math"
	"slices"
	"sort"

	"github.com/nsgo-dev/game/pkg/loaderr"
)

// Interp is how a key's value moves to the next key's.
type Interp string

const (
	// InterpLinear moves in a straight line; it is the default when a key leaves interp empty.
	InterpLinear Interp = "linear"
	// InterpStep holds the key's value until the next key.
	InterpStep Interp = "step"
	// InterpSmooth eases in and out with a smoothstep.
	InterpSmooth Interp = "smooth"

	// InterpSineIn starts slowly and accelerates along a quarter sine wave.
	InterpSineIn Interp = "sine_in"
	// InterpSineOut decelerates smoothly along a quarter sine wave.
	InterpSineOut Interp = "sine_out"
	// InterpSineInOut eases in and out along a half sine wave.
	InterpSineInOut Interp = "sine_in_out"

	// InterpQuadIn accelerates quadratically from zero velocity.
	InterpQuadIn Interp = "quad_in"
	// InterpQuadOut decelerates quadratically to zero velocity.
	InterpQuadOut Interp = "quad_out"
	// InterpQuadInOut accelerates quadratically for the first half and decelerates for the second.
	InterpQuadInOut Interp = "quad_in_out"

	// InterpCubicIn accelerates cubically from zero velocity.
	InterpCubicIn Interp = "cubic_in"
	// InterpCubicOut decelerates cubically to zero velocity.
	InterpCubicOut Interp = "cubic_out"
	// InterpCubicInOut accelerates cubically for the first half and decelerates for the second.
	InterpCubicInOut Interp = "cubic_in_out"

	// InterpExpoIn stays near the start and accelerates sharply near the end.
	InterpExpoIn Interp = "expo_in"
	// InterpExpoOut shoots out quickly and settles exponentially at the target.
	InterpExpoOut Interp = "expo_out"
	// InterpExpoInOut accelerates and decelerates exponentially around the midpoint.
	InterpExpoInOut Interp = "expo_in_out"

	// InterpBackIn pulls slightly past the start before accelerating toward the target.
	InterpBackIn Interp = "back_in"
	// InterpBackOut overshoots the target slightly and settles back onto it.
	InterpBackOut Interp = "back_out"
	// InterpBackInOut pulls back at the start and overshoots at the end.
	InterpBackInOut Interp = "back_in_out"

	// InterpBounceIn bounces away from the start before accelerating into the target.
	InterpBounceIn Interp = "bounce_in"
	// InterpBounceOut bounces off the target until settling onto it.
	InterpBounceOut Interp = "bounce_out"
	// InterpBounceInOut bounces at both the start and the end.
	InterpBounceInOut Interp = "bounce_in_out"

	// InterpElasticIn oscillates with growing amplitude before snapping toward the target.
	InterpElasticIn Interp = "elastic_in"
	// InterpElasticOut overshoots the target and oscillates with decaying amplitude onto it.
	InterpElasticOut Interp = "elastic_out"
	// InterpElasticInOut oscillates elastically at both the start and the end.
	InterpElasticInOut Interp = "elastic_in_out"
)

var allInterps = []Interp{
	InterpLinear,
	InterpSmooth,
	InterpStep,
	InterpSineIn,
	InterpSineOut,
	InterpSineInOut,
	InterpQuadIn,
	InterpQuadOut,
	InterpQuadInOut,
	InterpCubicIn,
	InterpCubicOut,
	InterpCubicInOut,
	InterpExpoIn,
	InterpExpoOut,
	InterpExpoInOut,
	InterpBackIn,
	InterpBackOut,
	InterpBackInOut,
	InterpBounceIn,
	InterpBounceOut,
	InterpBounceInOut,
	InterpElasticIn,
	InterpElasticOut,
	InterpElasticInOut,
}

// Interps returns every supported key interpolation mode in canonical display order.
func Interps() []Interp {
	return slices.Clone(allInterps)
}

// Valid reports whether interp is one of the recognized interpolation modes (not empty).
func (interp Interp) Valid() bool {
	switch interp {
	case InterpLinear, InterpStep, InterpSmooth,
		InterpSineIn, InterpSineOut, InterpSineInOut,
		InterpQuadIn, InterpQuadOut, InterpQuadInOut,
		InterpCubicIn, InterpCubicOut, InterpCubicInOut,
		InterpExpoIn, InterpExpoOut, InterpExpoInOut,
		InterpBackIn, InterpBackOut, InterpBackInOut,
		InterpBounceIn, InterpBounceOut, InterpBounceInOut,
		InterpElasticIn, InterpElasticOut, InterpElasticInOut:
		return true
	default:
		return false
	}
}

const (
	interpBackS     = 1.70158
	interpElasticC4 = 2 * math.Pi / 3
)

// Eval evaluates interp at normalized segment progress t in [0, 1], pinning endpoints exactly
// so Eval(0) == 0 and Eval(1) == 1 (including for InterpStep, which holds 0 for t < 1 and steps to 1 at t >= 1).
// An empty or unrecognized interp evaluates as InterpLinear.
func (interp Interp) Eval(t float64) float64 {
	if t <= 0 || math.IsNaN(t) {
		return 0
	}
	if t >= 1 {
		return 1
	}
	switch interp {
	case InterpStep:
		return 0
	case InterpSmooth:
		return t * t * (3 - 2*t)
	case InterpSineIn:
		return evalSineIn(t)
	case InterpSineOut:
		return 1 - evalSineIn(1-t)
	case InterpSineInOut:
		return evalInOut(t, evalSineIn, func(u float64) float64 { return 1 - evalSineIn(1-u) })
	case InterpQuadIn:
		return evalQuadIn(t)
	case InterpQuadOut:
		return 1 - evalQuadIn(1-t)
	case InterpQuadInOut:
		return evalInOut(t, evalQuadIn, func(u float64) float64 { return 1 - evalQuadIn(1-u) })
	case InterpCubicIn:
		return evalCubicIn(t)
	case InterpCubicOut:
		return 1 - evalCubicIn(1-t)
	case InterpCubicInOut:
		return evalInOut(t, evalCubicIn, func(u float64) float64 { return 1 - evalCubicIn(1-u) })
	case InterpExpoIn:
		return evalExpoIn(t)
	case InterpExpoOut:
		return evalExpoOut(t)
	case InterpExpoInOut:
		return evalInOut(t, evalExpoIn, evalExpoOut)
	case InterpBackIn:
		return t * t * ((interpBackS+1)*t - interpBackS)
	case InterpBackOut:
		u := t - 1
		return 1 + u*u*((interpBackS+1)*u+interpBackS)
	case InterpBackInOut:
		const c2 = interpBackS * 1.525
		if t < 0.5 {
			x := 2 * t
			return 0.5 * x * x * ((c2+1)*x - c2)
		}
		x := 2*t - 2
		return 0.5*x*x*((c2+1)*x+c2) + 1
	case InterpBounceIn:
		return evalBounceIn(t)
	case InterpBounceOut:
		return evalBounceOut(t)
	case InterpBounceInOut:
		return evalInOut(t, evalBounceIn, evalBounceOut)
	case InterpElasticIn:
		return evalElasticIn(t)
	case InterpElasticOut:
		return evalElasticOut(t)
	case InterpElasticInOut:
		return evalInOut(t, evalElasticIn, evalElasticOut)
	default:
		return t
	}
}

func evalInOut(t float64, in, out func(float64) float64) float64 {
	if t < 0.5 {
		return 0.5 * in(2*t)
	}
	return 0.5 + 0.5*out(2*t-1)
}

func evalSineIn(t float64) float64  { return 1 - math.Cos(t*math.Pi/2) }
func evalQuadIn(t float64) float64  { return t * t }
func evalCubicIn(t float64) float64 { return t * t * t }
func evalExpoIn(t float64) float64 {
	if t <= 0 {
		return 0
	}
	return math.Pow(2, 10*(t-1))
}
func evalExpoOut(t float64) float64 {
	if t >= 1 {
		return 1
	}
	return 1 - math.Pow(2, -10*t)
}
func evalBounceOut(t float64) float64 {
	const n1 = 7.5625
	const d1 = 2.75
	switch {
	case t < 1/d1:
		return n1 * t * t
	case t < 2/d1:
		t -= 1.5 / d1
		return n1*t*t + 0.75
	case t < 2.5/d1:
		t -= 2.25 / d1
		return n1*t*t + 0.9375
	default:
		t -= 2.625 / d1
		return n1*t*t + 0.984375
	}
}
func evalBounceIn(t float64) float64 { return 1 - evalBounceOut(1-t) }
func evalElasticIn(t float64) float64 {
	if t <= 0 || t >= 1 {
		return t
	}
	return -math.Pow(2, 10*(t-1)) * math.Sin((10*t-10.75)*interpElasticC4)
}
func evalElasticOut(t float64) float64 {
	if t <= 0 || t >= 1 {
		return t
	}
	return math.Pow(2, -10*t)*math.Sin((10*t-0.75)*interpElasticC4) + 1
}

// Key is one keyed value on a Curve or a numeric animation Track.
type Key struct {
	// Time is where the key sits; keys must be in strictly increasing Time order.
	Time float32 `yaml:"time"`
	// Value is the value at Time.
	Value float32 `yaml:"value"`
	// Interp is how the value moves from this key to the next; empty is InterpLinear.
	Interp Interp `yaml:"interp,omitempty"`
}

// FrameKey is one discrete sprite frame key on an animation Track, holding an atlas frame name from Time until the next key without interpolation.
type FrameKey struct {
	// Time is where the frame starts, from 0 to the clip's Length; frame keys must be in strictly increasing Time order.
	Time float32 `yaml:"time"`
	// Frame is the atlas frame name shown from Time until the next key; it must not be empty.
	Frame string `yaml:"frame"`
}

func validateKeys(fieldPrefix, where string, keys []Key, minTime, maxTime float32) error {
	if len(keys) == 0 {
		return loaderr.Errorf(fieldPrefix, fmt.Sprintf("add at least one keyframe under %s", fieldPrefix), "resource: %s needs at least one key", where)
	}
	for i, k := range keys {
		kPath := fmt.Sprintf("%s[%d]", fieldPrefix, i)
		if !isFinite(k.Time) {
			return loaderr.Errorf(kPath+".time", "set key time to a finite number", "resource: %s key %d must have a finite time and value", where, i)
		}
		if !isFinite(k.Value) {
			return loaderr.Errorf(kPath+".value", "set key value to a finite number", "resource: %s key %d must have a finite time and value", where, i)
		}
		if k.Time < minTime || k.Time > maxTime {
			return loaderr.Errorf(kPath+".time", fmt.Sprintf("set key time within [%v, %v]", minTime, maxTime), "resource: %s key %d time %v must be in [%v, %v]", where, i, k.Time, minTime, maxTime)
		}
		if i > 0 && k.Time <= keys[i-1].Time {
			return loaderr.Errorf(kPath+".time", fmt.Sprintf("order keys in strictly increasing time order (after %v)", keys[i-1].Time), "resource: %s key %d time %v must be after the previous key's %v", where, i, k.Time, keys[i-1].Time)
		}
		if k.Interp != "" && !k.Interp.Valid() {
			return loaderr.Errorf(kPath+".interp", `set interp to "linear", "step", "smooth", or a named ease such as "back_out" or "expo_out" (or omit it for linear)`, "resource: %s key %d has unknown interp %q", where, i, k.Interp)
		}
	}
	return nil
}

func validateFrameKeys(fieldPrefix, where string, frames []FrameKey, minTime, maxTime float32) error {
	if len(frames) == 0 {
		return loaderr.Errorf(fieldPrefix, fmt.Sprintf("add at least one frame key under %s", fieldPrefix), "resource: %s needs at least one frame key", where)
	}
	for i, k := range frames {
		fPath := fmt.Sprintf("%s[%d]", fieldPrefix, i)
		if !isFinite(k.Time) {
			return loaderr.Errorf(fPath+".time", "set frame time to a finite number", "resource: %s frame %d must have a finite time", where, i)
		}
		if k.Time < minTime || k.Time > maxTime {
			return loaderr.Errorf(fPath+".time", fmt.Sprintf("set frame time within [%v, %v]", minTime, maxTime), "resource: %s frame %d time %v must be in [%v, %v]", where, i, k.Time, minTime, maxTime)
		}
		if i > 0 && k.Time <= frames[i-1].Time {
			return loaderr.Errorf(fPath+".time", fmt.Sprintf("order frames in strictly increasing time order (after %v)", frames[i-1].Time), "resource: %s frame %d time %v must be after the previous frame's %v", where, i, k.Time, frames[i-1].Time)
		}
		if k.Frame == "" {
			return loaderr.Errorf(fPath+".frame", "set frame to a non-empty atlas frame name", "resource: %s frame %d has an empty frame name", where, i)
		}
	}
	return nil
}

// evalFrameKeys returns the frame name held at t, holding the first frame before it and stepping discretely at each key's time without interpolation.
func evalFrameKeys(frames []FrameKey, t float32) string {
	n := len(frames)
	if n == 0 {
		return ""
	}
	if t <= frames[0].Time || math.IsNaN(float64(t)) {
		return frames[0].Frame
	}
	if t >= frames[n-1].Time {
		return frames[n-1].Frame
	}
	// The first key strictly after t; frames[i-1].Time <= t < frames[i].Time.
	i := sort.Search(n, func(i int) bool { return frames[i].Time > t })
	return frames[i-1].Frame
}

// evalKeys returns the value of keys at t, holding the first and last values beyond the ends.
func evalKeys(keys []Key, t float32) float32 {
	n := len(keys)
	if n == 0 {
		return 0
	}
	if t <= keys[0].Time || math.IsNaN(float64(t)) {
		return keys[0].Value
	}
	if t >= keys[n-1].Time {
		return keys[n-1].Value
	}
	// The first key after t; t is strictly inside (keys[i-1].Time, keys[i].Time].
	i := sort.Search(n, func(i int) bool { return keys[i].Time > t })
	a, b := keys[i-1], keys[i]
	if a.Interp == InterpStep {
		return a.Value
	}
	u := float64(t-a.Time) / float64(b.Time-a.Time)
	e := a.Interp.Eval(u)
	return float32(float64(a.Value) + (float64(b.Value)-float64(a.Value))*e)
}

// Curve is a value keyed over time, such as an easing, a particle's size over its life or damage over distance.
type Curve struct {
	Header `yaml:",inline"`
	// Name is an optional human-readable name.
	Name string `yaml:"name,omitempty"`
	// Keys are the curve's keys in strictly increasing Time order; there must be at least one.
	Keys []Key `yaml:"keys"`
}

// Kind returns KindCurve.
func (c *Curve) Kind() Kind { return KindCurve }

// Validate checks the header and that the keys are finite, ordered and use a known interp.
func (c *Curve) Validate() error {
	if c == nil {
		return loaderr.Errorf("", "pass a non-nil *resource.Curve to Validate", "resource: nil curve")
	}
	if err := c.Header.validate(KindCurve); err != nil {
		return err
	}
	return validateKeys("keys", "curve", c.Keys, -math.MaxFloat32, math.MaxFloat32)
}

// Eval returns the curve's value at t, holding the first and last keys' values before and after them. Its method value fits tween.EaseFunc.
func (c *Curve) Eval(t float32) float32 {
	if c == nil {
		return 0
	}
	return evalKeys(c.Keys, t)
}

// Animation is a clip of property tracks keyed over its length, played on a scene object or node.
type Animation struct {
	Header `yaml:",inline"`
	// Name is an optional human-readable name.
	Name string `yaml:"name,omitempty"`
	// Length is the clip's length in seconds; it must be positive.
	Length float32 `yaml:"length"`
	// Loop plays the clip again from the start when it ends.
	Loop bool `yaml:"loop,omitempty"`
	// Tracks are the clip's keyed properties; each target and property pair appears once.
	Tracks []Track `yaml:"tracks,omitempty"`
	// Events are named cues on the clip's timeline in time order, such as a footstep sound, which a player reports as playback crosses them.
	Events []Event `yaml:"events,omitempty"`
	// Sounds are sound resources played at times on the clip's timeline, in non-decreasing time order.
	Sounds []SoundKey `yaml:"sounds,omitempty"`
	// Clips are animation clips started on targets at times on the clip's timeline, in non-decreasing time order.
	Clips []ClipKey `yaml:"clips,omitempty"`
}

// SoundKey plays a sound at a time on an Animation's timeline.
type SoundKey struct {
	// Time is where the sound starts, from 0 to the clip's Length.
	Time float32 `yaml:"time"`
	// Sound is the project-relative path of the sound resource to play.
	Sound string `yaml:"sound"`
}

// ClipKey starts a clip on a target at a time on the Animation's timeline; an empty target is the animated object itself.
type ClipKey struct {
	// Time is where the clip starts, from 0 to the clip's Length.
	Time float32 `yaml:"time"`
	// Target names the object that plays the clip; empty is the animated object itself.
	Target string `yaml:"target,omitempty"`
	// Clip is the project-relative path of the animation resource to start.
	Clip string `yaml:"clip"`
}

// Event is one named cue on an Animation's timeline.
type Event struct {
	// Time is where the event sits, from 0 to the clip's Length; events must be in non-decreasing Time order.
	Time float32 `yaml:"time"`
	// Name says what happens, such as "footstep"; it must not be empty.
	Name string `yaml:"name"`
	// Args are named scalar values (strings, numbers or booleans) passed with the event to gameplay callbacks.
	Args map[string]any `yaml:"args,omitempty"`
}

// Track keys one property of one target over an Animation's length: numeric values in Keys or discrete sprite frames in Frames.
type Track struct {
	// Target names the object the track drives, such as the ID of an object in a scene (animclip binds it that way); empty is the object the clip plays on.
	Target string `yaml:"target,omitempty"`
	// Property names the property, such as "x", "rotation", "alpha" or "sprite.frame".
	Property string `yaml:"property"`
	// Keys are the track's numeric keys, with times from 0 to the clip's Length. A track sets either Keys or Frames, not both.
	Keys []Key `yaml:"keys,omitempty"`
	// Frames are the track's discrete sprite frame keys, with times from 0 to the clip's Length, stepping without interpolation. A track sets either Keys or Frames, not both.
	Frames []FrameKey `yaml:"frames,omitempty"`
}

// IsFrameTrack reports whether tr holds discrete sprite frame keys rather than numeric keys.
func (tr *Track) IsFrameTrack() bool {
	return tr != nil && len(tr.Frames) > 0
}

// Kind returns KindAnimation.
func (a *Animation) Kind() Kind { return KindAnimation }

// Validate checks the header, the length, every track, every event and its arguments, and every sound and clip key.
func (a *Animation) Validate() error {
	if a == nil {
		return loaderr.Errorf("", "pass a non-nil *resource.Animation to Validate", "resource: nil animation")
	}
	if err := a.Header.validate(KindAnimation); err != nil {
		return err
	}
	if !isFinite(a.Length) || a.Length <= 0 {
		return loaderr.Errorf("length", "set length to a finite positive duration in seconds", "resource: animation length %v must be finite and positive", a.Length)
	}
	type pair struct{ target, property string }
	seen := make(map[pair]struct{}, len(a.Tracks))
	for i := range a.Tracks {
		tr := &a.Tracks[i]
		tPath := fmt.Sprintf("tracks[%d]", i)
		if tr.Property == "" {
			return loaderr.Errorf(tPath+".property", "set property to the animated property name such as x, rotation, or sprite.frame", "resource: animation track %d has an empty property", i)
		}
		p := pair{tr.Target, tr.Property}
		if _, dup := seen[p]; dup {
			return loaderr.Errorf(tPath+".property", "merge or remove the duplicate track for this target and property", "resource: animation has two tracks for target %q property %q", tr.Target, tr.Property)
		}
		seen[p] = struct{}{}
		where := fmt.Sprintf("animation track %q %q", tr.Target, tr.Property)
		if len(tr.Keys) > 0 && len(tr.Frames) > 0 {
			return loaderr.Errorf(tPath, "use either keys (numeric track) or frames (sprite frame track) on a track, not both", "resource: %s cannot have both keys and frames", where)
		}
		if len(tr.Frames) > 0 {
			if err := validateFrameKeys(tPath+".frames", where, tr.Frames, 0, a.Length); err != nil {
				return err
			}
		} else {
			if err := validateKeys(tPath+".keys", where, tr.Keys, 0, a.Length); err != nil {
				return err
			}
		}
	}
	for i, ev := range a.Events {
		ePath := fmt.Sprintf("events[%d]", i)
		if ev.Name == "" {
			return loaderr.Errorf(ePath+".name", "set name to a non-empty event cue name such as footstep", "resource: animation event %d has an empty name", i)
		}
		if !isFinite(ev.Time) || ev.Time < 0 || ev.Time > a.Length {
			return loaderr.Errorf(ePath+".time", fmt.Sprintf("set event time within [0, %v]", a.Length), "resource: animation event %d time %v must be in [0, %v]", i, ev.Time, a.Length)
		}
		if i > 0 && ev.Time < a.Events[i-1].Time {
			return loaderr.Errorf(ePath+".time", fmt.Sprintf("order events in non-decreasing time order (at or after %v)", a.Events[i-1].Time), "resource: animation event %d time %v must not be before the previous event's %v", i, ev.Time, a.Events[i-1].Time)
		}
		for _, name := range slices.Sorted(maps.Keys(ev.Args)) {
			switch ev.Args[name].(type) {
			case string, bool, int, int64, uint64, float64:
			default:
				return loaderr.Errorf(ePath+".args."+name, "set the argument to a string, number or boolean", "resource: animation event %d argument %q must be a scalar, not %T", i, name, ev.Args[name])
			}
		}
	}
	for i, k := range a.Sounds {
		if err := a.validateTimedKey(fmt.Sprintf("sounds[%d]", i), "sound", k.Time, i > 0 && k.Time < a.Sounds[i-1].Time); err != nil {
			return err
		}
		if !validResourcePath(k.Sound) {
			return loaderr.Errorf(fmt.Sprintf("sounds[%d].sound", i), "set sound to the slash-separated project-relative path of a sound resource", "resource: animation sound key %d path %q is invalid", i, k.Sound)
		}
	}
	for i, k := range a.Clips {
		if err := a.validateTimedKey(fmt.Sprintf("clips[%d]", i), "clip", k.Time, i > 0 && k.Time < a.Clips[i-1].Time); err != nil {
			return err
		}
		if !validResourcePath(k.Clip) {
			return loaderr.Errorf(fmt.Sprintf("clips[%d].clip", i), "set clip to the slash-separated project-relative path of an animation resource", "resource: animation clip key %d path %q is invalid", i, k.Clip)
		}
	}
	return nil
}

// validateTimedKey checks that a sound or clip key's time t lies within the clip and, when early is set, reports that it is before the previous key's.
func (a *Animation) validateTimedKey(path, what string, t float32, early bool) error {
	if !isFinite(t) || t < 0 || t > a.Length {
		return loaderr.Errorf(path+".time", fmt.Sprintf("set the %s key's time within [0, %v]", what, a.Length), "resource: animation %s key time %v must be in [0, %v]", what, t, a.Length)
	}
	if early {
		return loaderr.Errorf(path+".time", fmt.Sprintf("order %s keys in non-decreasing time order", what), "resource: animation %s key time %v must not be before the previous key's", what, t)
	}
	return nil
}

// ClipTime maps a play time t in seconds to a time within the clip: wrapped into [0, Length) when Loop is set, clamped to [0, Length] otherwise.
func (a *Animation) ClipTime(t float32) float32 {
	if a == nil || a.Length <= 0 || math.IsNaN(float64(t)) {
		return 0
	}
	if a.Loop {
		m := float32(math.Mod(float64(t), float64(a.Length)))
		if m < 0 {
			m += a.Length
		}
		return m
	}
	return min(max(t, 0), a.Length)
}

// Sample evaluates every numeric track at play time t (mapped through ClipTime) and calls set with each track's target, property and value, in track order. Discrete frame tracks are skipped; use SampleFrames for them.
func (a *Animation) Sample(t float32, set func(target, property string, value float32)) {
	if a == nil || set == nil {
		return
	}
	ct := a.ClipTime(t)
	for i := range a.Tracks {
		tr := &a.Tracks[i]
		if len(tr.Keys) == 0 {
			continue
		}
		set(tr.Target, tr.Property, evalKeys(tr.Keys, ct))
	}
}

// SampleFrames evaluates every discrete frame track at play time t (mapped through ClipTime) and calls set with each track's target, property and frame name, in track order.
func (a *Animation) SampleFrames(t float32, set func(target, property, frame string)) {
	if a == nil || set == nil {
		return
	}
	ct := a.ClipTime(t)
	for i := range a.Tracks {
		tr := &a.Tracks[i]
		if len(tr.Frames) == 0 {
			continue
		}
		set(tr.Target, tr.Property, evalFrameKeys(tr.Frames, ct))
	}
}

// Eval returns the numeric track's value at clip time t, holding the first and last keys' values before and after them.
func (tr *Track) Eval(t float32) float32 {
	if tr == nil {
		return 0
	}
	return evalKeys(tr.Keys, t)
}

// EvalFrame returns the discrete frame track's frame name at clip time t, holding the first frame before it and stepping at each key's time without interpolation.
func (tr *Track) EvalFrame(t float32) string {
	if tr == nil {
		return ""
	}
	return evalFrameKeys(tr.Frames, t)
}
