package detect_test

import (
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	appdetect "github.com/FroyoCatqwq/OneMoreFFmpeg/internal/feature/detect"
	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/testutil"
)

func setFakeVersion(t *testing.T, ver string) {
	t.Helper()
	t.Setenv("OMF_FAKE_VERSION_FFMPEG", ver)
	t.Setenv("OMF_FAKE_VERSION_FFPROBE", ver)
	t.Setenv("OMF_FAKE_VERSION_FFPLAY", ver)
	t.Setenv("OMF_FAKE_EXIT", "0")
}

func TestProbeCacheL1AndL2WarmHit(t *testing.T) {
	fake := testutil.NewFakeFFmpeg(t)
	setFakeVersion(t, "n9.0.2")
	cacheDir := filepath.Join(t.TempDir(), "probe-cache")

	d1 := appdetect.New()
	opts := isolatedOptions()
	opts.Dir = fake.Dir
	opts.CacheDir = cacheDir
	opts.WriteCache = true

	// 1st call: cold miss -> populates both L1 and L2.
	res1, err := d1.Detect(t.Context(), opts)
	require.NoError(t, err)
	require.Len(t, res1.Installations, 1)
	require.Equal(t, "healthy", res1.Installations[0].Status)
	require.Equal(t, "n9.0.2", res1.Installations[0].Version)

	entries, err := os.ReadDir(filepath.Join(cacheDir, "detect-probes"))
	require.NoError(t, err)
	require.NotEmpty(t, entries, "WriteCache=true should persist L2 .json.zst entry")

	// 2nd call on same detector: L1 memory hit.
	res2, err := d1.Detect(t.Context(), opts)
	require.NoError(t, err)
	require.Equal(t, res1.Installations[0].ID, res2.Installations[0].ID)
	require.Equal(t, res1.Installations[0].Fingerprint, res2.Installations[0].Fingerprint)
	memStats1, _ := d1.ProbeCacheStats()
	require.GreaterOrEqual(t, memStats1.MemHits, uint64(1))

	// 3rd call on a brand-new detector sharing cacheDir (simulating next CLI process):
	// L2 disk hit with fresh Sources from PATH instead of stale explicit_dir.
	t.Setenv("PATH", fake.Dir)
	d2 := appdetect.New()
	opts2 := isolatedOptions()
	opts2.NoPath = false
	opts2.CacheDir = cacheDir
	opts2.WriteCache = false // read-only detect can still consume existing L2

	res3, err := d2.Detect(t.Context(), opts2)
	require.NoError(t, err)
	require.Len(t, res3.Installations, 1)
	require.Equal(t, res1.Installations[0].ID, res3.Installations[0].ID)
	require.Contains(t, res3.Installations[0].Sources, "PATH")
	require.NotContains(t, res3.Installations[0].Sources, "explicit_dir")
	_, diskStats2 := d2.ProbeCacheStats()
	require.GreaterOrEqual(t, diskStats2.DiskHits, uint64(1))
}

func TestProbeCacheStatInvalidation(t *testing.T) {
	fake := testutil.NewFakeFFmpeg(t)
	setFakeVersion(t, "n9.0.2")
	cacheDir := filepath.Join(t.TempDir(), "probe-cache")

	d := appdetect.New()
	opts := isolatedOptions()
	opts.Dir = fake.Dir
	opts.CacheDir = cacheDir
	opts.WriteCache = true

	res1, err := d.Detect(t.Context(), opts)
	require.NoError(t, err)
	require.Equal(t, "n9.0.2", res1.Installations[0].Version)

	// Touch mtime on ffmpeg binary and change reported version; cache key must
	// immediately change without waiting for TTL expiry.
	future := time.Now().Add(5 * time.Second)
	require.NoError(t, os.Chtimes(fake.FFmpegPath, future, future))
	setFakeVersion(t, "n9.1.0")

	res2, err := d.Detect(t.Context(), opts)
	require.NoError(t, err)
	require.Len(t, res2.Installations, 1)
	require.Equal(t, "n9.1.0", res2.Installations[0].Version)
}

func TestProbeCacheReadOnlyZeroDiskWrite(t *testing.T) {
	fake := testutil.NewFakeFFmpeg(t)
	setFakeVersion(t, "n9.0.2")
	cacheDir := filepath.Join(t.TempDir(), "must-not-be-created")

	d := appdetect.New()
	opts := isolatedOptions()
	opts.Dir = fake.Dir
	opts.CacheDir = cacheDir
	opts.WriteCache = false // default for read-only detect

	res1, err := d.Detect(t.Context(), opts)
	require.NoError(t, err)
	require.Len(t, res1.Installations, 1)
	require.Equal(t, "healthy", res1.Installations[0].Status)

	// Zero disk writes: cacheDir must not even be created.
	_, statErr := os.Stat(cacheDir)
	require.ErrorIs(t, statErr, os.ErrNotExist)

	// Repeated call in the same process still benefits from L1 memory cache.
	res2, err := d.Detect(t.Context(), opts)
	require.NoError(t, err)
	require.Equal(t, res1.Installations[0].ID, res2.Installations[0].ID)
	memStats, _ := d.ProbeCacheStats()
	require.GreaterOrEqual(t, memStats.MemHits, uint64(1))
}

