package save

// QuitDecision is what a close or quit request does with unsaved progress.
type QuitDecision uint8

const (
	// QuitAllow closes at once: there is no unsaved progress, or a forced request has no Save to call.
	QuitAllow QuitDecision = iota
	// QuitAsk asks the player before closing: an ordinary request has unsaved progress the game cannot save now.
	QuitAsk
	// QuitSaveAndAllow saves best effort, then closes: a forced request (the platform is terminating the app and cannot wait for a dialog) has unsaved progress. The caller calls SaveForced and closes whatever it returns.
	QuitSaveAndAllow
	// QuitSave saves before closing: an ordinary request has unsaved progress the game can save now. The caller calls Save and closes when it succeeds; when it fails, the caller asks the player as for QuitAsk, so a failed save never loses progress silently.
	QuitSave
)

// QuitGuard decides what a window close, quit or forced shutdown does with unsaved progress. It keeps platform wiring out of game logic so desktop, mobile and template adapters share the same fail-safe policy and can test it without platform bindings.
type QuitGuard struct {
	// Unsaved reports whether the game has progress a quit would lose; nil means it never does.
	Unsaved func() bool
	// CanSave reports whether an ordinary request may save that progress now without asking the player (false mid-battle, in a cutscene, or for a game that always asks); nil means it never may. It does not affect forced requests.
	CanSave func() bool
	// Save writes that progress for QuitSave and SaveForced; nil means the game cannot save on quit, so Decide never returns QuitSave or QuitSaveAndAllow.
	Save func() error
}

// Decide returns the decision for a close or quit request. forced reports a request the platform will not wait for, such as a system shutdown or the OS terminating a backgrounded app: it never returns QuitAsk for one. In order: no unsaved progress allows; a forced request saves best effort and allows (QuitSaveAndAllow, or QuitAllow without Save); an ordinary request saves first when CanSave and Save allow it (QuitSave) and asks otherwise (QuitAsk).
func (g QuitGuard) Decide(forced bool) QuitDecision {
	if g.Unsaved == nil || !g.Unsaved() {
		return QuitAllow
	}
	if g.Save == nil {
		if forced {
			return QuitAllow
		}
		return QuitAsk
	}
	if forced {
		return QuitSaveAndAllow
	}
	if g.CanSave != nil && g.CanSave() {
		return QuitSave
	}
	return QuitAsk
}

// SaveForced performs the best-effort save for QuitSaveAndAllow and returns Save's error for logging; the caller closes even when it fails. It does nothing without Save.
func (g QuitGuard) SaveForced() error {
	if g.Save == nil {
		return nil
	}
	return g.Save()
}
