package download_test

import (
	"bytes"
	"context"
	"strings"
	"sync"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/feature/download"
)

type recordingProgress struct {
	mu        sync.Mutex
	label     string
	total     int64
	updates   []int64
	completed int
	failed    int
	aborted   int
	closed    int
}

func (p *recordingProgress) Update(n int64) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.updates = append(p.updates, n)
}

func (p *recordingProgress) Complete() {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.completed++
}

func (p *recordingProgress) Fail(error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.failed++
}

func (p *recordingProgress) Abort() {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.aborted++
}

func (p *recordingProgress) Close() {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.closed++
}

func newRecorderFactory(rec **recordingProgress) download.ProgressFactory {
	return func(label string, total int64) download.Progress {
		r := &recordingProgress{label: label, total: total}
		*rec = r
		return r
	}
}

func TestFetchProgressCompleteOnSuccess(t *testing.T) {
	fixture := newFixture(t, []byte("payload-bytes"))
	dir := t.TempDir()
	var rec *recordingProgress
	instance, err := download.New(download.Options{Dir: dir, MaxBytes: 1 << 20, Progress: newRecorderFactory(&rec)})
	require.NoError(t, err)
	_, err = instance.Fetch(context.Background(), fixture.release())
	require.NoError(t, err)
	require.NotNil(t, rec)
	require.Equal(t, 1, rec.completed)
	require.Zero(t, rec.failed)
	require.Zero(t, rec.aborted)
	require.Equal(t, 1, rec.closed)
	require.NotEmpty(t, rec.updates)
}

func TestFetchProgressFailureNeverShowsComplete(t *testing.T) {
	fixture := newFixture(t, []byte("payload-bytes"))
	release := fixture.release()
	release.AssetSHA256 = strings.Repeat("0", 64)
	release.ChecksumsURL = ""
	dir := t.TempDir()
	var rec *recordingProgress
	instance, err := download.New(download.Options{Dir: dir, MaxBytes: 1 << 20, Progress: newRecorderFactory(&rec)})
	require.NoError(t, err)
	_, err = instance.Fetch(context.Background(), release)
	require.Error(t, err)
	require.NotNil(t, rec)
	require.Equal(t, 1, rec.failed)
	require.Zero(t, rec.completed)
	require.Zero(t, rec.aborted)
	require.Equal(t, 1, rec.closed)
}

func TestFetchProgressCancelNeverShowsComplete(t *testing.T) {
	fixture := newFixture(t, bytes.Repeat([]byte("x"), 4096))
	dir := t.TempDir()
	var rec *recordingProgress
	instance, err := download.New(download.Options{Dir: dir, MaxBytes: 1 << 20, Progress: newRecorderFactory(&rec)})
	require.NoError(t, err)
	ctx, cancel := context.WithCancel(context.Background())
	cancel() // cancel before fetch
	_, err = instance.Fetch(ctx, fixture.release())
	require.Error(t, err)
	if rec != nil {
		require.Zero(t, rec.completed)
		require.Equal(t, 1, rec.aborted)
		require.Equal(t, 1, rec.closed)
	}
}
