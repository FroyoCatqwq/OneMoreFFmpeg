package capabilities_test

import (
	"testing"

	"github.com/stretchr/testify/require"

	apperrors "github.com/FroyoCatqwq/OneMoreFFmpeg/internal/core/errors"
	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/core/model"
	appcaps "github.com/FroyoCatqwq/OneMoreFFmpeg/internal/feature/capabilities"
	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/testutil"
)

const (
	testHelpLongOutput = `ffmpeg version N-test Copyright (c) 2000-2026
Per-file options (input and output):
-f <fmt>            force container format (auto-detected otherwise)
-ss <time_off>      start transcoding at specified time
Per-stream options:
-c[:<stream_spec>] <codec>  select encoder/decoder ('copy' to copy stream without reencoding)
-filter[:<stream_spec>] <filter_graph>  apply specified filters to audio/video
Advanced per-stream options:
-codec[:<stream_spec>] <codec>  alias for -c (select encoder/decoder)
Video options:
-vf <filter_graph>  alias for -filter:v (apply filters to video streams)
-vcodec <codec>     alias for -c:v (select encoder/decoder for video streams)
-b <bitrate>        video bitrate (please use -b:v)
Audio options:
-ac[:<stream_spec>] <channels>  set number of audio channels
-af <filter_graph>  alias for -filter:a (apply filters to audio streams)
`

	testHelpFullOutput = testHelpLongOutput + `
AVCodecContext AVOptions:
  -b                 <int64>      E..VA...... set bitrate (in bits/s) (from 0 to I64_MAX) (default 200000)
  -bufsize           <int>        E..VA...... set ratecontrol buffer size (in bits) (from INT_MIN to INT_MAX) (default 0)
  -g                 <int>        E..V....... set the group of picture (GOP) size (from INT_MIN to INT_MAX) (default 12)
AVFormatContext AVOptions:
  -probesize         <int64>      .D......... set probing size (from 32 to I64_MAX) (default 5000000)
libsvtav1 AVOptions:
  -crf               <int>        E..V....... Constant Rate Factor value (from 0 to 63) (default 0)
libx264 AVOptions:
  -preset            <string>     E..V....... Set the encoding preset (cf. x264 --fullhelp) (default "medium")
  -crf               <float>      E..V.....T. Select the quality for constant quality mode (from -1 to FLT_MAX) (default -1)
bandpass AVOptions:
  b                  <int>        ..F.A...... set the block size (from 0 to 32768) (default 0)
avectorscope AVOptions:
  ac                 <int>        ..FV.....T. set alpha contrast (from 0 to 255) (default 255)
`
)

func TestParseCommonArgQueryValidationAndDecomposition(t *testing.T) {
	invalid := []struct {
		raw  string
		want string
	}{
		{"", "argument is required"},
		{"   ", "argument is required"},
		{"bufsize", "must start with '-'"},
		{"c:v", "must start with '-'"},
		{"-vf yadif", "single FFmpeg argument"},
		{"-", "invalid FFmpeg argument"},
		{"--", "invalid FFmpeg argument"},
		{"-vf=yadif", "invalid FFmpeg argument"},
		{"-c:", "invalid stream specifier"},
	}
	for _, tc := range invalid {
		_, err := appcaps.ParseCommonArgQuery(tc.raw)
		require.Error(t, err, tc.raw)
		typed, ok := apperrors.As(err)
		require.True(t, ok, tc.raw)
		require.Equal(t, apperrors.E7001, typed.Code, tc.raw)
		require.Contains(t, typed.Message, tc.want, tc.raw)
	}

	qCV, err := appcaps.ParseCommonArgQuery("-c:v")
	require.NoError(t, err)
	require.Equal(t, "-c", qCV.BaseFlag)
	require.Equal(t, "v", qCV.StreamSpecifier)
	require.Equal(t, "video streams", qCV.StreamTarget)
	require.Contains(t, qCV.Aliases, "-vcodec")
	require.Contains(t, qCV.Aliases, "-codec:v")

	qBA0, err := appcaps.ParseCommonArgQuery("-b:a:0")
	require.NoError(t, err)
	require.Equal(t, "-b", qBA0.BaseFlag)
	require.Equal(t, "a:0", qBA0.StreamSpecifier)
	require.Equal(t, "audio streams, stream index #0", qBA0.StreamTarget)
	require.Contains(t, qBA0.Aliases, "-ab")
}

