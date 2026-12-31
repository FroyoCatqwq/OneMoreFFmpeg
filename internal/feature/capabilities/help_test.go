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
	require.Equal(t, 1, filtered.TotalEntries)
	require.Equal(t, 2, filtered.UnfilteredTotal)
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

func TestCollectHelpFormatsOverviewAndNamedFormat(t *testing.T) {
	fake := testutil.NewFakeFFmpeg(t)
	collector := newCollector(fake)
	fullOut := `Per-file options:
  -f fmt              force container format

AVFormatContext AVOptions:
  -probesize         <int64>      .D......... set probing size (from 32 to I64_MAX) (default 5000000)
  -fflags            <flags>      ED......... (default autobsf)
     flush_packets                E.......... reduce latency

AVCodecContext AVOptions:
  -b                 <int64>      E..VA...... set bitrate
`
	muxMP4 := `Muxer mp4 [MP4 (MPEG-4 Part 14)]:
    Common extensions: mp4.
    Default video codec: h264.
mov/mp4 muxer AVOptions:
  -brand             <string>     E.......... Override major brand
`
	demuxMP4 := `Demuxer mov,mp4,m4a [QuickTime / MOV]:
    Common extensions: mov,mp4.
mov,mp4 AVOptions:
  -ignore_editlist   <boolean>    .D.V....... Ignore the edit list atom (default false)
`
	missingMux := "Unknown format 'onlydemux'.\n"
	onlyDemux := `Demuxer onlydemux [Test Demuxer]:
onlydemux AVOptions:
  -foo               <int>        .D......... test option
`
	collector.Runner.Env = append(fake.CapabilityEnv(),
		"OMF_FAKE_ASSERT_HIDE_BANNER=1",
		"OMF_FAKE_STDOUT_HELP_FULL="+fullOut,
		"OMF_FAKE_STDOUT_HELP_MUXER_MP4="+muxMP4,
		"OMF_FAKE_STDOUT_HELP_DEMUXER_MP4="+demuxMP4,
		"OMF_FAKE_STDOUT_HELP_MUXER_ONLYDEMUX="+missingMux,
		"OMF_FAKE_STDOUT_HELP_DEMUXER_ONLYDEMUX="+onlyDemux,
		"OMF_FAKE_STDOUT_HELP_MUXER_NOPE=Unknown format 'nope'.\n",
		"OMF_FAKE_STDOUT_HELP_DEMUXER_NOPE=Unknown format 'nope'.\n",
	)
	cacheDir := t.TempDir()
	opts := appcaps.Options{Installation: testInstallation(fake), CacheDir: cacheDir}

	// 1) Topic normalization & docs URLs.
	require.Equal(t, "formats", appcaps.NormalizeHelpTopic("format"))
	require.Equal(t, "formats", appcaps.NormalizeHelpTopic("FORMATS"))
	require.Equal(t, "format=mp4", appcaps.NormalizeHelpTopic("formats=mp4"))
	require.NoError(t, appcaps.ValidateHelpTopic("formats"))
	require.NoError(t, appcaps.ValidateHelpTopic("format=mp4"))
	require.NoError(t, appcaps.ValidateHelpTopic("formats=mp4"))
	require.Equal(t, "https://ffmpeg.org/ffmpeg-formats.html#Format-Options", appcaps.DocsURLForTopic("formats"))
	require.Equal(t, "https://ffmpeg.org/ffmpeg-formats.html#mp4", appcaps.DocsURLForTopic("format=mp4"))
	require.Equal(t, "https://ffmpeg.org/ffmpeg-formats.html#mp4", appcaps.DocsURLForTopic("formats=mp4"))

	// 2) `formats` overview extracts only AVFormatContext AVOptions + clean raw section.
	overview, err := collector.CollectHelp(t.Context(), opts, "formats")
	require.NoError(t, err)
	require.Equal(t, "formats", overview.Topic)
	require.True(t, overview.Found)
	require.Equal(t, "https://ffmpeg.org/ffmpeg-formats.html#Format-Options", overview.DocsURL)
	require.Len(t, overview.Options, 2)
	require.Equal(t, "-probesize", overview.Options[0].Name)
	require.Equal(t, "-fflags", overview.Options[1].Name)
	require.Len(t, overview.Options[1].Values, 1)
	require.Contains(t, overview.Raw, "AVFormatContext AVOptions:")
	require.NotContains(t, overview.Raw, "AVCodecContext AVOptions:")

	// 3) `format=mp4` / `formats=mp4` merges muxer=mp4 + demuxer=mp4.
	mp4, err := collector.CollectHelp(t.Context(), opts, "formats=mp4")
	require.NoError(t, err)
	require.Equal(t, "format=mp4", mp4.Topic)
	require.True(t, mp4.Found)
	require.Equal(t, "https://ffmpeg.org/ffmpeg-formats.html#mp4", mp4.DocsURL)
	require.Contains(t, mp4.Summary, "Muxer mp4")
	require.Contains(t, mp4.Summary, "Demuxer mov,mp4,m4a")
	require.Contains(t, mp4.Command, "-hide_banner -h muxer=mp4")
	require.Contains(t, mp4.Command, "-hide_banner -h demuxer=mp4")
	require.Len(t, mp4.Options, 2)
	require.Equal(t, "-brand", mp4.Options[0].Name)
	require.Equal(t, "-ignore_editlist", mp4.Options[1].Name)
	require.NotEmpty(t, mp4.Capabilities)
	require.Contains(t, mp4.Capabilities[0], "[muxer]")

	// Cache hit on second call.
	mp4Cached, err := collector.CollectHelp(t.Context(), opts, "format=mp4")
	require.NoError(t, err)
	require.True(t, mp4Cached.CacheHit)

	// 4) Format that exists only as demuxer still succeeds with found=true.
	onlyD, err := collector.CollectHelp(t.Context(), opts, "format=onlydemux")
	require.NoError(t, err)
	require.True(t, onlyD.Found)
	require.Contains(t, onlyD.Summary, "Demuxer onlydemux")
	require.Len(t, onlyD.Options, 1)
	require.Equal(t, "-foo", onlyD.Options[0].Name)

	// 5) Missing format on both sides returns found=false cleanly.
	nope, err := collector.CollectHelp(t.Context(), opts, "format=nope")
	require.NoError(t, err)
	require.False(t, nope.Found)
	require.Empty(t, nope.Options)
}
