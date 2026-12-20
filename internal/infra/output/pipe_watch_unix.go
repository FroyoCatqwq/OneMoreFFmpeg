//go:build !windows && !darwin

package output

import (
	"context"
	"io"
	"math"
	"os"
	"sync"
	"sync/atomic"

	"golang.org/x/sys/unix"
)

// WatchStdoutPipe monitors an OS pipe stdout handle and cancels the returned
// context immediately if the downstream consumer closes the read end (for
// example, `one-more-ffmpeg preflight --all --json | jq '.invalid['` or
// `| head -n 5`). For non-pipe destinations (TTY, regular files, buffers) it
// is a zero-cost no-op.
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
	rawFd := file.Fd()
	if rawFd > math.MaxInt32 {
		return ctx, neverClosed, noopStop
	}
	fd := int32(rawFd)
	if fd < 0 {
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
		pollFds := []unix.PollFd{{Fd: fd, Events: 0}}
		for {
			select {
			case <-stopCh:
				return
			case <-ctx.Done():
				return
			default:
			}
			pollFds[0].Revents = 0
			n, pollErr := unix.Poll(pollFds, 50)
			if pollErr != nil {
				if pollErr == unix.EINTR {
					continue
				}
				return
			}
			if n > 0 && pollFds[0].Revents&(unix.POLLERR|unix.POLLHUP|unix.POLLNVAL) != 0 {
				pipeClosed.Store(true)
				cancel()
				return
			}
		}
	}()

	return watchCtx, pipeClosed.Load, stop
}
