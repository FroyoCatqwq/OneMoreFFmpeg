package capabilities_test

import (
	"testing"

	apperrors "github.com/FroyoCatqwq/OneMoreFFmpeg/internal/core/errors"
	appcaps "github.com/FroyoCatqwq/OneMoreFFmpeg/internal/feature/capabilities"
	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/testutil"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestV148CommonArgsBareScopeDisambiguationAndDualNamespaceMerge(t *testing.T) {
	fake := testutil.NewFakeFFmpeg(t)
	collector := newCollector(fake)
	collector.Runner.Env = append(collector.Runner.Env,
		"OMF_FAKE_STDOUT_ENCODERS=Encoders:\n V..... = Video\n ------\n V....D libx264 H.264 encoder\n V....D flv FLV1 encoder\n V....D h264_nvenc NVIDIA NVENC H.264\n",
		"OMF_FAKE_STDOUT_FORMATS=Formats:\n D.. = Demuxing\n .E. = Muxing\n ---\n DE  flv FLV (Flash Video)\n DE  mp4 MP4\n",
		"OMF_FAKE_STDOUT_BSFS=Bitstream filters:\nh264_metadata\n",
		"OMF_FAKE_STDOUT_HELP_ENCODER_LIBX264=Encoder libx264 [libx264 H.264]:\nlibx264 AVOptions:\n  -crf               <float>      E..V.....T. Constant rate factor\n  -preset            <string>     E..V....... Encoding preset\n",
		"OMF_FAKE_STDOUT_HELP_ENCODER_FLV=Encoder flv [FLV1]:\nflv encoder AVOptions:\n  -qscale            <int>        E..V....... Quantizer scale\n",
		"OMF_FAKE_STDOUT_HELP_MUXER_FLV=Muxer flv [FLV]:\nflv muxer AVOptions:\n  -flvflags          <flags>      E.......... FLV muxer flags\n",
		"OMF_FAKE_STDOUT_HELP_DEMUXER_FLV=Demuxer flv [FLV]:\nflv demuxer AVOptions:\n  -flv_metadata      <boolean>    .D......... Allocate streams per metadata\n",
		"OMF_FAKE_STDOUT_HELP_BSF_H264_METADATA=Bit stream filter h264_metadata\nh264_metadata AVOptions:\n  -aud               <int>        ...V......B Insert or remove AUD\n",
	)
	opts := appcaps.Options{
		Installation: testInstallation(fake),
		NoCache:      true,
	}

	// 1. Bare component resolution order & dual-namespace discovery.
	scopesX264, err := collector.ResolveScopeTopics(t.Context(), opts, "libx264")
	require.NoError(t, err)
	assert.Equal(t, []string{"encoder=libx264"}, scopesX264)

	scopesFLV, err := collector.ResolveScopeTopics(t.Context(), opts, "flv")
	require.NoError(t, err)
	assert.Equal(t, []string{"encoder=flv", "format=flv"}, scopesFLV)

	scopesBSF, err := collector.ResolveScopeTopics(t.Context(), opts, "h264_metadata")
	require.NoError(t, err)
	assert.Equal(t, []string{"bsf=h264_metadata"}, scopesBSF)

	_, err = collector.ResolveScopeTopics(t.Context(), opts, "does_not_exist_xyz")
	require.Error(t, err)
	typed, ok := apperrors.As(err)
	require.True(t, ok)
	assert.Equal(t, apperrors.E2005, typed.Code)

	// 2. Bare option + bare scope ("crf" in "libx264") populates structured ScopeTopic & MatchedScopes.
	crfHelp, err := collector.CollectCommonArg(t.Context(), opts, "crf", "libx264")
	require.NoError(t, err)
	assert.True(t, crfHelp.Found)
	assert.Equal(t, "encoder=libx264", crfHelp.ScopeTopic)
	assert.Equal(t, []string{"encoder=libx264"}, crfHelp.MatchedScopes)
	require.Len(t, crfHelp.Options, 1)
	assert.Equal(t, "-crf", crfHelp.Options[0].Name)

	// 3. Dual-namespace bare scope ("flv"): "-flvflags" resolves directly to format=flv without leaking global noise.
	flvFlagHelp, err := collector.CollectCommonArg(t.Context(), opts, "-flvflags", "flv")
	require.NoError(t, err)
	assert.True(t, flvFlagHelp.Found)
	assert.Equal(t, "format=flv", flvFlagHelp.ScopeTopic)
	assert.Equal(t, []string{"format=flv"}, flvFlagHelp.MatchedScopes)
	require.Len(t, flvFlagHelp.Options, 1)
	assert.Equal(t, "-flvflags", flvFlagHelp.Options[0].Name)

	// 4. Empty arg + dual-namespace bare scope ("flv") merges options across encoder=flv and format=flv.
	flvAllHelp, err := collector.CollectCommonArg(t.Context(), opts, "", "flv")
	require.NoError(t, err)
	assert.True(t, flvAllHelp.Found)
	assert.Equal(t, []string{"encoder=flv", "format=flv"}, flvAllHelp.MatchedScopes)
	assert.GreaterOrEqual(t, len(flvAllHelp.Options), 3)

	// 5. Bare option in bsf scope ("aud" in "h264_metadata").
	audHelp, err := collector.CollectCommonArg(t.Context(), opts, "aud", "h264_metadata")
	require.NoError(t, err)
	assert.True(t, audHelp.Found)
	assert.Equal(t, "bsf=h264_metadata", audHelp.ScopeTopic)

	// 6. Scoped miss never leaks global `-h full` options.
	missHelp, err := collector.CollectCommonArg(t.Context(), opts, "-probesize", "libx264")
	require.NoError(t, err)
	assert.False(t, missHelp.Found)
	assert.Empty(t, missHelp.Options)
	assert.Equal(t, "encoder=libx264", missHelp.ScopeTopic)
}

