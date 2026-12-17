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

func queryPipeState(handle windows.Handle) (uint32, bool) {
	if err := procNtQueryInformationFile.Find(); err != nil {
		return 0, false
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
		return 0, false
	}
	return info.NamedPipeState, true
}

// WatchStdoutPipe monitors a Windows pipe stdout handle using read-only
// NtQueryInformationFile(FilePipeLocalInformation) and cancels the returned
// context immediately if the downstream consumer closes the read end (e.g.
// `one-more-ffmpeg preflight --all --json | jq '.invalid['`). For non-pipe
// destinations (console, regular files, buffers) it is a zero-cost no-op.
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
	initialState, ok := queryPipeState(handle)
	if !ok {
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

	if initialState == filePipeClosingState || initialState == filePipeDisconnectedState {
		pipeClosed.Store(true)
		cancel()
		return watchCtx, pipeClosed.Load, stop
	}
	if initialState != filePipeConnectedState {
		return ctx, neverClosed, noopStop
	}

	go func() {
		ticker := time.NewTicker(50 * time.Millisecond)
		defer ticker.Stop()
		for {
			select {
			case <-stopCh:
				return
			case <-ctx.Done():
				return
			case <-ticker.C:
				state, ok := queryPipeState(handle)
				if !ok || state == filePipeClosingState || state == filePipeDisconnectedState {
					pipeClosed.Store(true)
					cancel()
					return
				}
			}
		}
	}()

	return watchCtx, pipeClosed.Load, stop
}
