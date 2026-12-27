package capabilities_test

import (
	"context"
	"os"
	"sync"
	"testing"
	"time"

	apperrors "github.com/FroyoCatqwq/OneMoreFFmpeg/internal/core/errors"
	appcaps "github.com/FroyoCatqwq/OneMoreFFmpeg/internal/feature/capabilities"
	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/testutil"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestV1411ResolveScopeTopicsPropagatesCancelAndTimeout(t *testing.T) {
	fake := testutil.NewFakeFFmpeg(t)
	collector := newCollector(fake)
	opts := appcaps.Options{
		Installation: testInstallation(fake),
		NoCache:      true,
	}

	canceledCtx, cancel := context.WithCancel(t.Context())
	cancel()
	_, err := collector.ResolveScopeTopics(canceledCtx, opts, "libx264")
	require.Error(t, err)
	assert.Equal(t, apperrors.E9004, apperrors.From(err).Code, "canceled scope lookup must not misreport OMF-E2005")

	expiredCtx, expireCancel := context.WithDeadline(t.Context(), time.Now().Add(-time.Second))
	defer expireCancel()
	_, err = collector.ResolveScopeTopics(expiredCtx, opts, "libx264")
	require.Error(t, err)
	assert.Equal(t, apperrors.E1006, apperrors.From(err).Code, "timed out scope lookup must return OMF-E1006")
}

func TestV1411ProfileAllFailedReturnsErrorAndBatchFingerprintIncludesCountOnly(t *testing.T) {
	fake := testutil.NewFakeFFmpeg(t)
	collector := newCollector(fake)
	collector.Runner.Env = append(collector.Runner.Env, "OMF_FAKE_EXIT=1")
	opts := appcaps.Options{
		Installation: testInstallation(fake),
		NoCache:      true,
	}

	// 1. All 15 capability list commands fail -> CollectProfile returns error instead of ok=true zero counts.
	_, err := collector.CollectProfile(t.Context(), opts)
	require.Error(t, err)

	// 2. Batch fingerprint distinguishes CountOnly=true vs CountOnly=false.
	collectorOK := newCollector(fake)
	specs, err := appcaps.ParseBatchListSpecs("encoders")
	require.NoError(t, err)
	fullBatch, err := collectorOK.CollectBatch(t.Context(), opts, specs, appcaps.BatchOptions{CountOnly: false})
	require.NoError(t, err)
	countBatch, err := collectorOK.CollectBatch(t.Context(), opts, specs, appcaps.BatchOptions{CountOnly: true})
	require.NoError(t, err)
	assert.NotEqual(t, fullBatch.Fingerprint, countBatch.Fingerprint)
}

func TestV1411HelpCacheSkipsNotFoundDiskWriteAndClonesSlicesUnderConcurrency(t *testing.T) {
	fake := testutil.NewFakeFFmpeg(t)
	collector := newCollector(fake)
	collector.Runner.Env = append(collector.Runner.Env,
		"OMF_FAKE_STDOUT_ENCODERS=Encoders:\n V..... = Video\n ------\n V....D flv FLV1 encoder\n",
		"OMF_FAKE_STDOUT_FORMATS=Formats:\n D.. = Demuxing\n .E. = Muxing\n ---\n DE  flv FLV (Flash Video)\n",
		"OMF_FAKE_STDOUT_HELP_ENCODER_FLV=Encoder flv [FLV1]:\n    General capabilities: threads\nflv encoder AVOptions:\n  -qscale            <int>        E..V....... Quantizer scale\n",
		"OMF_FAKE_STDOUT_HELP_MUXER_FLV=Muxer flv [FLV]:\nflv muxer AVOptions:\n  -flvflags          <flags>      E.......... FLV muxer flags\n",
		"OMF_FAKE_STDOUT_HELP_DEMUXER_FLV=Demuxer flv [FLV]:\nflv demuxer AVOptions:\n  -flv_metadata      <boolean>    .D......... Allocate streams per metadata\n",
		"OMF_FAKE_STDOUT_HELP_ENCODER_NONEXISTENT_V1411_CODEC=Codec 'nonexistent_v1411_codec' is not recognized by FFmpeg.\n",
	)
	cacheDir := t.TempDir()
	opts := appcaps.Options{
		Installation: testInstallation(fake),
		CacheDir:     cacheDir,
	}

	// 1. Missing help topic (Found=false) must NOT pollute disk cache directory.
	miss, err := collector.CollectHelp(t.Context(), opts, "encoder=nonexistent_v1411_codec")
	require.NoError(t, err)
	assert.False(t, miss.Found)
	entries, err := os.ReadDir(cacheDir)
	require.NoError(t, err)
	assert.Empty(t, entries, "Found=false help lookup must not write cache files to disk")

	// 2. Prime L1+L2 cache for encoder=flv and hammer concurrent multi-scope merges + reads.
	prime, err := collector.CollectHelp(t.Context(), opts, "encoder=flv")
	require.NoError(t, err)
	require.True(t, prime.Found)
	origCapsLen := len(prime.Capabilities)

	var wg sync.WaitGroup
	for range 24 {
		wg.Go(func() {
			all, aerr := collector.CollectCommonArg(t.Context(), opts, "", "flv")
			assert.NoError(t, aerr)
			assert.True(t, all.Found)

			single, serr := collector.CollectHelp(t.Context(), opts, "encoder=flv")
			assert.NoError(t, serr)
			assert.True(t, single.CacheHit)
			assert.Len(t, single.Capabilities, origCapsLen, "L1 cached Capabilities slice must never be mutated by caller")
		})
	}
	wg.Wait()
}
