package save

import (
	"errors"
	"fmt"
)

// LoadDiagnostic explains a save/load outcome for user-facing template UI.
type LoadDiagnostic struct {
	// Slot is the slot the outcome is about.
	Slot string
	// Code is the outcome's stable code: "ok", "not_found", "storage_full", "future_version", "missing_migration", "tampered", "corrupt" or "unknown".
	Code string
	// Message is the error's text for a details view, or "save loaded" for "ok"; it is not meant as the headline shown to the player.
	Message string
	// Recoverable reports whether the player can go on saving: false for a save from a newer version and for a missing migration, which only another build of the game can read.
	Recoverable bool
}

// DiagnosticError converts a save error into a stable diagnostic code. An error matching several of the package's errors gets the most specific code: ErrTampered before ErrCorrupt, which it also matches.
func DiagnosticError(slot string, err error) LoadDiagnostic {
	d := LoadDiagnostic{Slot: slot, Code: "unknown", Message: fmt.Sprint(err), Recoverable: true}
	switch {
	case err == nil:
		d.Code = "ok"
		d.Message = "save loaded"
	case errors.Is(err, ErrNotFound):
		d.Code = "not_found"
	case errors.Is(err, ErrStorageFull):
		d.Code = "storage_full"
	case errors.Is(err, ErrFutureVersion):
		d.Code = "future_version"
		d.Recoverable = false
	case errors.Is(err, ErrMissingMigration):
		d.Code = "missing_migration"
		d.Recoverable = false
	case errors.Is(err, ErrTampered):
		d.Code = "tampered"
	case errors.Is(err, ErrCorrupt):
		d.Code = "corrupt"
	}
	return d
}
