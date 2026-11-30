package editor

// ObjectEditability describes the editor-owned state that can make object edits read-only.
// MCP adds permission rules and task holds to this state before presenting it to an agent.
type ObjectEditability struct {
	Playing       bool
	SketchHold    bool
	Locked        bool
	AgentTouching bool
}

// ObjectEditability reports the session state that can make object edits read-only; the inspector and the context menu disable their edits by EditorReason, MCP reports Reason.
func (e *Editor) ObjectEditability(id string) ObjectEditability {
	if e == nil {
		return ObjectEditability{}
	}
	return ObjectEditability{
		Playing:       e.Playing(),
		SketchHold:    e.SketchHoldActive(),
		Locked:        e.ObjectLocked(id),
		AgentTouching: e.AgentTouchingObject(id),
	}
}

// Reason returns the editor-owned reason an object cannot be edited, or an empty string when it can.
func (s ObjectEditability) Reason() string {
	switch {
	case s.Playing:
		return "the scene is playing in the editor"
	case s.SketchHold:
		return "a sent viewport sketch is waiting for the person to confirm before editing the scene"
	case s.Locked:
		return "the object is locked in the editor"
	case s.AgentTouching:
		return "the object is currently being edited by another agent"
	default:
		return ""
	}
}

// EditorReason returns the reason the scene tree, its context menu and the inspector refuse edits to the object, or an empty string when they allow them. It is Reason without the lock: a lock only guards the object in the viewports, and a locked object can still be edited from the scene tree and the inspector (SetObjectLocked).
func (s ObjectEditability) EditorReason() string {
	s.Locked = false
	return s.Reason()
}