func TestV148CollectProfileAndBatchCountOnly(t *testing.T) {
	fake := testutil.NewFakeFFmpeg(t)
	collector := newCollector(fake)
	collector.Runner.Env = append(collector.Runner.Env,
		"OMF_FAKE_STDOUT_ENCODERS=Encoders:\n V..... = Video\n ------\n V....D libx264 H.264 encoder\n V....D h264_nvenc NVIDIA NVENC\n",
		"OMF_FAKE_STDOUT_FILTERS=Filters:\n T.. = Timeline support\n ... scale V->V Scale\n ... scale_cuda V->V CUDA Scale\n",
	)
	cacheDir := t.TempDir()
	opts := appcaps.Options{
		Installation: testInstallation(fake),
		CacheDir:     cacheDir,
	}

	// 1. CollectProfile aggregates all 15 kinds + hardware flags in one call; second call hits cache.
	prof1, err := collector.CollectProfile(t.Context(), opts)
	require.NoError(t, err)
	assert.Equal(t, opts.Installation.ID, prof1.InstallationID)
	assert.NotEmpty(t, prof1.Fingerprint)
	assert.True(t, prof1.Usable)
	assert.Len(t, prof1.Kinds, 15)
	assert.Equal(t, 2, prof1.Counts["encoders"])
	assert.Equal(t, 2, prof1.Counts["filters"])
	assert.True(t, prof1.HasHWEncoders)
	assert.True(t, prof1.HasHWFilters)
	assert.Contains(t, prof1.HWEncoders, "h264_nvenc")
	assert.Contains(t, prof1.HWFilters, "scale_cuda")
	assert.Contains(t, prof1.HWAccels, "cuda")

	prof2, err := collector.CollectProfile(t.Context(), opts)
	require.NoError(t, err)
	assert.True(t, prof2.CacheHit)
	assert.Equal(t, prof1.Counts, prof2.Counts)

	// 2. CollectBatch with CountOnly returns counts/hardware_count and omits entry slices.
	specs, err := appcaps.ParseBatchListSpecs("encoders,filters")
	require.NoError(t, err)
	batch, err := collector.CollectBatch(t.Context(), opts, specs, appcaps.BatchOptions{CountOnly: true})
	require.NoError(t, err)
	require.Equal(t, 2, batch.Total)
	require.Equal(t, 2, batch.Succeeded)
	assert.Equal(t, 2, batch.Items[0].Count)
	assert.Equal(t, 1, batch.Items[0].HardwareCount)
	require.NotNil(t, batch.Items[0].List)
	assert.True(t, batch.Items[0].List.CountOnly)
	assert.Empty(t, batch.Items[0].List.Entries)
	assert.Equal(t, 2, batch.Items[1].Count)
	assert.Equal(t, 1, batch.Items[1].HardwareCount)
	assert.Empty(t, batch.Items[1].List.Entries)
}
