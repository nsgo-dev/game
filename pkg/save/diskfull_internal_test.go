//go:build !windows

package save

import (
	"errors"
	"io/fs"
	"syscall"
	"testing"
)

func TestNormalizeStorageFullWrapsENOSPC(t *testing.T) {
	err := normalizeStorageFull(errors.Join(errors.New("save: write \"slot\""), &fs.PathError{Op: "write", Path: "slot.json", Err: syscall.ENOSPC}))
	if !errors.Is(err, ErrStorageFull) || !errors.Is(err, syscall.ENOSPC) {
		t.Fatalf("normalizeStorageFull(ENOSPC) = %v, want ErrStorageFull wrapping ENOSPC", err)
	}
	if other := normalizeStorageFull(&fs.PathError{Op: "write", Path: "slot.json", Err: syscall.EACCES}); errors.Is(other, ErrStorageFull) {
		t.Fatalf("normalizeStorageFull(EACCES) = %v, want it unchanged", other)
	}
}

func TestFileStoreSaveReportsENOSPCAsStorageFull(t *testing.T) {
	s := NewStore(fullBackend{FileBackend(t.TempDir())})
	if err := s.Save("slot", map[string]int{"coins": 1}); !errors.Is(err, ErrStorageFull) {
		t.Fatalf("Save err = %v, want ErrStorageFull", err)
	}
}

func TestSaveAsyncReportsENOSPCAsStorageFull(t *testing.T) {
	s := NewStore(fullBackend{FileBackend(t.TempDir())})
	done := make(chan error, 1)
	if err := s.SaveAsync("slot", map[string]int{"coins": 1}, func(err error) { done <- err }); err != nil {
		t.Fatal(err)
	}
	s.Flush()
	if err := <-done; !errors.Is(err, ErrStorageFull) {
		t.Fatalf("SaveAsync done err = %v, want ErrStorageFull", err)
	}
}

// fullBackend is a Backend whose writes fail as a full disk does.
type fullBackend struct{ Backend }

func (fullBackend) Write(slot string, _ []byte) error {
	return &fs.PathError{Op: "write", Path: slot + ".json", Err: syscall.ENOSPC}
}
