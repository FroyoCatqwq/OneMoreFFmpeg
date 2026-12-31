package capabilities_test

import (
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/core/model"
	appcaps "github.com/FroyoCatqwq/OneMoreFFmpeg/internal/feature/capabilities"
	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/infra/cache"
	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/testutil"
)

func TestCollectListPopulatesTotalEntriesAndNormalizesLegacyCache(t *testing.T) {
	fake := testutil.NewFakeFFmpeg(t)
	collector := newCollector(fake)
	cacheDir := t.TempDir()
	inst := testInstallation(fake)
	opts := appcaps.Options{Installation: inst, CacheDir: cacheDir}

	// 1. Cold CollectList populates TotalEntries == len(Entries) and UnfilteredTotal == 0.
	first, err := collector.CollectList(t.Context(), opts, "hwaccels")
	require.NoError(t, err)
	require.False(t, first.CacheHit)
	require.Equal(t, len(first.Entries), first.TotalEntries)
	require.Equal(t, 0, first.UnfilteredTotal)

	// 2. Simulate a legacy v1.4.11 disk cache entry where TotalEntries was stored as 0.
	store, err := cache.New[string, struct {
		Data      model.CapabilityListData `json:"data"`
		RawStdout string                   `json:"raw_stdout,omitempty"`
	}](cache.Options{Dir: cacheDir, MaxSize: 16})
	require.NoError(t, err)
	legacy := first
	legacy.TotalEntries = 0
	cacheKey := "list-v2:hwaccels:" + first.Fingerprint
	require.NoError(t, store.Set(cacheKey, struct {
		Data      model.CapabilityListData `json:"data"`
		RawStdout string                   `json:"raw_stdout,omitempty"`
	}{Data: legacy}))

	// 3. Warm cache hit normalizes TotalEntries back to len(Entries).
	cached, err := collector.CollectList(t.Context(), opts, "hwaccels")
	require.NoError(t, err)
	require.True(t, cached.CacheHit)
	require.Equal(t, len(first.Entries), cached.TotalEntries)

	// 4. FilterList sets UnfilteredTotal and filtered TotalEntries, and CountOnly batch preserves both.
	filtered := appcaps.FilterList(cached, "cuda", "")
	require.Equal(t, 1, filtered.TotalEntries)
	require.Equal(t, len(first.Entries), filtered.UnfilteredTotal)

	batch, err := collector.CollectBatch(t.Context(), opts, []appcaps.BatchSpec{
		{Kind: "list", Target: "hwaccels"},
	}, appcaps.BatchOptions{Match: "cuda", CountOnly: true})
	require.NoError(t, err)
	require.Len(t, batch.Items, 1)
	require.NotNil(t, batch.Items[0].List)
	require.Equal(t, 1, batch.Items[0].List.TotalEntries)
	require.Equal(t, len(first.Entries), batch.Items[0].List.UnfilteredTotal)
	require.Empty(t, batch.Items[0].List.Entries)
}
