package capabilities_test

import (
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	appcaps "github.com/FroyoCatqwq/OneMoreFFmpeg/internal/feature/capabilities"
	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/infra/cache"
	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/testutil"
)

func TestCollectorReusesL1CacheAcrossConcurrentRequests(t *testing.T) {
	fake := testutil.NewFakeFFmpeg(t)
	collector := newCollector(fake)
	cacheDir := t.TempDir()
	opts := appcaps.Options{
		Installation: testInstallation(fake),
		HelpTopic:    "full",
		CacheDir:     cacheDir,
	}

	first, err := collector.Collect(t.Context(), opts)
	require.NoError(t, err)
	require.False(t, first.CacheHit)

	// Confirm zstd disk artifact was written.
	entries, err := os.ReadDir(cacheDir)
	require.NoError(t, err)
	require.Len(t, entries, 1)
	require.True(t, strings.HasSuffix(entries[0].Name(), ".json.zst"))
	raw, err := os.ReadFile(filepath.Join(cacheDir, entries[0].Name()))
	require.NoError(t, err)
	require.True(t, cache.IsZstdPayload(raw))

	// Warm list & help caches once as well.
	list1, err := collector.CollectList(t.Context(), opts, "encoders")
	require.NoError(t, err)
	require.False(t, list1.CacheHit)
	help1, err := collector.CollectHelp(t.Context(), opts, "encoder=libx264")
	require.NoError(t, err)
	require.False(t, help1.CacheHit)

	// Concurrent reads on the same Collector (simulating serve/mcp) must all hit L1
	// with zero data races and zero disk re-reads.
	const workers = 8
	var wg sync.WaitGroup
	for range workers {
		wg.Go(func() {
			gotSet, serr := collector.Collect(t.Context(), opts)
			assert.NoError(t, serr)
			assert.True(t, gotSet.CacheHit)
			assert.NotEmpty(t, gotSet.Encoders)

			gotList, lerr := collector.CollectList(t.Context(), opts, "encoders")
			assert.NoError(t, lerr)
			assert.True(t, gotList.CacheHit)
			assert.NotEmpty(t, gotList.Entries)

			gotHelp, herr := collector.CollectHelp(t.Context(), opts, "encoder=libx264")
			assert.NoError(t, herr)
			assert.True(t, gotHelp.CacheHit)
			assert.True(t, gotHelp.Found)
		})
	}
	wg.Wait()

	stats := collector.CacheStats()
	assert.Equal(t, uint64(workers*3), stats.MemHits, "all warm concurrent reads must hit L1 otter cache")
	assert.Equal(t, uint64(0), stats.DiskHits, "warm same-collector reads must not re-read disk")
}

func TestCollectorReadsLegacyPlainJSONCacheTransparently(t *testing.T) {
	fake := testutil.NewFakeFFmpeg(t)
	collector := newCollector(fake)
	cacheDir := t.TempDir()
	opts := appcaps.Options{
		Installation: testInstallation(fake),
		HelpTopic:    "full",
		CacheDir:     cacheDir,
	}

	first, err := collector.Collect(t.Context(), opts)
	require.NoError(t, err)
	require.False(t, first.CacheHit)

	entries, err := os.ReadDir(cacheDir)
	require.NoError(t, err)
	require.Len(t, entries, 1)
	zstPath := filepath.Join(cacheDir, entries[0].Name())
	raw, err := os.ReadFile(zstPath)
	require.NoError(t, err)
	plain, err := cache.DecodeRaw(raw)
	require.NoError(t, err)

	// Replace .json.zst with legacy plain .json file.
	legacyPath := strings.TrimSuffix(zstPath, ".zst")
	require.NoError(t, os.WriteFile(legacyPath, plain, 0o600))
	require.NoError(t, os.Remove(zstPath))

	// A fresh Collector must hit the legacy .json cache transparently.
	fresh := newCollector(fake)
	second, err := fresh.Collect(t.Context(), opts)
	require.NoError(t, err)
	require.True(t, second.CacheHit)
	assert.Equal(t, uint64(1), fresh.CacheStats().DiskHits)

	// Refresh upgrades back to .json.zst and cleans up the legacy .json file.
	refreshOpts := opts
	refreshOpts.Refresh = true
	third, err := fresh.Collect(t.Context(), refreshOpts)
	require.NoError(t, err)
	require.False(t, third.CacheHit)

	entries, err = os.ReadDir(cacheDir)
	require.NoError(t, err)
	require.Len(t, entries, 1)
	require.True(t, strings.HasSuffix(entries[0].Name(), ".json.zst"))
}
