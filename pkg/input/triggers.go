package input

import "fmt"

// TriggerKind names the step-based action trigger a binding may request.
type TriggerKind string

const (
	// TriggerHold fires once the binding has been held for TimeMillis.
	TriggerHold TriggerKind = "hold"
	// TriggerTap fires when the binding is released within TimeMillis of being pressed.
	TriggerTap TriggerKind = "tap"
	// TriggerDoubleTap fires on a second tap within IntervalMillis of the first.
	TriggerDoubleTap TriggerKind = "doubleTap"
	// TriggerChord fires while the binding is held together with the action named by With.
	TriggerChord TriggerKind = "chord"
	// TriggerRepeat fires on press and then every IntervalMillis while the binding is held.
	TriggerRepeat TriggerKind = "repeat"
)

// TriggerSpec is the serializable trigger portion of a binding. It only describes a trigger: Actions does not evaluate it yet, so a game validates the spec and runs its own fixed-step adapter.
type TriggerSpec struct {
	// Kind is the trigger kind.
	Kind TriggerKind `yaml:"kind"`
	// TimeMillis is the hold or tap duration in milliseconds.
	TimeMillis int `yaml:"time,omitempty"`
	// IntervalMillis is the double-tap window or repeat interval in milliseconds.
	IntervalMillis int `yaml:"interval,omitempty"`
	// With names the other action a chord requires.
	With string `yaml:"with,omitempty"`
}

// Validate checks trigger vocabulary and duration fields.
func (t TriggerSpec) Validate() error {
	switch t.Kind {
	case TriggerHold, TriggerTap, TriggerDoubleTap, TriggerChord, TriggerRepeat:
	default:
		return fmt.Errorf("input: unknown trigger %q", t.Kind)
	}
	if t.TimeMillis < 0 || t.IntervalMillis < 0 {
		return fmt.Errorf("input: trigger durations cannot be negative")
	}
	if t.Kind == TriggerChord && t.With == "" {
		return fmt.Errorf("input: chord trigger requires with")
	}
	if t.Kind == TriggerRepeat && t.IntervalMillis <= 0 {
		return fmt.Errorf("input: repeat trigger requires a positive interval")
	}
	return nil
}