func TestProbeCacheNoCacheAndValidateBypass(t *testing.T) {
	fake := testutil.NewFakeFFmpeg(t)
	setFakeVersion(t, "n9.0.2")
	cacheDir := filepath.Join(t.TempDir(), "probe-cache")

	d := appdetect.New()
	opts := isolatedOptions()
	opts.Dir = fake.Dir
	opts.CacheDir = cacheDir
	opts.WriteCache = true

	// Warm both L1 and L2 with version n9.0.2.
	res1, err := d.Detect(t.Context(), opts)
	require.NoError(t, err)
	require.Equal(t, "n9.0.2", res1.Installations[0].Version)

	// Switch fake output without touching file mtime/size: cached read would still
	// return n9.0.2, but --no-cache and ValidateDir MUST see live results.
	setFakeVersion(t, "n9.2.0")

	noCacheOpts := opts
	noCacheOpts.NoCache = true
	resNoCache, err := d.Detect(t.Context(), noCacheOpts)
	require.NoError(t, err)
	require.Equal(t, "n9.2.0", resNoCache.Installations[0].Version)

	// Force ffmpeg -version failure without touching file stat: ValidateDir MUST
	// bypass both L1 and L2 and report unusable immediately.
	t.Setenv("OMF_FAKE_EXIT", "1")
	report, err := d.ValidateDir(t.Context(), fake.Dir, opts)
	require.NoError(t, err)
	require.Equal(t, "unusable", report.Status)
}

func TestProbeCacheNoNegativeCaching(t *testing.T) {
	fake := testutil.NewFakeFFmpeg(t)
	setFakeVersion(t, "n9.0.2")
	t.Setenv("OMF_FAKE_EXIT", "1")
	cacheDir := filepath.Join(t.TempDir(), "probe-cache")

	d := appdetect.New()
	opts := isolatedOptions()
	opts.Dir = fake.Dir
	opts.CacheDir = cacheDir
	opts.WriteCache = true

	resBad, err := d.Detect(t.Context(), opts)
	require.NoError(t, err)
	require.Len(t, resBad.Installations, 1)
	require.Equal(t, "unusable", resBad.Installations[0].Status)

	// Disk cache must stay empty (no negative cache poisoning).
	if entries, rerr := os.ReadDir(filepath.Join(cacheDir, "detect-probes")); rerr == nil {
		require.Empty(t, entries, "unusable probe must not be persisted to L2")
	}

	// Fix environment without changing binary stat: next call must immediately recover.
	t.Setenv("OMF_FAKE_EXIT", "0")
	resGood, err := d.Detect(t.Context(), opts)
	require.NoError(t, err)
	require.Len(t, resGood.Installations, 1)
	require.Equal(t, "healthy", resGood.Installations[0].Status)
}

func TestProbeCacheSingleflightAntiStampede(t *testing.T) {
	fake := testutil.NewFakeFFmpeg(t)
	setFakeVersion(t, "n9.0.2")
	cacheDir := filepath.Join(t.TempDir(), "probe-cache")

	d := appdetect.New()
	opts := isolatedOptions()
	opts.Dir = fake.Dir
	opts.CacheDir = cacheDir
	opts.WriteCache = true

	const workers = 16
	var wg sync.WaitGroup
	wg.Add(workers)
	errs := make(chan error, workers)
	ids := make(chan string, workers)

	start := make(chan struct{})
	for range workers {
		go func() {
			defer wg.Done()
			<-start
			res, err := d.Detect(t.Context(), opts)
			if err != nil {
				errs <- err
				return
			}
			if len(res.Installations) != 1 || res.Installations[0].Status != "healthy" {
				errs <- os.ErrInvalid
				return
			}
			ids <- res.Installations[0].ID
		}()
	}
	close(start)
	wg.Wait()
	close(errs)
	close(ids)

	for err := range errs {
		require.NoError(t, err)
	}
	var firstID string
	count := 0
	for id := range ids {
		if firstID == "" {
			firstID = id
		}
		require.Equal(t, firstID, id)
		count++
	}
	require.Equal(t, workers, count)
	memStats, _ := d.ProbeCacheStats()
	require.GreaterOrEqual(t, memStats.MemHits+memStats.Misses, uint64(1))
}

func TestProbeCacheMemTTLExpiry(t *testing.T) {
	fake := testutil.NewFakeFFmpeg(t)
	setFakeVersion(t, "n9.0.2")
	d := appdetect.New()
	d.ProbeMemTTL = 60 * time.Millisecond

	opts := isolatedOptions()
	opts.Dir = fake.Dir
	opts.CacheDir = filepath.Join(t.TempDir(), "no-disk")
	opts.WriteCache = false

	res1, err := d.Detect(t.Context(), opts)
	require.NoError(t, err)
	require.Equal(t, "n9.0.2", res1.Installations[0].Version)

	// Switch version without changing mtime; wait past L1 TTL.
	setFakeVersion(t, "n9.3.0")
	time.Sleep(110 * time.Millisecond)

	res2, err := d.Detect(t.Context(), opts)
	require.NoError(t, err)
	require.Equal(t, "n9.3.0", res2.Installations[0].Version)
}
