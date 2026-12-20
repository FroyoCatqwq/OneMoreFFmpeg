package preflight_test

import (
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/core/model"
	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/feature/preflight"
	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/infra/cache"
	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/testutil"
)

func TestRunnerReusesL1CacheAcrossConcurrentRequests(t *testing.T) {
	fake := testutil.NewFakeFFmpeg(t)
	runner := preflight.New()
	runner.Exec.Env = fake.CapabilityEnv()
	runner.Collector.Runner.Env = fake.CapabilityEnv()

	cacheDir := t.TempDir()
	opts := preflight.Options{
		Installation: model.Installation{
			ID:                  "inst-preflight-l1",
			Fingerprint:         strings.Repeat("a", 64),
			VersionStdoutSHA256: strings.Repeat("b", 64),
			RootDir:             fake.Dir,
			FFmpeg:              fake.FFmpegPath,
			FFprobe:             fake.FFprobePath,
			FFplay:              fake.FFplayPath,
		},
		Codec:            "libx264",
		Timeout:          3 * time.Second,
		CacheDir:         cacheDir,
		HardwareOverride: &model.HardwareData{Schema: model.HardwareSchema},
	}

	first, err := runner.Run(t.Context(), opts)
	require.NoError(t, err)
	require.False(t, first.CacheHit)

	preflightCacheDir := filepath.Join(cacheDir, "preflight")
	entries, err := os.ReadDir(preflightCacheDir)
	require.NoError(t, err)
	require.Len(t, entries, 1)
	require.True(t, strings.HasSuffix(entries[0].Name(), ".json.zst"))
	raw, err := os.ReadFile(filepath.Join(preflightCacheDir, entries[0].Name()))
	require.NoError(t, err)
	require.True(t, cache.IsZstdPayload(raw))

	const workers = 8
	var wg sync.WaitGroup
	for range workers {
		wg.Go(func() {
			got, rerr := runner.Run(t.Context(), opts)
			assert.NoError(t, rerr)
			assert.True(t, got.CacheHit)
			assert.NotEmpty(t, got.Checks)
		})
	}
	wg.Wait()

	stats := runner.CacheStats()
	assert.Equal(t, uint64(workers), stats.MemHits, "warm concurrent preflight reads must hit L1 otter cache")
	assert.Equal(t, uint64(0), stats.DiskHits, "warm same-runner reads must not re-read disk")
}
