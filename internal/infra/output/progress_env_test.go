package output

import (
	"bytes"
	"errors"
	"strings"
	"sync"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestProgressNonTTYUsesStageLines(t *testing.T) {
	t.Setenv("CI", "true")
	t.Setenv("GITHUB_ACTIONS", "")
	t.Setenv("TERM", "dumb")
	t.Setenv("NO_COLOR", "")
	var buf bytes.Buffer
	p := NewProgress(&buf, "ffmpeg.zip", 100)
	p.Update(25)
	p.Update(50)
	p.Complete()
	out := buf.String()
	require.Contains(t, out, "ffmpeg.zip: 25%")
	require.Contains(t, out, "ffmpeg.zip: 50%")
	require.Contains(t, out, "ffmpeg.zip: completed")
	require.Contains(t, out, "100%")
	require.False(t, strings.ContainsAny(out, "\r\x1b"), "stage logs must not contain animation: %q", out)
}

func TestProgressFailNeverShowsComplete(t *testing.T) {
	t.Setenv("CI", "true")
	var buf bytes.Buffer
	p := NewProgress(&buf, "ffmpeg.zip", 100)
	p.Update(50) // real progress: half way
	p.Fail(errors.New("network read failed"))
	out := buf.String()
	require.Contains(t, out, "failed")
	require.Contains(t, out, "50%")
	require.NotContains(t, out, "100%")
	require.NotContains(t, out, "completed")
}

func TestProgressAbortNeverShowsComplete(t *testing.T) {
	t.Setenv("CI", "true")
	var buf bytes.Buffer
	p := NewProgress(&buf, "ffmpeg.zip", 100)
	p.Update(30)
	p.Abort()
	out := buf.String()
	require.Contains(t, out, "cancelled")
	require.NotContains(t, out, "100%")
	require.NotContains(t, out, "completed")
}

func TestProgressUnknownTotalHasNoFakePercent(t *testing.T) {
	t.Setenv("CI", "true")
	var buf bytes.Buffer
	p := NewProgress(&buf, "ffmpeg.zip", -1)
	p.Update(12345)
	p.Fail(errors.New("boom"))
	out := buf.String()
	require.NotContains(t, out, "%", "unknown total must never fabricate a percentage")
	require.Contains(t, out, "failed")
	require.Contains(t, out, "12")
}

func TestProgressTerminalIdempotent(t *testing.T) {
	t.Setenv("CI", "true")
	var buf bytes.Buffer
	p := NewProgress(&buf, "x", 100)
	p.Update(100)
	p.Complete()
	p.Complete()
	p.Fail(errors.New("late")) // ignored after terminal
	p.Abort()                  // ignored after terminal
	p.Close()
	require.Equal(t, 1, strings.Count(buf.String(), "completed"),
		"terminal states must be idempotent: %q", buf.String())
}

func TestMPBProgressKnownAndUnknownTotalLifecycle(t *testing.T) {
	var buf syncBuffer
	p := newMPBProgress(&buf, "ffmpeg.zip", 1024)
	p.Update(512)
	p.Update(1024) // clamped until Complete
	p.Complete()
	p.Complete()
	p.Close()

	out := buf.String()
	require.Contains(t, out, "ffmpeg.zip")
	require.Contains(t, out, "100 %")

	var unk syncBuffer
	p2 := newMPBProgress(&unk, "stream.bin", -1)
	p2.Update(2048)
	p2.Complete()
	p2.Close()
	require.Contains(t, unk.String(), "stream.bin")
}

func TestMPBProgressFailAndAbortNeverComplete(t *testing.T) {
	var failBuf syncBuffer
	pf := newMPBProgress(&failBuf, "bad.zip", 1024)
	pf.Update(512)
	pf.Fail(errors.New("sha256 mismatch"))
	pf.Complete()
	pf.Close()
	require.Contains(t, failBuf.String(), "bad.zip: failed (sha256 mismatch)")
	require.NotContains(t, failBuf.String(), "done")

	var abortBuf syncBuffer
	pa := newMPBProgress(&abortBuf, "abort.zip", 1024)
	pa.Update(256)
	pa.Abort()
	pa.Close()
	require.Contains(t, abortBuf.String(), "abort.zip: cancelled")
	require.NotContains(t, abortBuf.String(), "done")
}

func TestMPBProgressConcurrentUpdates(t *testing.T) {
	var buf syncBuffer
	p := newMPBProgress(&buf, "race.zip", 1000)
	done := make(chan struct{})
	go func() {
		defer close(done)
		for i := range 20 {
			p.Update(int64(i * 50))
		}
	}()
	<-done
	p.Complete()
	p.Close()
}

func TestProgressNilWriterIsNoop(t *testing.T) {
	p := NewProgress(nil, "x", 100)
	require.NotNil(t, p)
	p.Update(50)
	p.Complete()
	p.Fail(errors.New("ignored"))
	p.Abort()
	p.Close()
}

func TestInteractiveDetectsCI(t *testing.T) {
	t.Setenv("CI", "true")
	t.Setenv("GITHUB_ACTIONS", "")
	t.Setenv("TERM", "xterm")
	t.Setenv("NO_COLOR", "")
	var buf bytes.Buffer
	require.False(t, interactive(&buf), "CI must disable animation")
}

func TestInteractiveDetectsDumbTerm(t *testing.T) {
	t.Setenv("CI", "")
	t.Setenv("GITHUB_ACTIONS", "")
	t.Setenv("TERM", "dumb")
	t.Setenv("NO_COLOR", "")
	var buf bytes.Buffer
	require.False(t, interactive(&buf))
}

type syncBuffer struct {
	mu  sync.Mutex
	buf bytes.Buffer
}

func (s *syncBuffer) Write(p []byte) (int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.buf.Write(p)
}

func (s *syncBuffer) String() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.buf.String()
}
