package output_test

import (
	"bytes"
	"errors"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/infra/output"
)

func TestWatchStdoutPipeNoopOnRegularFileAndBuffer(t *testing.T) {
	t.Run("buffer_writer", func(t *testing.T) {
		var buf bytes.Buffer
		pw := output.NewPipeSafeWriter(&buf)
		assert.False(t, output.IsPipedOutput(pw))

		watchCtx, closed, stop := output.WatchStdoutPipe(t.Context(), pw)
		defer stop()
		assert.False(t, closed())
		assert.NoError(t, watchCtx.Err())

		n, err := pw.Write([]byte("json-payload"))
		require.NoError(t, err)
		assert.Equal(t, len("json-payload"), n)
		assert.Equal(t, "json-payload", buf.String())
	})

	t.Run("regular_file_output", func(t *testing.T) {
		f, err := os.Create(filepath.Join(t.TempDir(), "stdout.json"))
		require.NoError(t, err)
		defer func() { _ = f.Close() }()

		pw := output.NewPipeSafeWriter(f)
		// Redirected regular files are non-TTY (IsPipedOutput == true), while
		// WatchStdoutPipe strictly checks for real pipe handles and stays a no-op.
		assert.True(t, output.IsPipedOutput(pw))

		watchCtx, closed, stop := output.WatchStdoutPipe(t.Context(), pw)
		defer stop()
		assert.False(t, closed())
		assert.NoError(t, watchCtx.Err())
	})
}

func TestPipeSafeWriterIdempotentAfterBrokenAndPropagatesShortWrite(t *testing.T) {
	t.Run("ignores_subsequent_writes_once_broken", func(t *testing.T) {
		pw := output.NewPipeSafeWriter(failingWriter{err: io.ErrClosedPipe})
		n1, err := pw.Write([]byte("first"))
		require.NoError(t, err)
		assert.Equal(t, 5, n1)
		assert.True(t, pw.Broken())

		// Subsequent writes must return cleanly without hitting the broken sink.
		n2, err := pw.Write([]byte("second-chunk"))
		require.NoError(t, err)
		assert.Equal(t, len("second-chunk"), n2)
	})

	t.Run("propagates_non_pipe_errors", func(t *testing.T) {
		customErr := errors.New("permission denied")
		pw := output.NewPipeSafeWriter(failingWriter{err: customErr})
		_, err := pw.Write([]byte("data"))
		require.ErrorIs(t, err, customErr)
		assert.False(t, pw.Broken())
	})
}

func TestWatchStdoutPipeStopIsIdempotent(t *testing.T) {
	r, w, err := os.Pipe()
	require.NoError(t, err)
	defer func() { _ = r.Close() }()
	defer func() { _ = w.Close() }()

	pw := output.NewPipeSafeWriter(w)
	watchCtx, closed, stop := output.WatchStdoutPipe(t.Context(), pw)
	stop()
	stop() // second call must not panic

	select {
	case <-watchCtx.Done():
	case <-time.After(time.Second):
		t.Fatal("watchCtx should be canceled after stop()")
	}
	assert.False(t, closed(), "explicit stop() must not mark pipeClosed=true")
}

func TestAuditP0_WindowsPipeQueryFailureNotTreatedAsBrokenPipe(t *testing.T) {
	if runtime.GOOS != "windows" {
		t.Skip("Windows-only NtQueryInformationFile pipe state audit test")
	}
	// Verify native Windows os.Pipe remains healthy while open and cancels only
	// when the read end is explicitly closed (unit query-failure cases are covered
	// in pipe_watch_windows_test.go).
	r, w, err := os.Pipe()
	require.NoError(t, err)
	defer func() { _ = w.Close() }()

	pw := output.NewPipeSafeWriter(w)
	watchCtx, closed, stop := output.WatchStdoutPipe(t.Context(), pw)
	defer stop()

	time.Sleep(80 * time.Millisecond)
	assert.False(t, closed())
	assert.NoError(t, watchCtx.Err())

	require.NoError(t, r.Close())
	select {
	case <-watchCtx.Done():
		assert.True(t, closed())
	case <-time.After(2 * time.Second):
		t.Fatal("closing Windows pipe reader must cancel watchCtx")
	}
}
