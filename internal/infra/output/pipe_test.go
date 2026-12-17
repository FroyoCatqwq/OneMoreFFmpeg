package output_test

import (
	"context"
	"errors"
	"os"
	"syscall"
	"testing"
	"time"

	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/infra/output"
	"github.com/stretchr/testify/require"
)

type failingWriter struct {
	err error
}

func (f failingWriter) Write([]byte) (int, error) {
	return 0, f.err
}

func TestPipeSafeWriterSwallowsBrokenPipeButPropagatesRealErrors(t *testing.T) {
	pw := output.NewPipeSafeWriter(failingWriter{err: syscall.EPIPE})
	n, err := pw.Write([]byte("hello"))
	require.NoError(t, err)
	require.Equal(t, 5, n)
	require.True(t, pw.Broken())

	diskErr := errors.New("no space left on device")
	pwReal := output.NewPipeSafeWriter(failingWriter{err: diskErr})
	_, err = pwReal.Write([]byte("hello"))
	require.ErrorIs(t, err, diskErr)
	require.False(t, pwReal.Broken())
}

func TestWatchStdoutPipeCancelsImmediatelyWhenReaderCloses(t *testing.T) {
	r, w, err := os.Pipe()
	require.NoError(t, err)
	defer func() { _ = w.Close() }()

	pipeOut := output.NewPipeSafeWriter(w)
	require.True(t, output.IsPipedOutput(pipeOut))

	watchCtx, pipeClosed, stop := output.WatchStdoutPipe(t.Context(), pipeOut)
	defer stop()

	// While reader end is open, context must stay active.
	select {
	case <-watchCtx.Done():
		t.Fatal("watchCtx canceled while pipe reader was still open")
	case <-time.After(120 * time.Millisecond):
	}
	require.False(t, pipeClosed())

	// Closing the reader end (as when `jq '.bad['` or `head -n 1` exits) must cancel watchCtx promptly.
	require.NoError(t, r.Close())
	select {
	case <-watchCtx.Done():
		require.ErrorIs(t, watchCtx.Err(), context.Canceled)
		require.True(t, pipeClosed())
	case <-time.After(2 * time.Second):
		t.Fatal("watchCtx was not canceled after pipe reader closed")
	}
}
