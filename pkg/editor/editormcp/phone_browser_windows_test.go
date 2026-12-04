package editormcp_test

import (
	"errors"
	"fmt"
	"os"
	"strings"
	"syscall"
	"testing"
	"time"
	"unsafe"
)

// Job object and thread calls package syscall does not wrap.
var (
	kernel32                      = syscall.NewLazyDLL("kernel32.dll")
	procCreateJobObjectW          = kernel32.NewProc("CreateJobObjectW")
	procSetInformationJobObject   = kernel32.NewProc("SetInformationJobObject")
	procAssignProcessToJobObject  = kernel32.NewProc("AssignProcessToJobObject")
	procTerminateJobObject        = kernel32.NewProc("TerminateJobObject")
	procQueryInformationJobObject = kernel32.NewProc("QueryInformationJobObject")
	procThread32First             = kernel32.NewProc("Thread32First")
	procThread32Next              = kernel32.NewProc("Thread32Next")
	procOpenThread                = kernel32.NewProc("OpenThread")
	procResumeThread              = kernel32.NewProc("ResumeThread")
)

const (
	createSuspended                    = 0x00000004
	processSetQuota                    = 0x0100
	threadSuspendResume                = 0x0002
	jobObjectLimitKillOnJobClose       = 0x00002000
	jobObjectBasicAccountingInfoClass  = 1
	jobObjectBasicProcessIDListClass   = 3
	jobObjectExtendedLimitInfoClass    = 9
	browserExitTimeout                 = 30 * time.Second
	browserExitPollInterval            = 50 * time.Millisecond
	browserJobProcessIDListMaxReported = 64
)

type jobObjectBasicLimitInformation struct {
	PerProcessUserTimeLimit int64
	PerJobUserTimeLimit     int64
	LimitFlags              uint32
	MinimumWorkingSetSize   uintptr
	MaximumWorkingSetSize   uintptr
	ActiveProcessLimit      uint32
	Affinity                uintptr
	PriorityClass           uint32
	SchedulingClass         uint32
}

type ioCounters struct {
	ReadOperationCount  uint64
	WriteOperationCount uint64
	OtherOperationCount uint64
	ReadTransferCount   uint64
	WriteTransferCount  uint64
	OtherTransferCount  uint64
}

type jobObjectExtendedLimitInformation struct {
	BasicLimitInformation jobObjectBasicLimitInformation
	IoInfo                ioCounters
	ProcessMemoryLimit    uintptr
	JobMemoryLimit        uintptr
	PeakProcessMemoryUsed uintptr
	PeakJobMemoryUsed     uintptr
}

type jobObjectBasicAccountingInformation struct {
	TotalUserTime             int64
	TotalKernelTime           int64
	ThisPeriodTotalUserTime   int64
	ThisPeriodTotalKernelTime int64
	TotalPageFaultCount       uint32
	TotalProcesses            uint32
	ActiveProcesses           uint32
	TotalTerminatedProcesses  uint32
}

type jobObjectBasicProcessIDList struct {
	NumberOfAssignedProcesses uint32
	NumberOfProcessIdsInList  uint32
	ProcessIDList             [browserJobProcessIDListMaxReported]uintptr
}

type threadEntry32 struct {
	Size           uint32
	Usage          uint32
	ThreadID       uint32
	OwnerProcessID uint32
	BasePri        int32
	DeltaPri       int32
	Flags          uint32
}

// browserSysProcAttr starts the browser suspended, so trackBrowserTree can put it in a job before it runs and every process it starts, directly or not, starts in the same job.
func browserSysProcAttr() *syscall.SysProcAttr {
	return &syscall.SysProcAttr{CreationFlags: createSuspended}
}

// browserTree is a job object holding a headless browser and every process it starts. Finding the browser's processes by their parent's ID in a process snapshot raced with processes starting, exiting and having their IDs reused between the snapshot and opening them; a job's membership is exact, and a process started inside it cannot leave it, as the job does not allow breaking away. Closing the job kills whatever is still in it, so no browser process outlives the test, even when it fails or is killed.
type browserTree struct {
	job syscall.Handle
	pid int
}

// trackBrowserTree puts the suspended browser p in a new job that kills its members when closed, then resumes it.
func trackBrowserTree(p *os.Process) (*browserTree, error) {
	r, _, err := procCreateJobObjectW.Call(0, 0)
	if r == 0 {
		return nil, fmt.Errorf("create browser job: %w", err)
	}
	b := &browserTree{job: syscall.Handle(r), pid: p.Pid}
	limits := jobObjectExtendedLimitInformation{BasicLimitInformation: jobObjectBasicLimitInformation{LimitFlags: jobObjectLimitKillOnJobClose}}
	if r, _, err := procSetInformationJobObject.Call(uintptr(b.job), jobObjectExtendedLimitInfoClass, uintptr(unsafe.Pointer(&limits)), unsafe.Sizeof(limits)); r == 0 {
		b.close()
		return nil, fmt.Errorf("make browser job kill on close: %w", err)
	}
	h, err := syscall.OpenProcess(processSetQuota|syscall.PROCESS_TERMINATE, false, uint32(p.Pid))
	if err != nil {
		b.close()
		return nil, fmt.Errorf("open browser process %d: %w", p.Pid, err)
	}
	r, _, err = procAssignProcessToJobObject.Call(uintptr(b.job), uintptr(h))
	_ = syscall.CloseHandle(h)
	if r == 0 {
		b.close()
		return nil, fmt.Errorf("put browser process %d in its job: %w", p.Pid, err)
	}
	if err := resumeProcess(uint32(p.Pid)); err != nil {
		b.close()
		return nil, err
	}
	return b, nil
}

