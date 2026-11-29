package save

import (
	"errors"
	"fmt"
	"testing"
)

func TestDiagnosticError(t *testing.T) {
	if DiagnosticError("slot", nil).Code != "ok" {
		t.Fatal()
	}
	d := DiagnosticError("slot", fmt.Errorf("load slot: %w", ErrFutureVersion))
	if d.Code != "future_version" || d.Recoverable {
		t.Fatal(d)
	}
	d = DiagnosticError("slot", fmt.Errorf("decode: %w", ErrCorrupt))
	if d.Code != "corrupt" || !d.Recoverable {
		t.Fatal(d)
	}
}

func TestDiagnosticErrorCodesEverySaveError(t *testing.T) {
	for _, tc := range []struct {
		err         error
		code        string
		recoverable bool
	}{
		{fmt.Errorf("load: %w", ErrNotFound), "not_found", true},
		{fmt.Errorf("%w: quota", ErrStorageFull), "storage_full", true},
		{fmt.Errorf("no migration: %w", ErrMissingMigration), "missing_migration", false},
		{errors.Join(ErrTampered, ErrCorrupt), "tampered", true},
		{errors.New("disk on fire"), "unknown", true},
	} {
		if d := DiagnosticError("slot", tc.err); d.Code != tc.code || d.Recoverable != tc.recoverable {
			t.Errorf("DiagnosticError(%v) = %+v, want code %s recoverable %v", tc.err, d, tc.code, tc.recoverable)
		}
	}
}
