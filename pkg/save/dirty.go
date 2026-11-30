package save

// DirtyState tracks unsaved progress and provides a close decision contract.
//
// Deprecated: Use QuitGuard, which also covers forced shutdown: QuitGuard{Unsaved, CanSave, Save}.Decide(false) returns QuitAllow, QuitAsk or QuitSave where Decide(saveAvailable) returns CloseAllow, ClosePrompt or CloseSave.
type DirtyState struct {
	// Dirty reports progress made since the last save.
	Dirty bool
}

// CloseDecision describes the action for a dirty save state.
//
// Deprecated: Use QuitDecision, which QuitGuard.Decide returns.
type CloseDecision uint8

const (
	// CloseAllow closes at once: there is no unsaved progress.
	CloseAllow CloseDecision = iota
	// ClosePrompt asks the player before closing: there is unsaved progress and no way to save it now.
	ClosePrompt
	// CloseSave saves before closing: there is unsaved progress and the game can save it now.
	CloseSave
)

// Decide chooses whether closing should be allowed, prompted, or saved.
//
// Deprecated: Use QuitGuard.Decide.
func (s DirtyState) Decide(saveAvailable bool) CloseDecision {
	if !s.Dirty {
		return CloseAllow
	}
	if saveAvailable {
		return CloseSave
	}
	return ClosePrompt
}
