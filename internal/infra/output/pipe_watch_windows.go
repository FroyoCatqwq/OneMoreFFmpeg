//go:build windows

package output

import (
	"context"
	"io"
	"os"
	"sync"
	"sync/atomic"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

var (
	ntdllMod                   = windows.NewLazySystemDLL("ntdll.dll")
	procNtQueryInformationFile = ntdllMod.NewProc("NtQueryInformationFile")
)

const (
	filePipeLocalInformationClass = 24
	filePipeDisconnectedState     = 1
	filePipeConnectedState        = 3
	filePipeClosingState          = 4

	// NTSTATUS values that explicitly confirm a broken/closing pipe handle.
	statusPipeDisconnected uintptr = 0xC00000B0
	statusPipeClosing      uintptr = 0xC00000B1
	statusPipeBroken       uintptr = 0xC000014B

	defaultPipePollInterval       = 50 * time.Millisecond
	maxConsecutivePipeQueryErrors = 5
)

type ioStatusBlock struct {
	Status      uintptr
	Information uintptr
}

// filePipeLocalInformation mirrors Windows FILE_PIPE_LOCAL_INFORMATION.
type filePipeLocalInformation struct {
	NamedPipeType          uint32
	NamedPipeConfiguration uint32
	MaximumInstances       uint32
	CurrentInstances       uint32
	InboundQuota           uint32
	ReadDataAvailable      uint32
	OutboundQuota          uint32
	WriteQuotaAvailable    uint32
	NamedPipeState         uint32
	NamedPipeEnd           uint32
}

// pipeStateResult separates a confirmed pipe state from an API query failure so
// transient NtQueryInformationFile errors are never mistaken for a closed pipe.
type pipeStateResult struct {
	State    uint32
	NTStatus uintptr
	Valid    bool
}

func isConfirmedBrokenPipe(res pipeStateResult) bool {
	if res.Valid {
		return res.State == filePipeClosingState || res.State == filePipeDisconnectedState
	}
	switch res.NTStatus {
	case statusPipeBroken, statusPipeClosing, statusPipeDisconnected:
		return true
	default:
		return false
	}
}

func queryPipeState(handle windows.Handle) pipeStateResult {
	if err := procNtQueryInformationFile.Find(); err != nil {
		return pipeStateResult{Valid: false}
	}
	var iosb ioStatusBlock
	var info filePipeLocalInformation
	r1, _, _ := procNtQueryInformationFile.Call(
		uintptr(handle),
		uintptr(unsafe.Pointer(&iosb)),
		uintptr(unsafe.Pointer(&info)),
		unsafe.Sizeof(info),
		uintptr(filePipeLocalInformationClass),
	)
	if r1 != 0 {
		return pipeStateResult{NTStatus: r1, Valid: false}
	}
	return pipeStateResult{State: info.NamedPipeState, Valid: true}
}

// WatchStdoutPipe monitors a Windows pipe stdout handle using read-only
// NtQueryInformationFile(FilePipeLocalInformation) and cancels the returned
// context immediately if the downstream consumer closes the read end (e.g.
// `one-more-ffmpeg preflight --all --json | jq '.invalid['`). For non-pipe
// destinations (console, regular files, buffers) or non-pipe query failures it
// never cancels prematurely; PipeSafeWriter remains the final write safeguard.
func WatchStdoutPipe(ctx context.Context, w io.Writer) (context.Context, func() bool, func()) {
	neverClosed := func() bool { return false }
	noopStop := func() {}
	file, ok := unwrapWriter(w).(*os.File)
	if !ok || file == nil {
		return ctx, neverClosed, noopStop
	}
	handle := windows.Handle(file.Fd())
	fileType, err := windows.GetFileType(handle)
	if err != nil || fileType != windows.FILE_TYPE_PIPE {
		return ctx, neverClosed, noopStop
	}
	return watchPipeLoop(ctx, defaultPipePollInterval, maxConsecutivePipeQueryErrors, func() pipeStateResult {
		return queryPipeState(handle)
	})
}

func watchPipeLoop(
	ctx context.Context,
	pollInterval time.Duration,
	maxQueryErrors int,
	query func() pipeStateResult,
) (context.Context, func() bool, func()) {
	neverClosed := func() bool { return false }
	noopStop := func() {}
	if pollInterval <= 0 {
		pollInterval = defaultPipePollInterval
	}
	if maxQueryErrors <= 0 {
		maxQueryErrors = maxConsecutivePipeQueryErrors
	}

	initial := query()
	if isConfirmedBrokenPipe(initial) {
		watchCtx, cancel := context.WithCancel(ctx)
		var pipeClosed atomic.Bool
		pipeClosed.Store(true)
		cancel()
		return watchCtx, pipeClosed.Load, func() {}
	}
	if !initial.Valid || initial.State != filePipeConnectedState {
		return ctx, neverClosed, noopStop
	}

	watchCtx, cancel := context.WithCancel(ctx)
	var pipeClosed atomic.Bool
	stopCh := make(chan struct{})
	var stopOnce sync.Once
	stop := func() {
		stopOnce.Do(func() {
			close(stopCh)
			cancel()
		})
	}

	go func() {
		ticker := time.NewTicker(pollInterval)
		defer ticker.Stop()
		consecutiveErrors := 0
		for {
			select {
			case <-stopCh:
				return
			case <-ctx.Done():
				return
			case <-ticker.C:
				res := query()
				if isConfirmedBrokenPipe(res) {
					pipeClosed.Store(true)
					cancel()
					return
				}
				if !res.Valid {
					consecutiveErrors++
					if consecutiveErrors >= maxQueryErrors {
						// Stop polling rather than falsely canceling an active command;
						// actual stdout writes still enforce broken-pipe detection.
						return
					}
					continue
				}
				consecutiveErrors = 0
			}
		}
	}()

	return watchCtx, pipeClosed.Load, stop
}
