package cli_test

import (
	"encoding/json"
	"testing"

	"github.com/stretchr/testify/require"

	appcli "github.com/FroyoCatqwq/OneMoreFFmpeg/internal/cli"
	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/core/contracts"
	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/core/model"
	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/testutil"
)

const (
	cliTestHelpLong = `ffmpeg version N-test Copyright (c) 2000-2026
Per-stream options:
-c[:<stream_spec>] <codec>  select encoder/decoder ('copy' to copy stream without reencoding)
Advanced per-stream options:
-codec[:<stream_spec>] <codec>  alias for -c (select encoder/decoder)
Video options:
-vf <filter_graph>  alias for -filter:v (apply filters to video streams)
-b <bitrate>        video bitrate (please use -b:v)
Audio options:
-ac[:<stream_spec>] <channels>  set number of audio channels
`

	cliTestHelpFull = cliTestHelpLong + `
AVCodecContext AVOptions:
  -b                 <int64>      E..VA...... set bitrate (in bits/s) (from 0 to I64_MAX) (default 200000)
  -bufsize           <int>        E..VA...... set ratecontrol buffer size (in bits) (from INT_MIN to INT_MAX) (default 0)
AVFormatContext AVOptions:
  -probesize         <int64>      .D......... set probing size (from 32 to I64_MAX) (default 5000000)
`
)

func TestCapabilitiesCommonArgsCLIAndHelpTopic(t *testing.T) {
	fake := testutil.NewFakeFFmpeg(t)
	setCapabilityEnv(t, fake)
	t.Setenv("OMF_FAKE_STDOUT_HELP_LONG", cliTestHelpLong)
	t.Setenv("OMF_FAKE_STDOUT_HELP_FULL", cliTestHelpFull)

	// 1. Direct leading `-bufsize` without `--`, human output.
	optsBuf, outBuf, errBuf := testOptions("capabilities", "common-args", "-bufsize", "--dir", fake.Dir, "--no-cache")
	require.Equal(t, 0, appcli.Run(t.Context(), optsBuf), errBuf.String())
	require.Contains(t, outBuf.String(), "[AVCodecContext AVOptions]")
	require.Contains(t, outBuf.String(), "-bufsize")
	require.Contains(t, outBuf.String(), "https://ffmpeg.org/ffmpeg-codecs.html#Codec-Options")

	// 2. Stream-specifier `-c:v` in JSON validates against frozen capability-help/v1 contract.
	optsCV, outCV, errCV := testOptions("capabilities", "common-args", "-c:v", "--dir", fake.Dir, "--no-cache", "--output-format", "json", "--detail", "full")
	require.Equal(t, 0, appcli.Run(t.Context(), optsCV), errCV.String())
	var cvRes struct {
		OK      bool                     `json:"ok"`
		Command string                   `json:"command"`
		Data    model.CapabilityHelpData `json:"data"`
	}
	require.NoError(t, json.Unmarshal(outCV.Bytes(), &cvRes))
	require.True(t, cvRes.OK)
	require.Equal(t, "capabilities", cvRes.Command)
	require.NoError(t, contracts.ValidateCommandData("capabilities", cvRes.Data))
	require.Equal(t, "-c:v", cvRes.Data.Query)
	require.Equal(t, "-c", cvRes.Data.NormalizedArg)
	require.Equal(t, "v", cvRes.Data.StreamSpecifier)
	require.Equal(t, "video streams", cvRes.Data.StreamTarget)
	require.Contains(t, cvRes.Data.Aliases, "-vcodec")
	require.True(t, cvRes.Data.Found)

	// 3. `-c` after `common-args` queries FFmpeg's -c option instead of being eaten as --config.
	optsC, outC, errC := testOptions("capabilities", "common-args", "-c", "--dir", fake.Dir, "--no-cache", "--output-format", "json", "--detail", "full")
	require.Equal(t, 0, appcli.Run(t.Context(), optsC), errC.String())
	var cRes struct {
		Data model.CapabilityHelpData `json:"data"`
	}
	require.NoError(t, json.Unmarshal(outC.Bytes(), &cRes))
	require.Equal(t, "-c", cRes.Data.Query)
	require.True(t, cRes.Data.Found)

	// 4. `common-args -crf --help-topic encoder=libx264` scopes query to libx264.
	optsScoped, outScoped, errScoped := testOptions("capabilities", "common-args", "-crf", "--help-topic", "encoder=libx264", "--dir", fake.Dir, "--no-cache", "--output-format", "json", "--detail", "full")
	require.Equal(t, 0, appcli.Run(t.Context(), optsScoped), errScoped.String())
	var scopedRes struct {
		Data model.CapabilityHelpData `json:"data"`
	}
	require.NoError(t, json.Unmarshal(outScoped.Bytes(), &scopedRes))
	require.True(t, scopedRes.Data.Found)
	require.Equal(t, "https://ffmpeg.org/ffmpeg-codecs.html#libx264", scopedRes.Data.DocsURL)
	require.Len(t, scopedRes.Data.Options, 1)

	// 5. Root `--help-topic common-args=-bufsize` works and preserves capability-help/v1 contract.
	optsTopic, outTopic, errTopic := testOptions("capabilities", "--help-topic", "common-args=-bufsize", "--dir", fake.Dir, "--no-cache", "--output-format", "json", "--detail", "full")
	require.Equal(t, 0, appcli.Run(t.Context(), optsTopic), errTopic.String())
	var topicRes struct {
		Data model.CapabilityHelpData `json:"data"`
	}
	require.NoError(t, json.Unmarshal(outTopic.Bytes(), &topicRes))
	require.NoError(t, contracts.ValidateCommandData("capabilities", topicRes.Data))
	require.Equal(t, "common-args=-bufsize", topicRes.Data.Topic)
	require.True(t, topicRes.Data.Found)

	// 6. Bracket multi-arg `[-bufsize|-probesize]` works via `common-args` and `--help-topic`.
	optsMulti, outMulti, errMulti := testOptions("capabilities", "common-args", "[-bufsize|-probesize]", "--dir", fake.Dir, "--no-cache", "--output-format", "json", "--detail", "full")
	require.Equal(t, 0, appcli.Run(t.Context(), optsMulti), errMulti.String())
	var multiRes struct {
		Data model.CapabilityHelpData `json:"data"`
	}
	require.NoError(t, json.Unmarshal(outMulti.Bytes(), &multiRes))
	require.NoError(t, contracts.ValidateCommandData("capabilities", multiRes.Data))
	require.Equal(t, "common-args=[-bufsize|-probesize]", multiRes.Data.Topic)
	require.Equal(t, "[-bufsize|-probesize]", multiRes.Data.Query)
	require.Equal(t, []string{"-bufsize", "-probesize"}, multiRes.Data.Queries)
	require.True(t, multiRes.Data.Found)
	require.Len(t, multiRes.Data.Options, 2)

	// 7. `update --help` surfaces changelog and releases links for guidance.
	optsUpdHelp, outUpdHelp, errUpdHelp := testOptions("update", "--help")
	require.Equal(t, 0, appcli.Run(t.Context(), optsUpdHelp), errUpdHelp.String())
	require.Contains(t, outUpdHelp.String(), "CHANGELOG.md")
	require.Contains(t, outUpdHelp.String(), "https://github.com/FroyoCatqwq/OneMoreFFmpeg/releases")
}

