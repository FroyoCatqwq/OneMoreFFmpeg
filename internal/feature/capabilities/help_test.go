package capabilities_test

import (
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/core/model"
	appcaps "github.com/FroyoCatqwq/OneMoreFFmpeg/internal/feature/capabilities"
	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/testutil"
)

func TestCollectHelpRunsOnlyTopicCommandAndCaches(t *testing.T) {
	fake := testutil.NewFakeFFmpeg(t)
	collector := newCollector(fake)
	// Fail all other capability commands to prove CollectHelp only executes -h <topic>.
	collector.Runner.Env = append(fake.CapabilityEnv(),
		"OMF_FAKE_FAIL_ARGS=-decoders,-encoders,-filters,-muxers,-demuxers,-hwaccels")
	cacheDir := t.TempDir()
	opts := appcaps.Options{
		Installation: testInstallation(fake),
		CacheDir:     cacheDir,
	}

	first, err := collector.CollectHelp(t.Context(), opts, "encoder=libx264")
	require.NoError(t, err)
	require.Equal(t, model.CapabilityHelpSchema, first.Schema)
	require.Equal(t, "encoder=libx264", first.Topic)
	require.Equal(t, "-hide_banner -h encoder=libx264", first.Command)
	require.Equal(t, "https://ffmpeg.org/ffmpeg-codecs.html#libx264", first.DocsURL)
	require.True(t, first.Found)
	require.False(t, first.CacheHit)
	require.Contains(t, first.Summary, "Encoder libx264")
	require.Len(t, first.Capabilities, 2)
	require.Len(t, first.Options, 2)
	require.Equal(t, "-preset", first.Options[0].Name)
	require.Equal(t, "<string>", first.Options[0].Type)
	require.Equal(t, "Encoding, Video", first.Options[0].Flags)
	require.NotEmpty(t, first.Raw)

	// Cached hit still works even when -h fails subsequently.
	collector.Runner.Env = append(fake.CapabilityEnv(), "OMF_FAKE_FAIL_ARGS=-h")
	second, err := collector.CollectHelp(t.Context(), opts, "encoder=libx264")
	require.NoError(t, err)
	require.True(t, second.CacheHit)
	require.Equal(t, first.Options, second.Options)
	require.Equal(t, first.Raw, second.Raw)

	// StripRaw drops Raw without mutating cached data.
	stripped := second.StripRaw()
	require.Empty(t, stripped.Raw)
	require.NotEmpty(t, second.Raw)

	// Basic / common alias runs `ffmpeg -h` and parses common CLI options.
	collector.Runner.Env = fake.CapabilityEnv()
	basic, err := collector.CollectHelp(t.Context(), appcaps.Options{Installation: testInstallation(fake), NoCache: true}, "common")
	require.NoError(t, err)
	require.Equal(t, "basic", basic.Topic)
	require.Equal(t, "-hide_banner -h", basic.Command)
	require.Equal(t, "https://ffmpeg.org/ffmpeg-all.html#Options", basic.DocsURL)
	require.True(t, basic.Found)
	require.NotEmpty(t, basic.Options)

	matched := appcaps.FilterHelpOptions(basic, "overwrite")
	require.Equal(t, len(basic.Options), matched.TotalOptions)
	require.Equal(t, "overwrite", matched.Match)
	require.Len(t, matched.Options, 1)
	require.Equal(t, "-y", matched.Options[0].Name)
}

func TestCollectListExtendedKindsAndFiltering(t *testing.T) {
	fake := testutil.NewFakeFFmpeg(t)
	collector := newCollector(fake)
	opts := appcaps.Options{Installation: testInstallation(fake), NoCache: true}

	hw, err := collector.CollectList(t.Context(), opts, "hwaccels")
	require.NoError(t, err)
	require.Len(t, hw.Entries, 2)
	require.Equal(t, "cuda", hw.Entries[0].Name)
	require.Equal(t, "vulkan", hw.Entries[1].Name)

	filtered := appcaps.FilterList(hw, "CUDA", "")
	require.Equal(t, 2, filtered.TotalEntries)
	require.Len(t, filtered.Entries, 1)
	require.Equal(t, "cuda", filtered.Entries[0].Name)

	protos, err := collector.CollectList(t.Context(), opts, "protocols")
	require.NoError(t, err)
	ioProtos := appcaps.FilterList(protos, "", "IO")
	require.Len(t, ioProtos.Entries, 1)
	require.Equal(t, "file", ioProtos.Entries[0].Name)

	bsfs, err := collector.CollectList(t.Context(), opts, "bsfs")
	require.NoError(t, err)
	require.Len(t, bsfs.Entries, 2)

	bc, err := collector.CollectList(t.Context(), opts, "buildconf")
	require.NoError(t, err)
	require.Equal(t, "-buildconf", bc.Command)
	require.NotContains(t, bc.CommandLine, "-hide_banner")
	cudaConf := appcaps.FilterList(bc, "cuda", "")
	require.Len(t, cudaConf.Entries, 1)
	require.Equal(t, "--enable-cuda-nvcc", cudaConf.Entries[0].Name)

	// Formats list runs `ffmpeg -hide_banner -formats` and decodes D/E/d flags.
	collector.Runner.Env = append(fake.CapabilityEnv(), "OMF_FAKE_ASSERT_HIDE_BANNER=1")
	fmts, err := collector.CollectList(t.Context(), opts, "formats")
	require.NoError(t, err)
	require.Equal(t, "-hide_banner -formats", fmts.Command)
	require.Contains(t, fmts.CommandLine, "-hide_banner -formats")
	require.Equal(t, "https://ffmpeg.org/ffmpeg-formats.html", fmts.DocsURL)
	require.Len(t, fmts.Entries, 2)

	// Full capabilities probe passes -hide_banner on every command except -buildconf.
	fullSet, err := collector.Collect(t.Context(), opts)
	require.NoError(t, err)
	require.Contains(t, fullSet.Commands, "-formats")
	require.NotEmpty(t, fullSet.Formats)
	for key, cmd := range fullSet.Commands {
		require.True(t, cmd.OK, key)
		if key == "-buildconf" {
			require.NotContains(t, cmd.CommandLine, "-hide_banner", key)
		} else {
			require.Contains(t, cmd.CommandLine, "-hide_banner", key)
		}
	}
}
