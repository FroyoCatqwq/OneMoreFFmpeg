package cache_test

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/infra/cache"
)

func TestStoreWritesZstdByDefaultAndCompresses(t *testing.T) {
	dir := t.TempDir()
	s, err := cache.New[string, string](cache.Options{Dir: dir})
	require.NoError(t, err)

	payload := strings.Repeat("encoder=libx264;description=H.264 / AVC / MPEG-4 AVC;", 400)
	require.NoError(t, s.Set("caps-full", payload))

	entries, err := os.ReadDir(dir)
	require.NoError(t, err)
	require.Len(t, entries, 1)
	name := entries[0].Name()
	require.True(t, strings.HasSuffix(name, ".json.zst"), "expected .json.zst file, got %s", name)

	raw, err := os.ReadFile(filepath.Join(dir, name))
	require.NoError(t, err)
	require.True(t, cache.IsZstdPayload(raw), "disk payload must begin with zstd magic")
	assert.Less(t, len(raw), len(payload)/5, "zstd payload must be substantially smaller than plain JSON")

	// Cold store reads back the exact value via disk hit, then warms L1.
	cold, err := cache.New[string, string](cache.Options{Dir: dir})
	require.NoError(t, err)
	got, ok, err := cold.GetErr("caps-full")
	require.NoError(t, err)
	require.True(t, ok)
	require.Equal(t, payload, got)
	st := cold.Stats()
	assert.Equal(t, uint64(0), st.MemHits)
	assert.Equal(t, uint64(1), st.DiskHits)

	got2, ok, err := cold.GetErr("caps-full")
	require.NoError(t, err)
	require.True(t, ok)
	require.Equal(t, payload, got2)
	st = cold.Stats()
	assert.Equal(t, uint64(1), st.MemHits)
	assert.Equal(t, uint64(1), st.DiskHits)
}

func TestStoreTransparentLegacyJSONFallbackAndUpgrade(t *testing.T) {
	dir := t.TempDir()

	// Write a legacy uncompressed .json entry.
	legacy, err := cache.New[string, string](cache.Options{Dir: dir, DisableCompression: true})
	require.NoError(t, err)
	require.NoError(t, legacy.Set("legacy-key", "legacy-value"))

	entries, err := os.ReadDir(dir)
	require.NoError(t, err)
	require.Len(t, entries, 1)
	require.True(t, strings.HasSuffix(entries[0].Name(), ".json"))
	require.False(t, strings.HasSuffix(entries[0].Name(), ".json.zst"))

	// Default zstd-enabled store transparently reads legacy .json.
	modern, err := cache.New[string, string](cache.Options{Dir: dir})
	require.NoError(t, err)
	got, ok, err := modern.GetErr("legacy-key")
	require.NoError(t, err)
	require.True(t, ok)
	require.Equal(t, "legacy-value", got)

	// Re-writing upgrades to .json.zst and removes the legacy .json file.
	require.NoError(t, modern.Set("legacy-key", "upgraded-value"))
	entries, err = os.ReadDir(dir)
	require.NoError(t, err)
	require.Len(t, entries, 1)
	require.True(t, strings.HasSuffix(entries[0].Name(), ".json.zst"))

	fresh, err := cache.New[string, string](cache.Options{Dir: dir})
	require.NoError(t, err)
	got, ok, err = fresh.GetErr("legacy-key")
	require.NoError(t, err)
	require.True(t, ok)
	require.Equal(t, "upgraded-value", got)
}

func TestStoreZstdBombLimitRejected(t *testing.T) {
	dir := t.TempDir()
	writer, err := cache.New[string, string](cache.Options{Dir: dir})
	require.NoError(t, err)

	// 256 KiB highly compressible payload shrinks to a few dozen bytes on disk.
	huge := strings.Repeat("A", 256*1024)
	require.NoError(t, writer.Set("bomb", huge))

	reader, err := cache.New[string, string](cache.Options{
		Dir:                  dir,
		MaxDecompressedBytes: 4096,
	})
	require.NoError(t, err)
	_, ok, err := reader.GetErr("bomb")
	require.Error(t, err)
	require.False(t, ok)
	require.True(t, errors.Is(err, cache.ErrDecompressedLimitExceeded), "got error: %v", err)
}

