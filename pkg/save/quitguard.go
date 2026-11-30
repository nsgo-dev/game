package save

// QuitDecision is the result of evaluating an application quit request.
type QuitDecision uint8

const (
	// QuitAllow permits the request without prompting or saving.
	QuitAllow QuitDecision = iota
	// QuitAsk requires the caller to ask the player what to do.
	QuitAsk
	// QuitSaveAndAllow tells a forced-shutdown caller to save best effort, then quit.
	QuitSaveAndAllow
)

// QuitGuard evaluates whether a quit request needs a user decision. It keeps platform wiring out of game logic so desktop and mobile adapters can share the same fail-safe policy; DirtyState.Decide answers the same question for a close that can save on the spot.
type QuitGuard struct {
	// Unsaved reports whether the game has progress a quit would lose; nil means it never does.
	Unsaved func() bool
	// Save writes that progress for SaveForced; nil makes SaveForced do nothing.
	Save func() error
}

// Decide returns QuitAsk only for non-forced requests with unsaved progress. A forced request returns QuitSaveAndAllow. The caller should invoke SaveForced before continuing, and continue even when that save fails.
func (g QuitGuard) Decide(forced bool) QuitDecision {
	if forced {
		return QuitSaveAndAllow
	}
	if g.Unsaved != nil && g.Unsaved() {
		return QuitAsk
	}
	return QuitAllow
}

// SaveForced performs the best-effort save used by forced shutdown paths.
func (g QuitGuard) SaveForced() error {
	if g.Save == nil {
		return nil
	}
	return g.Save()
}
