package capabilities

import (
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/core/contracts"
	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/core/model"
	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/testutil"
)

const sampleAFormatHelp = `Filter aformat
  Convert the input audio to one of the specified formats.
    Inputs:
       #0: default (audio)
    Outputs:
       #0: default (audio)
aformat AVOptions:
  sample_fmts       [<sample_fmt>]..F.A...... A '|'-separated list of sample formats.
  f                 [<sample_fmt>]..F.A...... A '|'-separated list of sample formats.
  sample_rates      [<int>     ]..F.A...... A '|'-separated list of sample rates.
  r                 [<int>     ]..F.A...... A '|'-separated list of sample rates.
  channel_layouts   [<channel_layout>]..F.A...... A '|'-separated list of channel layouts.
  cl                [<channel_layout>]..F.A...... A '|'-separated list of channel layouts.
`

const sampleABufferSinkHelp = `Filter abuffersink
  Buffer audio frames, and make them available to the end of the filter graph.
abuffersink AVOptions:
  sample_formats    [<sample_fmt>]..F.A...... set a '|'-separated list of supported sample formats
  sample_rates      [<int>     ]..F.A...... set a '|'-separated list of supported sample rates
  channel_layouts   [<channel_layout>]..F.A...... set a '|'-separated list of supported channel layouts
`

const sampleBufferSinkHelp = `Filter buffersink
  Buffer video frames, and make them available to the end of the filter graph.
buffersink AVOptions:
  pixel_formats     [<pix_fmt> ]..FV....... set a '|'-separated list of supported pixel formats
  colorspaces       [<color_space>]..FV....... set a '|'-separated list of supported color spaces
  colorranges       [<color_range>]..FV....... set a '|'-separated list of supported color ranges
  alphamodes        [<alpha_mode>]..FV....... set a '|'-separated list of supported alpha modes
     unspecified     0            ..FV....... Unspecified
     straight        1            ..FV....... Straight alpha
     premultiplied   2            ..FV....... Premultiplied alpha
`

const sampleAVCodecContextArrayHelp = `AVCodecContext AVOptions:
  -b                 <int64>      E..VA...... set bitrate (in bits/s) (from 0 to I64_MAX) (default 200000)
  -flags                          E..VA...... set codec flags
     unaligned                    .D.V....... allow decoders to produce unaligned output
  -view_ids_available [<int>     ].D.V....... View IDs available for decoding
     primary         0            .D.V....... Primary view
  -view_pos_available [<int>     ].D.V....... View positions available for decoding
  -malformed_open    [<int>       .D.V....... Unbalanced opening bracket must not match
  -malformed_close   <int>]       .D.V....... Unbalanced closing bracket must not match
`

func TestParseHelpTopicFFmpeg8ArrayAVOptions(t *testing.T) {
	t.Parallel()

	t.Run("aformat", func(t *testing.T) {
		t.Parallel()
		_, _, opts := parseHelpTopic(sampleAFormatHelp)
		require.Len(t, opts, 6)

		gotTypes := make(map[string]string, len(opts))
		for _, opt := range opts {
			gotTypes[opt.Name] = opt.Type
			require.Equal(t, "aformat AVOptions", opt.Section)
			require.NotEmpty(t, opt.Flags)
		}
		require.Equal(t, map[string]string{
			"sample_fmts":     "[<sample_fmt>]",
			"f":               "[<sample_fmt>]",
			"sample_rates":    "[<int>]",
			"r":               "[<int>]",
			"channel_layouts": "[<channel_layout>]",
			"cl":              "[<channel_layout>]",
		}, gotTypes)
	})

	t.Run("abuffersink", func(t *testing.T) {
		t.Parallel()
		_, _, opts := parseHelpTopic(sampleABufferSinkHelp)
		require.Len(t, opts, 3)
		require.Equal(t, "sample_formats", opts[0].Name)
		require.Equal(t, "[<sample_fmt>]", opts[0].Type)
		require.Equal(t, "sample_rates", opts[1].Name)
		require.Equal(t, "[<int>]", opts[1].Type)
		require.Equal(t, "channel_layouts", opts[2].Name)
		require.Equal(t, "[<channel_layout>]", opts[2].Type)
	})

	t.Run("buffersink_and_enum_subvalues", func(t *testing.T) {
		t.Parallel()
		_, _, opts := parseHelpTopic(sampleBufferSinkHelp)
		require.Len(t, opts, 4)

		require.Equal(t, "pixel_formats", opts[0].Name)
		require.Equal(t, "[<pix_fmt>]", opts[0].Type)
		require.Equal(t, "colorspaces", opts[1].Name)
		require.Equal(t, "[<color_space>]", opts[1].Type)
		require.Equal(t, "colorranges", opts[2].Name)
		require.Equal(t, "[<color_range>]", opts[2].Type)
		require.Equal(t, "alphamodes", opts[3].Name)
		require.Equal(t, "[<alpha_mode>]", opts[3].Type)
		require.Len(t, opts[3].Values, 3)
		require.Equal(t, "unspecified", opts[3].Values[0].Name)
		require.Equal(t, "0", opts[3].Values[0].Value)
		require.Equal(t, "premultiplied", opts[3].Values[2].Name)
	})

	t.Run("avcodec_context_dashed_array_and_reject_unbalanced", func(t *testing.T) {
		t.Parallel()
		_, _, opts := parseHelpTopic(sampleAVCodecContextArrayHelp)
		require.Len(t, opts, 4, "unbalanced bracket lines must not match as AVOptions")

		require.Equal(t, "-b", opts[0].Name)
		require.Equal(t, "<int64>", opts[0].Type)
		require.Equal(t, "-flags", opts[1].Name)
		require.Equal(t, "", opts[1].Type)
		require.Len(t, opts[1].Values, 1)
		require.Equal(t, "unaligned", opts[1].Values[0].Name)

		require.Equal(t, "-view_ids_available", opts[2].Name)
		require.Equal(t, "[<int>]", opts[2].Type)
		require.Len(t, opts[2].Values, 1)
		require.Equal(t, "primary", opts[2].Values[0].Name)

		require.Equal(t, "-view_pos_available", opts[3].Name)
		require.Equal(t, "[<int>]", opts[3].Type)
	})
}

