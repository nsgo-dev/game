package save

// DirtyState tracks unsaved progress and provides a close decision contract.
type DirtyState struct {
	// Dirty reports progress made since the last save.
	Dirty bool
}

// CloseDecision describes the action for a dirty save state.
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
func (s DirtyState) Decide(saveAvailable bool) CloseDecision {
	if !s.Dirty {
		return CloseAllow
	}
	if saveAvailable {
		return CloseSave
	}
	return ClosePrompt
}