func TestParseCommonArgQueriesMultiArg(t *testing.T) {
	multi, err := appcaps.ParseCommonArgQueries("[-bufsize|-crf]")
	require.NoError(t, err)
	require.Len(t, multi, 2)
	require.Equal(t, "-bufsize", multi[0].Flag)
	require.Equal(t, "-crf", multi[1].Flag)

	spacedAndDedup, err := appcaps.ParseCommonArgQueries("[-bufsize | -crf | -bufsize | -c:v]")
	require.NoError(t, err)
	require.Len(t, spacedAndDedup, 3)
	require.Equal(t, "-c:v", spacedAndDedup[2].Flag)

	commaMulti, err := appcaps.ParseCommonArgQueries("[-bufsize,-crf]")
	require.NoError(t, err)
	require.Len(t, commaMulti, 2)
	require.Equal(t, "-bufsize", commaMulti[0].Flag)
	require.Equal(t, "-crf", commaMulti[1].Flag)

	for _, bad := range []string{
		"[]",
		"[-bufsize|",
		"-bufsize|-crf]",
		"[bufsize|-crf]",
		"[-bufsize|]",
		"[|-crf]",
		"[-bufsize,]",
		"[,-crf]",
		"[-vf yadif|-crf]",
		"[[-bufsize]]",
	} {
		_, err := appcaps.ParseCommonArgQueries(bad)
		require.Error(t, err, bad)
		typed, ok := apperrors.As(err)
		require.True(t, ok, bad)
		require.Equal(t, apperrors.E7001, typed.Code, bad)
	}
}

func TestValidateHelpTopicCommonArgs(t *testing.T) {
	require.NoError(t, appcaps.ValidateHelpTopic("common-args=-bufsize"))
	require.NoError(t, appcaps.ValidateHelpTopic("common-args=-crf"))
	require.NoError(t, appcaps.ValidateHelpTopic("common-args=-c:v"))
	require.NoError(t, appcaps.ValidateHelpTopic("common-args=-b:v"))
	require.NoError(t, appcaps.ValidateHelpTopic("common-args=[-bufsize|-crf]"))

	for _, bad := range []string{"common-args", "common-args=", "common-args=bufsize", "common-args=-vf yadif", "common-args=[-vf yadif|-crf]"} {
		err := appcaps.ValidateHelpTopic(bad)
		require.Error(t, err, bad)
		typed, ok := apperrors.As(err)
		require.True(t, ok, bad)
		require.Equal(t, apperrors.E2005, typed.Code, bad)
	}
}