func TestArrayAVOptionInspectAndCheckArgsNoFalsePositive(t *testing.T) {
	t.Parallel()

	fake := testutil.NewFakeFFmpeg(t)
	inst := model.Installation{
		ID:      "inst-array-avopt",
		RootDir: fake.Dir,
		FFmpeg:  fake.FFmpegPath,
		FFprobe: fake.FFprobePath,
		FFplay:  fake.FFplayPath,
		Status:  "healthy",
	}

	collector := New()
	collector.Runner.Env = append(fake.CapabilityEnv(),
		"OMF_FAKE_ASSERT_HIDE_BANNER=1",
		"OMF_FAKE_STDOUT_FILTERS=Filters:\n  T.. = Timeline support\n  .S. = Slice threading\n  ..C = Command support\n  A = Audio input/output\n  V = Video input/output\n  N = Dynamic number and/or type of input/output\n  | = Source or sink filter\n ..C aformat           A->A       Convert the input audio to one of the specified formats.\n",
		"OMF_FAKE_STDOUT_ENCODERS=Encoders:\n V..... = Video\n A..... = Audio\n ------\n A....D aac AAC encoder\n",
		"OMF_FAKE_STDOUT_HELP_FILTER_AFORMAT="+sampleAFormatHelp,
		"OMF_FAKE_STDOUT_HELP_FILTER_ABUFFERSINK="+sampleABufferSinkHelp,
		"OMF_FAKE_STDOUT_HELP_FILTER_BUFFERSINK="+sampleBufferSinkHelp,
		"OMF_FAKE_STDOUT_HELP_FULL=Global options (affect whole program):\n-y                  overwrite output files\nAudio options:\n-af filter_graph    set audio filters\n-c[:stream_specifier] codec  select encoder/decoder\n",
	)
	opts := Options{
		Installation: inst,
		NoCache:      true,
	}

	inspectRes, err := collector.InspectExpression(t.Context(), opts, []string{
		"-af", "aformat=channel_layouts=7.1|5.1|5.0|quad|3.0|stereo|mono",
	})
	require.NoError(t, err)
	require.True(t, inspectRes.Found, "aformat=channel_layouts=... must resolve without warnings: %+v", inspectRes.Warnings)
	require.Empty(t, inspectRes.Warnings)
	require.Len(t, inspectRes.Items, 1)
	require.Len(t, inspectRes.Items[0].Filters, 1)
	require.True(t, inspectRes.Items[0].Filters[0].Found)
	require.Len(t, inspectRes.Items[0].Filters[0].Params, 1)
	require.True(t, inspectRes.Items[0].Filters[0].Params[0].Matched)
	require.NoError(t, contracts.ValidateCommandData("capabilities", inspectRes.StripRaw()))

	checkRes, err := collector.CheckArgs(t.Context(), opts, []string{
		`ffmpeg -i in.mkv -af "aformat=channel_layouts=7.1|5.1|5.0|quad|3.0|stereo|mono" -c:a aac out.mkv`,
	}, CheckArgsOptions{StaticOnly: true})
	require.NoError(t, err)
	require.Len(t, checkRes.Results, 1)
	require.True(t, checkRes.Results[0].Valid, "check-args must not emit false invalid_filter_option: %+v", checkRes.Results[0].Diagnostics)
	for _, d := range checkRes.Results[0].Diagnostics {
		require.NotEqual(t, "invalid_filter_option", d.Code)
	}
}

func TestCommandSpecVerBumpedForArrayAVOptionCacheInvalidation(t *testing.T) {
	t.Parallel()
	require.Equal(t, "capability-commands-v10", commandSpecVer)
}