// resumeProcess resumes the threads of a process started suspended, which has only its initial thread.
func resumeProcess(pid uint32) error {
	snap, err := syscall.CreateToolhelp32Snapshot(syscall.TH32CS_SNAPTHREAD, 0)
	if err != nil {
		return fmt.Errorf("snapshot threads: %w", err)
	}
	defer syscall.CloseHandle(snap)
	resumed := 0
	e := threadEntry32{Size: uint32(unsafe.Sizeof(threadEntry32{}))}
	r, _, err := procThread32First.Call(uintptr(snap), uintptr(unsafe.Pointer(&e)))
	for ; r != 0; r, _, err = procThread32Next.Call(uintptr(snap), uintptr(unsafe.Pointer(&e))) {
		if e.OwnerProcessID != pid {
			continue
		}
		th, _, oerr := procOpenThread.Call(threadSuspendResume, 0, uintptr(e.ThreadID))
		if th == 0 {
			return fmt.Errorf("open browser thread %d: %w", e.ThreadID, oerr)
		}
		ret, _, rerr := procResumeThread.Call(th)
		_ = syscall.CloseHandle(syscall.Handle(th))
		if int32(ret) == -1 {
			return fmt.Errorf("resume browser thread %d: %w", e.ThreadID, rerr)
		}
		resumed++
	}
	if !errors.Is(err, syscall.ERROR_NO_MORE_FILES) {
		return fmt.Errorf("list threads: %w", err)
	}
	if resumed == 0 {
		return fmt.Errorf("browser process %d has no thread to resume", pid)
	}
	return nil
}

// end terminates every process in the browser's job and waits until the job has none left. Windows refuses to delete a file a process has open, and the network service's and other processes' files in the profile close only once they have exited, not when chrome.exe has. A process the kernel has been told to terminate runs no more code, but a thread blocked in a driver can hold its exit back; if one is still there after browserExitTimeout, end logs which and returns, leaving the profile's removal to report it if it still holds files there.
func (b *browserTree) end(t testing.TB) {
	t.Helper()
	if r, _, err := procTerminateJobObject.Call(uintptr(b.job), 1); r == 0 {
		t.Errorf("terminate headless browser job: %v", err)
		return
	}
	deadline := time.Now().Add(browserExitTimeout)
	for {
		var info jobObjectBasicAccountingInformation
		if r, _, err := procQueryInformationJobObject.Call(uintptr(b.job), jobObjectBasicAccountingInfoClass, uintptr(unsafe.Pointer(&info)), unsafe.Sizeof(info), 0); r == 0 {
			t.Errorf("query headless browser job: %v", err)
			return
		}
		if info.ActiveProcesses == 0 {
			return
		}
		if time.Now().After(deadline) {
			t.Logf("headless browser (process %d) still has %d of %d processes exiting %v after they were terminated: %s", b.pid, info.ActiveProcesses, info.TotalProcesses, browserExitTimeout, b.describeMembers())
			return
		}
		time.Sleep(browserExitPollInterval)
	}
}

// describeMembers names the processes still in the job, for diagnosing one that does not exit.
func (b *browserTree) describeMembers() string {
	var list jobObjectBasicProcessIDList
	r, _, err := procQueryInformationJobObject.Call(uintptr(b.job), jobObjectBasicProcessIDListClass, uintptr(unsafe.Pointer(&list)), unsafe.Sizeof(list), 0)
	// ERROR_MORE_DATA still fills the list as far as it goes.
	if r == 0 && !errors.Is(err, syscall.ERROR_MORE_DATA) {
		return fmt.Sprintf("list job processes: %v", err)
	}
	names := map[uint32]string{}
	if snap, err := syscall.CreateToolhelp32Snapshot(syscall.TH32CS_SNAPPROCESS, 0); err == nil {
		e := syscall.ProcessEntry32{Size: uint32(unsafe.Sizeof(syscall.ProcessEntry32{}))}
		for err = syscall.Process32First(snap, &e); err == nil; err = syscall.Process32Next(snap, &e) {
			names[e.ProcessID] = syscall.UTF16ToString(e.ExeFile[:])
		}
		_ = syscall.CloseHandle(snap)
	}
	parts := make([]string, 0, list.NumberOfProcessIdsInList)
	for _, id := range list.ProcessIDList[:list.NumberOfProcessIdsInList] {
		parts = append(parts, fmt.Sprintf("%d %s", id, names[uint32(id)]))
	}
	return strings.Join(parts, ", ")
}

// close closes the job, which kills any process still in it.
func (b *browserTree) close() {
	_ = syscall.CloseHandle(b.job)
}
