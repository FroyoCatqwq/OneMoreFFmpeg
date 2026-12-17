//go:build darwin

package output

import (
	"context"
	"io"
	"os"
	"sync"
	"sync/atomic"

	"golang.org/x/sys/unix"
)

// WatchStdoutPipe monitors an OS pipe stdout handle on macOS (Darwin/XNU) and
// cancels the returned context immediately if the downstream consumer closes
// the read end (for example, `one-more-ffmpeg preflight --all --json | jq '.invalid['`
// or `| head -n 5`). On Darwin, poll(2) with Events=0 on a pipe write-end does
// not reliably deliver POLLERR/POLLHUP when the read end closes, so we use
// kqueue with EVFILT_WRITE|EV_CLEAR and detect EV_EOF directly.
func WatchStdoutPipe(ctx context.Context, w io.Writer) (context.Context, func() bool, func()) {
	neverClosed := func() bool { return false }
	noopStop := func() {}
	file, ok := unwrapWriter(w).(*os.File)
	if !ok || file == nil {
		return ctx, neverClosed, noopStop
	}
	fi, err := file.Stat()
	if err != nil || fi.Mode()&os.ModeNamedPipe == 0 {
		return ctx, neverClosed, noopStop
	}
	fd := file.Fd()
	if int(fd) < 0 {
		return ctx, neverClosed, noopStop
	}

	kq, err := unix.Kqueue()
	if err != nil || kq < 0 {
		return ctx, neverClosed, noopStop
	}
	unix.CloseOnExec(kq)

	changes := []unix.Kevent_t{{
		Ident:  uint64(fd),
		Filter: unix.EVFILT_WRITE,
		Flags:  unix.EV_ADD | unix.EV_CLEAR,
	}}
	events := make([]unix.Kevent_t, 1)
	zeroTimeout := unix.Timespec{}
	var n int
	for {
		n, err = unix.Kevent(kq, changes, events, &zeroTimeout)
		if err == unix.EINTR {
			continue
		}
		break
	}
	if err != nil {
		_ = unix.Close(kq)
		return ctx, neverClosed, noopStop
	}
	if n > 0 {
		if events[0].Flags&unix.EV_EOF != 0 {
			_ = unix.Close(kq)
			watchCtx, cancel := context.WithCancel(ctx)
			cancel()
			return watchCtx, func() bool { return true }, noopStop
		}
		if events[0].Flags&unix.EV_ERROR != 0 {
			_ = unix.Close(kq)
			if unix.Errno(events[0].Data) == unix.EPIPE {
				watchCtx, cancel := context.WithCancel(ctx)
				cancel()
				return watchCtx, func() bool { return true }, noopStop
			}
			return ctx, neverClosed, noopStop
		}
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
		defer func() { _ = unix.Close(kq) }()
		timeout := unix.Timespec{Nsec: 50_000_000}
		for {
			select {
			case <-stopCh:
				return
			case <-ctx.Done():
				return
			default:
			}
			evCount, kerr := unix.Kevent(kq, nil, events, &timeout)
			if kerr != nil {
				if kerr == unix.EINTR {
					continue
				}
				return
			}
			if evCount > 0 && events[0].Flags&unix.EV_EOF != 0 {
				pipeClosed.Store(true)
				cancel()
				return
			}
		}
	}()

	return watchCtx, pipeClosed.Load, stop
}
