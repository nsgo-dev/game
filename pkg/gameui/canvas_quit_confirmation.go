package gameui

import (
	"cmp"

	"github.com/nsgo-dev/nsgo/core"
)

// CanvasQuitConfirmationOptions configures a quit confirmation drawn by a game canvas.
type CanvasQuitConfirmationOptions struct {
	Open                                                               func() bool
	OnAnswer                                                           func(proceed bool)
	Save                                                               func() error
	CanSave                                                            func() bool
	Report                                                             func(error)
	Title, Description, CancelText, QuitText, SaveText, SaveFailedText string
}

// CanvasQuitConfirmation is a gameui confirmation screen for canvas games.
// Its Root uses the same pointer, keyboard, and gamepad input paths as other
// gameui screens. Cancel is focused when it opens; Escape and back should be
// routed to Cancel by the game's OnBackPress handler.
type CanvasQuitConfirmation struct {
	Root               *Root
	Open               func() bool
	OnAnswer           func(proceed bool)
	Save               func() error
	CanSave            func() bool
	Report             func(error)
	saveFailed         *Label
	cancel, quit, save *Button
}

// NewCanvasQuitConfirmation builds a navigable canvas confirmation screen.
func NewCanvasQuitConfirmation(opts CanvasQuitConfirmationOptions) *CanvasQuitConfirmation {
	q := &CanvasQuitConfirmation{Open: opts.Open, OnAnswer: opts.OnAnswer, Save: opts.Save, CanSave: opts.CanSave, Report: opts.Report}
	q.saveFailed = &Label{Text: cmp.Or(opts.SaveFailedText, "Could not save your progress. Try again or choose Cancel to keep playing."), Hidden: true}
	answer := func(proceed bool) {
		if q.Open == nil || q.Open() {
			if q.OnAnswer != nil {
				q.OnAnswer(proceed)
			}
		}
	}
	q.cancel = &Button{Text: cmp.Or(opts.CancelText, "Cancel"), Height: 40, FocusOrder: 1, OnClick: func() { answer(false) }}
	q.quit = &Button{Text: cmp.Or(opts.QuitText, "Quit"), Height: 40, FocusOrder: 2, OnClick: func() { answer(true) }}
	q.save = &Button{Text: cmp.Or(opts.SaveText, "Save and quit"), Height: 40, FocusOrder: 3, Hidden: opts.Save == nil, OnClick: func() {
		if q.Open != nil && !q.Open() || q.Save == nil || q.CanSave != nil && !q.CanSave() {
			return
		}
		if err := q.Save(); err != nil {
			q.saveFailed.Hidden = false
			if q.Report != nil {
				q.Report(err)
			}
			return
		}
		answer(true)
	}}
	content := &VBox{Spacing: 12, Padding: core.Edges{Top: 16, Right: 16, Bottom: 16, Left: 16}, Children: []Widget{
		&Label{Text: cmp.Or(opts.Title, "Quit without saving?"), Height: 28},
		&Label{Text: cmp.Or(opts.Description, "Progress since your last save will be lost."), Height: 24},
		q.saveFailed,
		q.cancel, q.quit, q.save,
	}}
	q.Root = NewRoot(&Panel{Child: content, Width: 360, Height: 260})
	q.Root.SetFocus(q.cancel)
	return q
}

// Draw renders the confirmation when Open is true and focuses Cancel when it opens.
func (q *CanvasQuitConfirmation) Draw(d *core.Drawing, bounds core.Bounds) {
	if q == nil || q.Root == nil || q.Open == nil || !q.Open() {
		return
	}
	if q.Root.Focused() == nil {
		q.Root.SetFocus(q.cancel)
	}
	q.Root.Draw(d, bounds)
}

// OnPress routes a canvas press to the confirmation's gameui root.
func (q *CanvasQuitConfirmation) OnPress(ev core.PressEvent) bool {
	if q == nil || q.Root == nil || q.Open == nil || !q.Open() {
		return false
	}
	if q.Root.Focused() == nil {
		q.Root.SetFocus(q.cancel)
	}
	return q.Root.OnPress(ev)
}

// OnKeyDown routes keyboard or gamepad navigation to the confirmation's root.
func (q *CanvasQuitConfirmation) OnKeyDown(ev core.KeyEvent) bool {
	if q == nil || q.Root == nil || q.Open == nil || !q.Open() {
		return false
	}
	if q.Root.Focused() == nil {
		q.Root.SetFocus(q.cancel)
	}
	if ev.Key == "Escape" || ev.Key == "Back" {
		if q.cancel == nil || q.cancel.OnClick == nil {
			return false
		}
		q.cancel.OnClick()
		return true
	}
	return q.Root.OnKeyDown(ev)
}
