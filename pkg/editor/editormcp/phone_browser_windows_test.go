package editormcp_test

import (
	"errors"
	"fmt"
	"os"
	"syscall"
	"unsafe"
)

// processQueryLimitedInformation is PROCESS_QUERY_LIMITED_INFORMATION, which package syscall does not define.
const processQueryLimitedInformation = 0x1000

// browserTree holds a headless browser's process open from its start, so its ID is not reused and the processes it started stay recognizable by their parent's ID even after the browser itself has exited.
type browserTree struct {
	root proc
}

type proc struct {
	pid     uint32
	handle  syscall.Handle
	created int64
}

func trackBrowserTree(p *os.Process) (*browserTree, error) {
	root, err := openProc(uint32(p.Pid))
	if err != nil {
		return nil, fmt.Errorf("open browser process %d: %w", p.Pid, err)
	}
	return &browserTree{root: root}, nil
}

func openProc(pid uint32) (proc, error) {
	h, err := syscall.OpenProcess(syscall.SYNCHRONIZE|syscall.PROCESS_TERMINATE|processQueryLimitedInformation, false, pid)
	if err != nil {
		return proc{}, err
	}
	var created, exited, kernel, user syscall.Filetime
	if err := syscall.GetProcessTimes(h, &created, &exited, &kernel, &user); err != nil {
		_ = syscall.CloseHandle(h)
		return proc{}, err
	}
	return proc{pid: pid, handle: h, created: created.Nanoseconds()}, nil
}

// end terminates the browser and every process it started, directly or not, and returns once all of them have exited. Windows refuses to delete a file a process has open, and a process's files, such as the network service's Reporting and NEL journal in the profile, close only once it has exited: chrome.exe exiting, or taskkill returning, does not mean its children have. A process started while the others are being ended is found by the next pass, which ends once a pass after every known process has exited finds no new one.
func (b *browserTree) end() error {
	procs := map[uint32]proc{b.root.pid: b.root}
	defer func() {
		for pid, p := range procs {
			if pid != b.root.pid {
				_ = syscall.CloseHandle(p.handle)
			}
		}
	}()
	for pass := 0; ; pass++ {
		found, err := addDescendants(procs)
		if err != nil {
			return err
		}
		if !found && pass > 0 {
			return nil
		}
		for _, p := range procs {
			// Terminating a process that has already exited fails; the wait below is what decides.
			_ = syscall.TerminateProcess(p.handle, 1)
		}
		for _, p := range procs {
			if ev, err := syscall.WaitForSingleObject(p.handle, 30_000); ev != syscall.WAIT_OBJECT_0 {
				return fmt.Errorf("browser process %d did not exit: event %#x, %v", p.pid, ev, err)
			}
		}
	}
}

// addDescendants adds to procs every running process started by one in procs, reporting whether it added any. A process counts as a child only if it started after its parent: Windows keeps the ID of a process's creator even after that creator exits and its ID is reused.
func addDescendants(procs map[uint32]proc) (bool, error) {
	snap, err := syscall.CreateToolhelp32Snapshot(syscall.TH32CS_SNAPPROCESS, 0)
	if err != nil {
		return false, fmt.Errorf("snapshot processes: %w", err)
	}
	defer syscall.CloseHandle(snap)
	type entry struct{ pid, parent uint32 }
	var entries []entry
	e := syscall.ProcessEntry32{Size: uint32(unsafe.Sizeof(syscall.ProcessEntry32{}))}
	for err = syscall.Process32First(snap, &e); err == nil; err = syscall.Process32Next(snap, &e) {
		entries = append(entries, entry{e.ProcessID, e.ParentProcessID})
	}
	if !errors.Is(err, syscall.ERROR_NO_MORE_FILES) {
		return false, fmt.Errorf("list processes: %w", err)
	}
	added := false
	for grew := true; grew; {
		grew = false
		for _, en := range entries {
			parent, ok := procs[en.parent]
			if _, known := procs[en.pid]; !ok || known || en.pid == en.parent {
				continue
			}
			p, err := openProc(en.pid)
			if err != nil {
				// It exited after the snapshot.
				continue
			}
			if p.created < parent.created {
				_ = syscall.CloseHandle(p.handle)
				continue
			}
			procs[en.pid] = p
			added, grew = true, true
		}
	}
	return added, nil
}

func (b *browserTree) close() {
	_ = syscall.CloseHandle(b.root.handle)
}
