package editormcp_test

import (
	"errors"
	"os"
	"path/filepath"
	"syscall"
	"testing"
	"time"
)

func TestRemoveChromeProfileWaitsForWindowsJournal(t *testing.T) {
	profileDir := t.TempDir()
	journal := filepath.Join(profileDir, "journal.baj")
	if err := os.WriteFile(journal, []byte("test journal"), 0o600); err != nil {
		t.Fatal(err)
	}
	path, err := syscall.UTF16PtrFromString(journal)
	if err != nil {
		t.Fatal(err)
	}
	// A Chromium child can hold the file without allowing its deletion.
	handle, err := syscall.CreateFile(path, syscall.GENERIC_READ, syscall.FILE_SHARE_READ, nil, syscall.OPEN_EXISTING, syscall.FILE_ATTRIBUTE_NORMAL, 0)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.RemoveAll(profileDir); !errors.Is(err, syscall.Errno(32)) {
		_ = syscall.CloseHandle(handle)
		t.Fatalf("removing an open journal returned %v, want a sharing violation", err)
	}
	released := make(chan error, 1)
	go func() {
		time.Sleep(150 * time.Millisecond)
		released <- syscall.CloseHandle(handle)
	}()
	removeErr := removeChromeProfile(profileDir)
	if closeErr := <-released; closeErr != nil {
		t.Fatal(closeErr)
	}
	if removeErr != nil {
		t.Fatal(removeErr)
	}
	if _, err := os.Stat(profileDir); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("profile after removal: %v, want a missing directory", err)
	}
}