func TestStoreCorruptZstdAndPruneBothFormats(t *testing.T) {
	dir := t.TempDir()
	now := time.Now()
	sZst, err := cache.New[string, string](cache.Options{Dir: dir, TTL: time.Minute, Now: func() time.Time { return now }})
	require.NoError(t, err)
	require.NoError(t, sZst.Set("expired-zst", "v1"))

	sLegacy, err := cache.New[string, string](cache.Options{
		Dir: dir, TTL: time.Minute, DisableCompression: true, Now: func() time.Time { return now },
	})
	require.NoError(t, err)
	require.NoError(t, sLegacy.Set("expired-json", "v2"))

	// Write a corrupt .json.zst file (valid zstd magic followed by garbage).
	corruptPath := filepath.Join(dir, "deadbeef.json.zst")
	require.NoError(t, os.WriteFile(corruptPath, []byte{0x28, 0xB5, 0x2F, 0xFD, 0xFF, 0x00, 0x01}, 0o600))

	// Add a symlink ending in .json.zst that Prune must never touch.
	outside := filepath.Join(t.TempDir(), "outside.json.zst")
	require.NoError(t, os.WriteFile(outside, []byte("keep-me"), 0o600))
	symlinkCreated := os.Symlink(outside, filepath.Join(dir, "link.json.zst")) == nil

	// Advance past TTL and add one fresh entry that must survive Prune.
	later := now.Add(2 * time.Minute)
	sFresh, err := cache.New[string, string](cache.Options{Dir: dir, TTL: time.Minute, Now: func() time.Time { return later }})
	require.NoError(t, err)
	require.NoError(t, sFresh.Set("fresh-zst", "v3"))

	removed, err := sFresh.Prune()
	require.NoError(t, err)
	assert.Equal(t, 3, removed, "expired .json.zst, expired .json, and corrupt .json.zst must be pruned")

	v, ok, err := sFresh.GetErr("fresh-zst")
	require.NoError(t, err)
	require.True(t, ok)
	assert.Equal(t, "v3", v)

	if symlinkCreated {
		data, readErr := os.ReadFile(outside)
		require.NoError(t, readErr)
		assert.Equal(t, "keep-me", string(data))
	}
}

func TestStoreInvalidateRemovesBothZstdAndLegacy(t *testing.T) {
	dir := t.TempDir()
	sLegacy, err := cache.New[string, string](cache.Options{Dir: dir, DisableCompression: true})
	require.NoError(t, err)
	require.NoError(t, sLegacy.Set("dual", "old"))

	sZst, err := cache.New[string, string](cache.Options{Dir: dir})
	require.NoError(t, err)
	require.NoError(t, sZst.InvalidateErr("dual"))

	entries, err := os.ReadDir(dir)
	require.NoError(t, err)
	assert.Empty(t, entries)
}

func TestStoreL1MemHitsAndExternalTamperInvalidation(t *testing.T) {
	dir := t.TempDir()
	s, err := cache.New[string, string](cache.Options{Dir: dir})
	require.NoError(t, err)

	_, ok, err := s.GetErr("hot")
	require.NoError(t, err)
	require.False(t, ok)
	assert.Equal(t, uint64(1), s.Stats().Misses)

	require.NoError(t, s.Set("hot", "value-1"))
	v, ok, err := s.GetErr("hot")
	require.NoError(t, err)
	require.True(t, ok)
	assert.Equal(t, "value-1", v)
	assert.Equal(t, uint64(1), s.Stats().MemHits)
	assert.Equal(t, uint64(0), s.Stats().DiskHits)

	// Externally corrupt the underlying disk file: stat-validated L1 must detect it.
	entries, err := os.ReadDir(dir)
	require.NoError(t, err)
	require.Len(t, entries, 1)
	require.NoError(t, os.WriteFile(filepath.Join(dir, entries[0].Name()), []byte("{broken"), 0o600))

	_, ok, err = s.GetErr("hot")
	require.Error(t, err)
	require.False(t, ok)
}

func TestPoolConcurrentReuseAndEviction(t *testing.T) {
	pool := cache.NewPool[string, string](cache.Options{MaxSize: 16}, 2)
	dirA := t.TempDir()
	dirB := t.TempDir()
	dirC := t.TempDir()

	storeA, err := pool.Get(dirA)
	require.NoError(t, err)
	require.NoError(t, storeA.Set("k", "val-a"))

	var wg sync.WaitGroup
	for range 16 {
		wg.Go(func() {
			s, gerr := pool.Get(dirA)
			assert.NoError(t, gerr)
			assert.Same(t, storeA, s)
			v, ok, rerr := s.GetErr("k")
			assert.NoError(t, rerr)
			assert.True(t, ok)
			assert.Equal(t, "val-a", v)
		})
	}
	wg.Wait()

	stats := pool.Stats()
	assert.Equal(t, uint64(16), stats.MemHits)
	assert.Equal(t, uint64(0), stats.DiskHits)

	// Opening dirB and dirC exceeds maxDirs=2 and evicts dirA from the pool
	// without losing the persisted .json.zst file on disk.
	storeB, err := pool.Get(dirB)
	require.NoError(t, err)
	require.NoError(t, storeB.Set("b", fmt.Sprintf("val-%d", 2)))
	_, err = pool.Get(dirC)
	require.NoError(t, err)

	reopenedA, err := pool.Get(dirA)
	require.NoError(t, err)
	assert.NotSame(t, storeA, reopenedA)
	v, ok, err := reopenedA.GetErr("k")
	require.NoError(t, err)
	require.True(t, ok)
	assert.Equal(t, "val-a", v)
}
