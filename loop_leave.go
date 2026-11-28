package game

// LeaveMode controls pause behavior when the app loses focus or backgrounds.
type LeaveMode uint8

const (
	LeaveNone LeaveMode = iota
	LeaveBackground
	LeaveInactive
)

// HandleLeave applies leave policy and invokes OnLeave once for a transition away from active.
func (l *Loop) HandleLeave(background bool) {
	if l == nil {
		return
	}
	if l.OnLeave != nil {
		l.OnLeave(background)
	}
	if (background && l.PauseOnLeave >= LeaveBackground) || (!background && l.PauseOnLeave == LeaveInactive) {
		l.SetPaused(true)
	}
}