func TestCollectCommonArgResolutionAndFilterExclusion(t *testing.T) {
	fake := testutil.NewFakeFFmpeg(t)
	collector := newCollector(fake)
	collector.Runner.Env = append(fake.CapabilityEnv(),
		"OMF_FAKE_STDOUT_HELP_LONG="+testHelpLongOutput,
		"OMF_FAKE_STDOUT_HELP_FULL="+testHelpFullOutput,
	)
	cacheDir := t.TempDir()
	opts := appcaps.Options{
		Installation: testInstallation(fake),
		CacheDir:     cacheDir,
	}

	// 1. -bufsize misses in -h long, resolves cleanly via -h full AVCodecContext and caches.
	buf1, err := collector.CollectCommonArg(t.Context(), opts, "-bufsize", "")
	require.NoError(t, err)
	require.True(t, buf1.Found)
	require.Equal(t, "common-args=-bufsize", buf1.Topic)
	require.Equal(t, "https://ffmpeg.org/ffmpeg-codecs.html#Codec-Options", buf1.DocsURL)
	require.Len(t, buf1.Options, 1)
	require.Equal(t, "AVCodecContext AVOptions", buf1.Options[0].Section)
	require.Equal(t, "-bufsize", buf1.Options[0].Name)
	require.False(t, buf1.CacheHit)

	collector.Runner.Env = append(fake.CapabilityEnv(), "OMF_FAKE_FAIL_ARGS=-h")
	buf2, err := collector.CollectCommonArg(t.Context(), opts, "-bufsize", "")
	require.NoError(t, err)
	require.True(t, buf2.CacheHit)
	require.Equal(t, buf1.Options, buf2.Options)

	// Restore runner env for remaining no-cache queries.
	collector.Runner.Env = append(fake.CapabilityEnv(),
		"OMF_FAKE_STDOUT_HELP_LONG="+testHelpLongOutput,
		"OMF_FAKE_STDOUT_HELP_FULL="+testHelpFullOutput,
	)
	opts.NoCache = true

	// 2. -crf returns multiple encoder AVOptions grouped cleanly.
	crf, err := collector.CollectCommonArg(t.Context(), opts, "-crf", "")
	require.NoError(t, err)
	require.True(t, crf.Found)
	require.Equal(t, "https://ffmpeg.org/ffmpeg-codecs.html", crf.DocsURL)
	require.Len(t, crf.Options, 2)
	require.Equal(t, "libsvtav1 AVOptions", crf.Options[0].Section)
	require.Equal(t, "libx264 AVOptions", crf.Options[1].Section)

	// 3. -b:v bridges CLI Video options and AVCodecContext while excluding bare filter `b`.
	bv, err := collector.CollectCommonArg(t.Context(), opts, "-b:v", "")
	require.NoError(t, err)
	require.True(t, bv.Found)
	require.Equal(t, "v", bv.StreamSpecifier)
	require.Equal(t, "video streams", bv.StreamTarget)
	require.Equal(t, []string{"-vb"}, bv.Aliases)
	require.Equal(t, "https://ffmpeg.org/ffmpeg-all.html#Video-Options", bv.DocsURL)
	require.Len(t, bv.Options, 2)
	for _, opt := range bv.Options {
		require.NotEqual(t, "bandpass AVOptions", opt.Section)
	}

	// 4. -ac matches Audio options and excludes bare avectorscope `ac`.
	ac, err := collector.CollectCommonArg(t.Context(), opts, "-ac", "")
	require.NoError(t, err)
	require.True(t, ac.Found)
	require.Equal(t, "https://ffmpeg.org/ffmpeg-all.html#Audio-Options", ac.DocsURL)
	require.Len(t, ac.Options, 1)
	require.Equal(t, "-ac[:<stream_spec>]", ac.Options[0].Name)

	// 5. -vf resolves -filter and -vf alias without requiring -h full.
	collector.Runner.Env = append(fake.CapabilityEnv(),
		"OMF_FAKE_STDOUT_HELP_LONG="+testHelpLongOutput,
		"OMF_FAKE_FAIL_ARGS=full",
	)
	vf, err := collector.CollectCommonArg(t.Context(), opts, "-vf", "")
	require.NoError(t, err)
	require.True(t, vf.Found)
	require.Len(t, vf.Options, 2)

	// 6. --help-topic=encoder=libx264 restricts -crf to libx264 only.
	collector.Runner.Env = fake.CapabilityEnv()
	scoped, err := collector.CollectCommonArg(t.Context(), opts, "-crf", "encoder=libx264")
	require.NoError(t, err)
	require.True(t, scoped.Found)
	require.Equal(t, "https://ffmpeg.org/ffmpeg-codecs.html#libx264", scoped.DocsURL)
	require.Equal(t, model.CapabilityHelpSchema, scoped.Schema)
	require.Len(t, scoped.Options, 1)
	require.Equal(t, "-crf", scoped.Options[0].Name)

	// 7. CollectHelp with `common-args=-bufsize` delegates to CollectCommonArg.
	collector.Runner.Env = append(fake.CapabilityEnv(),
		"OMF_FAKE_STDOUT_HELP_LONG="+testHelpLongOutput,
		"OMF_FAKE_STDOUT_HELP_FULL="+testHelpFullOutput,
	)
	viaTopic, err := collector.CollectHelp(t.Context(), opts, "common-args=-bufsize")
	require.NoError(t, err)
	require.True(t, viaTopic.Found)
	require.Equal(t, "-bufsize", viaTopic.Query)

	// 8. Typo suggestion returns Found=false with "Did you mean" hint.
	typo, err := collector.CollectCommonArg(t.Context(), opts, "-bufsiz", "")
	require.NoError(t, err)
	require.False(t, typo.Found)
	require.Empty(t, typo.Options)
	require.Contains(t, stringsJoin(typo.Capabilities), "-bufsize")

	// 9. Bracket multi-arg query `[-bufsize|-crf]` merges matches cleanly.
	multi, err := collector.CollectCommonArg(t.Context(), opts, "[-bufsize|-crf]", "")
	require.NoError(t, err)
	require.True(t, multi.Found)
	require.Equal(t, "common-args=[-bufsize|-crf]", multi.Topic)
	require.Equal(t, "[-bufsize|-crf]", multi.Query)
	require.Equal(t, []string{"-bufsize", "-crf"}, multi.Queries)
	require.Equal(t, "https://ffmpeg.org/ffmpeg-codecs.html", multi.DocsURL)
	require.Len(t, multi.Options, 3)

	// 10. Multi-arg with CLI + stream specifiers + missing fallback still excludes bare filter options.
	multiCLI, err := collector.CollectCommonArg(t.Context(), opts, "[-c:v|-b:v|-ac|-nonexistent_opt]", "")
	require.NoError(t, err)
	require.True(t, multiCLI.Found)
	require.Equal(t, []string{"-c:v", "-b:v", "-ac", "-nonexistent_opt"}, multiCLI.Queries)
	require.Contains(t, stringsJoin(multiCLI.Capabilities), "No exact match: -nonexistent_opt")
	for _, opt := range multiCLI.Options {
		require.NotEqual(t, "bandpass AVOptions", opt.Section)
		require.NotEqual(t, "avectorscope AVOptions", opt.Section)
	}

	// 11. CollectHelp delegates `common-args=[-bufsize|-crf]`.
	multiTopic, err := collector.CollectHelp(t.Context(), opts, "common-args=[-bufsize|-crf]")
	require.NoError(t, err)
	require.True(t, multiTopic.Found)
	require.Equal(t, []string{"-bufsize", "-crf"}, multiTopic.Queries)
}

func stringsJoin(items []string) string {
	out := ""
	for _, s := range items {
		out += s + "\n"
	}
	return out
}