func TestCapabilitiesCommonArgsValidationErrors(t *testing.T) {
	fake := testutil.NewFakeFFmpeg(t)
	setCapabilityEnv(t, fake)

	cases := []struct {
		name     string
		args     []string
		wantCode string
		wantText string
	}{
		{
			name:     "missing argument prompts for -arg",
			args:     []string{"capabilities", "common-args", "--dir", fake.Dir, "--output-format", "json", "--detail", "full"},
			wantCode: "OMF-E7001",
			wantText: "-bufsize",
		},
		{
			name:     "missing leading dash is rejected",
			args:     []string{"capabilities", "common-args", "bufsize", "--dir", fake.Dir, "--output-format", "json", "--detail", "full"},
			wantCode: "OMF-E7001",
			wantText: "start with '-'",
		},
		{
			name:     "multiple arguments are rejected",
			args:     []string{"capabilities", "common-args", "-vf", "yadif", "--dir", fake.Dir, "--output-format", "json", "--detail", "full"},
			wantCode: "OMF-E7001",
			wantText: "common-args expects one expression",
		},
		{
			name:     "embedded spaces in one argument are rejected",
			args:     []string{"capabilities", "common-args", "-vf yadif", "--dir", fake.Dir, "--output-format", "json", "--detail", "full"},
			wantCode: "OMF-E7001",
			wantText: "single FFmpeg argument",
		},
		{
			name:     "bare --help-topic common-args prompts for =-arg",
			args:     []string{"capabilities", "--help-topic", "common-args", "--dir", fake.Dir, "--output-format", "json", "--detail", "full"},
			wantCode: "OMF-E2005",
			wantText: "common-args=-bufsize",
		},
		{
			name:     "empty bracket list is rejected",
			args:     []string{"capabilities", "common-args", "[]", "--dir", fake.Dir, "--output-format", "json", "--detail", "full"},
			wantCode: "OMF-E7001",
			wantText: "[-args1|-args2]",
		},
		{
			name:     "bracket list containing -vf yadif is rejected",
			args:     []string{"capabilities", "common-args", "[-vf yadif|-crf]", "--dir", fake.Dir, "--output-format", "json", "--detail", "full"},
			wantCode: "OMF-E7001",
			wantText: "single FFmpeg argument",
		},
		{
			name:     "bracket list entry missing dash is rejected",
			args:     []string{"capabilities", "common-args", "[bufsize|-crf]", "--dir", fake.Dir, "--output-format", "json", "--detail", "full"},
			wantCode: "OMF-E7001",
			wantText: "start with '-'",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			opts, stdout, _ := testOptions(tc.args...)
			code := appcli.Run(t.Context(), opts)
			require.Equal(t, 2, code, stdout.String())
			errEnv := parseV2Error(t, stdout.Bytes())
			require.False(t, errEnv.OK)
			require.Equal(t, tc.wantCode, errEnv.Error.Code)
			require.Contains(t, errEnv.Error.Message, tc.wantText)
		})
	}
}
