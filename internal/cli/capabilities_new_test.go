package cli_test

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	appcli "github.com/FroyoCatqwq/OneMoreFFmpeg/internal/cli"
	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/core/contractv2"
	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/core/model"
	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/testutil"
	"github.com/stretchr/testify/require"
)

func TestCapabilitiesHelpTopicOnlyProbesRequestedTopic(t *testing.T) {
	fake := testutil.NewFakeFFmpeg(t)
	setCapabilityEnv(t, fake)
	t.Setenv("ONE_MORE_FFMPEG_DIR", fake.Dir)
	t.Setenv("FFMPEG_DIR", "")
	t.Setenv("PATH", "")

	// Detect first to get the installation ID, matching the reported bug scenario.
	detectOpts, detectOut, _ := testOptions("detect", "--no-path", "--no-common", "--output-format", "json", "--detail", "full")
	require.Equal(t, 0, appcli.Run(t.Context(), detectOpts))
	var detectRes struct {
		Data model.DetectData `json:"data"`
	}
	require.NoError(t, json.Unmarshal(detectOut.Bytes(), &detectRes))
	require.Len(t, detectRes.Data.Installations, 1)
	instID := detectRes.Data.Installations[0].ID

	// Fail full-suite commands to prove --help-topic does not run all probes.
	t.Setenv("OMF_FAKE_FAIL_ARGS", "-decoders,-encoders,-filters,-muxers,-demuxers,-hwaccels")

	opts, stdout, _ := testOptions(
		"capabilities",
		"--installation-id", instID,
		"--help-topic", "encoder=libx264",
		"--no-path", "--no-common", "--no-cache",
		"--output-format", "json", "--detail", "full",
	)
	code := appcli.Run(t.Context(), opts)
	require.Equal(t, 0, code)

	var env map[string]any
	require.NoError(t, json.Unmarshal(stdout.Bytes(), &env))
	data := env["data"].(map[string]any)
	require.Equal(t, model.CapabilityHelpSchema, data["schema"])
	require.Equal(t, "encoder=libx264", data["topic"])
	require.Equal(t, true, data["found"])
	require.NotContains(t, data, "encoders")
	require.NotContains(t, data, "decoders")
	require.NotContains(t, data, "commands")
	require.NotContains(t, data, "raw", "raw must be omitted unless --raw is set")
	options := data["options"].([]any)
	require.Len(t, options, 2)
}

func TestRawFlagControlsRawOutputAcrossCapabilitiesModes(t *testing.T) {
	fake := testutil.NewFakeFFmpeg(t)
	setCapabilityEnv(t, fake)
	cacheDir := t.TempDir()

	// 1. Default JSON omits raw; --raw includes raw (and hits cache cleanly).
	optsNoRaw, outNoRaw, _ := testOptions("capabilities", "encoders", "--dir", fake.Dir, "--cache-dir", cacheDir, "--output-format", "json", "--detail", "full")
	require.Equal(t, 0, appcli.Run(t.Context(), optsNoRaw))
	require.NotContains(t, outNoRaw.String(), `"raw"`)

	optsWithRaw, outWithRaw, _ := testOptions("capabilities", "encoders", "--dir", fake.Dir, "--cache-dir", cacheDir, "--raw", "--output-format", "json", "--detail", "full")
	require.Equal(t, 0, appcli.Run(t.Context(), optsWithRaw))
	require.Contains(t, outWithRaw.String(), `"raw_line"`)

	// 2. Help topic: default omits raw, --raw includes raw.
	optsTopicNoRaw, outTopicNoRaw, _ := testOptions("capabilities", "topic", "encoder=libx264", "--dir", fake.Dir, "--cache-dir", cacheDir, "--output-format", "json", "--detail", "full")
	require.Equal(t, 0, appcli.Run(t.Context(), optsTopicNoRaw))
	require.NotContains(t, outTopicNoRaw.String(), `"raw"`)

	optsTopicRaw, outTopicRaw, _ := testOptions("capabilities", "topic", "encoder=libx264", "--dir", fake.Dir, "--cache-dir", cacheDir, "--raw", "--output-format", "json", "--detail", "full")
	require.Equal(t, 0, appcli.Run(t.Context(), optsTopicRaw))
	require.Contains(t, outTopicRaw.String(), `"raw"`)

	// 3. Human output: default is concise structured text with readable flags + official FFmpeg docs link; --raw prints raw FFmpeg text.
	optsHuman, outHuman, _ := testOptions("capabilities", "topic", "encoder=libx264", "--dir", fake.Dir, "--cache-dir", cacheDir)
	require.Equal(t, 0, appcli.Run(t.Context(), optsHuman))
	require.False(t, json.Valid(outHuman.Bytes()))
	require.Contains(t, outHuman.String(), "help encoder=libx264: found")
	require.Contains(t, outHuman.String(), "https://ffmpeg.org/ffmpeg-codecs.html#libx264")
	require.Contains(t, outHuman.String(), "[Encoding, Video]")
	require.Contains(t, outHuman.String(), "-preset")

	// 4. Encoders list human output uses full readable flags instead of single letters, plus docs link.
	optsEncHuman, outEncHuman, _ := testOptions("capabilities", "encoders", "--dir", fake.Dir, "--no-cache")
	require.Equal(t, 0, appcli.Run(t.Context(), optsEncHuman))
	require.Contains(t, outEncHuman.String(), "https://ffmpeg.org/ffmpeg-codecs.html")
	require.Contains(t, outEncHuman.String(), "[Video,")
	require.NotContains(t, outEncHuman.String(), "V....D")

	optsHumanRaw, outHumanRaw, _ := testOptions("capabilities", "topic", "encoder=libx264", "--dir", fake.Dir, "--cache-dir", cacheDir, "--raw")
	require.Equal(t, 0, appcli.Run(t.Context(), optsHumanRaw))
	require.Contains(t, outHumanRaw.String(), "libx264 AVOptions:")
}

func TestNativeTableRawHumanOutput(t *testing.T) {
	fake := testutil.NewFakeFFmpeg(t)
	setCapabilityEnv(t, fake)
	const fullPixFmts = "ffmpeg version n9.0.2 Copyright (c) 2000-2026\n" +
		"  built with gcc 16.2.0\n" +
		"Pixel formats:\n" +
		"I.... = Supported Input  format for conversion\n" +
		".O... = Supported Output format for conversion\n" +
		"..H.. = Hardware accelerated format\n" +
		"...P. = Paletted format\n" +
		"....B = Bitstream format\n" +
		"FLAGS NAME            NB_COMPONENTS BITS_PER_PIXEL BIT_DEPTHS\n" +
		"-----\n" +
		"IO... yuv420p                3             12      8-8-8\n" +
		"..H.. cuda                   0              0\n"
	t.Setenv("OMF_FAKE_STDOUT_PIX_FMTS", fullPixFmts)

	// 1. Default human output (without --raw) directly prints full native-style table
	//    (legend + column headers + separator + rows) with EXPLAINED readable flags.
	optsDefault, outDefault, _ := testOptions("capabilities", "pix-fmts", "--dir", fake.Dir, "--no-cache")
	require.Equal(t, 0, appcli.Run(t.Context(), optsDefault))
	require.Contains(t, outDefault.String(), "Pixel formats:")
	require.Contains(t, outDefault.String(), "I.... = Supported input format")
	require.Contains(t, outDefault.String(), "NB_COMPONENTS")
	require.Contains(t, outDefault.String(), "BITS_PER_PIXEL")
	require.Contains(t, outDefault.String(), "BIT_DEPTHS")
	require.Contains(t, outDefault.String(), "Supported input format, Supported output format")
	require.Contains(t, outDefault.String(), "Hardware accelerated format")
	require.NotContains(t, outDefault.String(), "IO... yuv420p")

	// Default filtered human output keeps legend/headers/separator and filters rows.
	optsDefaultFiltered, outDefaultFiltered, _ := testOptions("capabilities", "pix-fmts", "--flags", "hardware", "--dir", fake.Dir, "--no-cache")
	require.Equal(t, 0, appcli.Run(t.Context(), optsDefaultFiltered))
	require.Contains(t, outDefaultFiltered.String(), "pixel_formats: 1/2 entries")
	require.Contains(t, outDefaultFiltered.String(), "NB_COMPONENTS")
	require.Contains(t, outDefaultFiltered.String(), "cuda")
	require.NotContains(t, outDefaultFiltered.String(), "yuv420p")

	// 2. Unfiltered --raw prints FFmpeg's original raw table (legend + header + raw codes), stripping leaked banner.
	optsRaw, outRaw, _ := testOptions("capabilities", "pix-fmts", "--dir", fake.Dir, "--no-cache", "--raw")
	require.Equal(t, 0, appcli.Run(t.Context(), optsRaw))
	require.NotContains(t, outRaw.String(), "built with gcc")
	require.Contains(t, outRaw.String(), "FLAGS NAME            NB_COMPONENTS BITS_PER_PIXEL BIT_DEPTHS")
	require.Contains(t, outRaw.String(), "I.... = Supported Input  format for conversion")
	require.Contains(t, outRaw.String(), "IO... yuv420p")
	require.Contains(t, outRaw.String(), "..H.. cuda")

	// 3. Filtered --raw (--match / --flags) keeps original legend + column header but filters raw data rows.
	optsRawFiltered, outRawFiltered, _ := testOptions("capabilities", "pix-fmts", "--match", "cuda", "--dir", fake.Dir, "--no-cache", "--raw")
	require.Equal(t, 0, appcli.Run(t.Context(), optsRawFiltered))
	require.Contains(t, outRawFiltered.String(), "pixel_formats: 1/2 entries")
	require.Contains(t, outRawFiltered.String(), "FLAGS NAME            NB_COMPONENTS BITS_PER_PIXEL BIT_DEPTHS")
	require.Contains(t, outRawFiltered.String(), "..H.. cuda")
	require.NotContains(t, outRawFiltered.String(), "IO... yuv420p")

	// 4. sample-fmts and layouts: default prints explained table (with headers & separator), --raw prints raw table.
	optsSampleDefault, outSampleDefault, _ := testOptions("capabilities", "sample-fmts", "--dir", fake.Dir, "--no-cache")
	require.Equal(t, 0, appcli.Run(t.Context(), optsSampleDefault))
	require.Contains(t, outSampleDefault.String(), "Sample formats:")
	require.Contains(t, outSampleDefault.String(), "DEPTH")
	require.Contains(t, outSampleDefault.String(), "DESCRIPTION")
	require.Contains(t, outSampleDefault.String(), "16-bit signed integer, interleaved")

	optsSampleRaw, outSampleRaw, _ := testOptions("capabilities", "sample-fmts", "--match", "s16", "--dir", fake.Dir, "--no-cache", "--raw")
	require.Equal(t, 0, appcli.Run(t.Context(), optsSampleRaw))
	require.Contains(t, outSampleRaw.String(), "sample_formats: 1/2 entries")
	require.Contains(t, outSampleRaw.String(), "name depth")
	require.Contains(t, outSampleRaw.String(), "s16 16")
	require.NotContains(t, outSampleRaw.String(), "u8 8")

	optsLayoutsDefault, outLayoutsDefault, _ := testOptions("capabilities", "layouts", "--dir", fake.Dir, "--no-cache")
	require.Equal(t, 0, appcli.Run(t.Context(), optsLayoutsDefault))
	require.Contains(t, outLayoutsDefault.String(), "Individual channels:")
	require.Contains(t, outLayoutsDefault.String(), "Standard channel layouts:")
	require.Contains(t, outLayoutsDefault.String(), "DECOMPOSITION")
	require.Contains(t, outLayoutsDefault.String(), "2 ch (front left + front right)")

	optsLayoutsRaw, outLayoutsRaw, _ := testOptions("capabilities", "layouts", "--dir", fake.Dir, "--no-cache", "--raw")
	require.Equal(t, 0, appcli.Run(t.Context(), optsLayoutsRaw))
	require.Contains(t, outLayoutsRaw.String(), "Individual channels:")
	require.Contains(t, outLayoutsRaw.String(), "NAME DESCRIPTION")
	require.Contains(t, outLayoutsRaw.String(), "Standard channel layouts:")
	require.Contains(t, outLayoutsRaw.String(), "NAME DECOMPOSITION")

	optsLayoutsFiltered, outLayoutsFiltered, _ := testOptions("capabilities", "layouts", "--match", "stereo", "--dir", fake.Dir, "--no-cache", "--raw")
	require.Equal(t, 0, appcli.Run(t.Context(), optsLayoutsFiltered))
	require.Contains(t, outLayoutsFiltered.String(), "Standard channel layouts:")
	require.Contains(t, outLayoutsFiltered.String(), "NAME DECOMPOSITION")
	require.Contains(t, outLayoutsFiltered.String(), "stereo FL+FR")
	require.NotContains(t, outLayoutsFiltered.String(), "Individual channels:")

	// 5. JSON v1 contract stays untouched (no raw_stdout field).
	optsJSON, outJSON, _ := testOptions("capabilities", "pix-fmts", "--dir", fake.Dir, "--no-cache", "--output-format", "json", "--detail", "full", "--raw")
	require.Equal(t, 0, appcli.Run(t.Context(), optsJSON))
	require.NotContains(t, outJSON.String(), "raw_stdout")

	// 6. Cache hit renders BOTH explained default table and raw native table cleanly.
	cacheDir := t.TempDir()
	optsCached, outCached, _ := testOptions("capabilities", "layouts", "--dir", fake.Dir, "--cache-dir", cacheDir)
	require.Equal(t, 0, appcli.Run(t.Context(), optsCached))
	require.Contains(t, outCached.String(), "2 ch (front left + front right)")

	t.Setenv("OMF_FAKE_FAIL_ARGS", "-layouts,-pix_fmts")
	optsCachedDefaultAgain, outCachedDefaultAgain, _ := testOptions("capabilities", "layouts", "--dir", fake.Dir, "--cache-dir", cacheDir)
	require.Equal(t, 0, appcli.Run(t.Context(), optsCachedDefaultAgain))
	require.Contains(t, outCachedDefaultAgain.String(), "cache=true")
	require.Contains(t, outCachedDefaultAgain.String(), "Individual channels:")
	require.Contains(t, outCachedDefaultAgain.String(), "2 ch (front left + front right)")

	optsCachedRawAgain, outCachedRawAgain, _ := testOptions("capabilities", "layouts", "--dir", fake.Dir, "--cache-dir", cacheDir, "--raw")
	require.Equal(t, 0, appcli.Run(t.Context(), optsCachedRawAgain))
	require.Contains(t, outCachedRawAgain.String(), "cache=true")
	require.Contains(t, outCachedRawAgain.String(), "NAME DECOMPOSITION")
}

func TestCapabilitiesSubcommandsAndFilters(t *testing.T) {
	fake := testutil.NewFakeFFmpeg(t)
	setCapabilityEnv(t, fake)

	cases := []struct {
		args      []string
		wantKind  string
		wantEntry string
	}{
		{[]string{"capabilities", "hwaccels", "--dir", fake.Dir, "--match", "cuda", "--no-cache", "--output-format", "json", "--detail", "full"}, "hwaccels", "cuda"},
		{[]string{"capabilities", "protocols", "--dir", fake.Dir, "--flags", "IO", "--no-cache", "--output-format", "json", "--detail", "full"}, "protocols", "file"},
		{[]string{"capabilities", "bsfs", "--dir", fake.Dir, "--no-cache", "--output-format", "json", "--detail", "full"}, "bsfs", "h264_mp4toannexb"},
		{[]string{"capabilities", "codecs", "--dir", fake.Dir, "--no-cache", "--output-format", "json", "--detail", "full"}, "codecs", "h264"},
		{[]string{"capabilities", "buildconf", "--dir", fake.Dir, "--match", "cuda", "--no-cache", "--output-format", "json", "--detail", "full"}, "buildconf", "--enable-cuda-nvcc"},
		{[]string{"capabilities", "list", "pix-fmts", "--dir", fake.Dir, "--no-cache", "--output-format", "json", "--detail", "full"}, "pixel_formats", "yuv420p"},
		{[]string{"capabilities", "--ffmpeg", fake.FFmpegPath, "encoders", "--no-cache", "--output-format", "json", "--detail", "full"}, "encoders", "libx264"},
	}

	for _, tc := range cases {
		opts, stdout, _ := testOptions(tc.args...)
		code := appcli.Run(t.Context(), opts)
		require.Equal(t, 0, code, tc.args)

		var env struct {
			OK   bool                          `json:"ok"`
			Data contractv2.CapabilityListView `json:"data"`
		}
		require.NoError(t, json.Unmarshal(stdout.Bytes(), &env), tc.args)
		require.True(t, env.OK)
		require.Equal(t, tc.wantKind, env.Data.Kind)
		require.NotEmpty(t, env.Data.Items)
		found := false
		for _, e := range env.Data.Items {
			require.Empty(t, e.RawLine, "raw must be omitted by default")
			if e.Name == tc.wantEntry {
				found = true
			}
		}
		require.True(t, found, "expected entry %s in %v", tc.wantEntry, tc.args)
	}
}

func TestAutoDiscoverySingleAndMultipleInstallations(t *testing.T) {
	dir1 := filepath.Join(t.TempDir(), "ff1")
	dir2 := filepath.Join(t.TempDir(), "ff2")
	fake1 := testutil.NewFakeFFmpegAt(t, dir1)
	fake2 := testutil.NewFakeFFmpegAt(t, dir2)
	setCapabilityEnv(t, fake1)

	// Single installation auto-discovery: no --installation-id or --dir needed.
	t.Setenv("ONE_MORE_FFMPEG_DIR", fake1.Dir)
	t.Setenv("FFMPEG_DIR", "")
	t.Setenv("PATH", "")

	optsSingle, outSingle, _ := testOptions("capabilities", "hwaccels", "--no-path", "--no-common", "--no-cache")
	require.Equal(t, 0, appcli.Run(t.Context(), optsSingle))
	require.Contains(t, outSingle.String(), "hwaccels: 2 entries")
	require.Contains(t, outSingle.String(), "cuda")

	// Multiple installations discovered via PATH.
	t.Setenv("ONE_MORE_FFMPEG_DIR", "")
	t.Setenv("PATH", fake1.Dir+string(os.PathListSeparator)+fake2.Dir)

	// 1. Non-interactive JSON mode (Agent/CI): returns E7001 with installations list and guidance.
	optsJSON, outJSON, _ := testOptions("capabilities", "hwaccels", "--no-env", "--no-common", "--no-cache", "--output-format", "json", "--detail", "full")
	require.Equal(t, 2, appcli.Run(t.Context(), optsJSON))
	errObj := parseV2Error(t, outJSON.Bytes())
	require.Equal(t, "OMF-E7001", errObj.Error.Code)
	require.Equal(t, "structured_output", errObj.Error.Details["non_interactive_reason"])
	installs, ok := errObj.Error.Details["installations"].([]any)
	require.True(t, ok)
	require.Len(t, installs, 2)
	require.NotEmpty(t, errObj.Error.Details["hint"])
	require.NotEmpty(t, errObj.Error.Details["examples"])

	// 2. Non-interactive human mode (CI): prints candidate list and guidance on stderr without blocking.
	t.Setenv("CI", "true")
	optsCI, outCI, errCI := testOptions("capabilities", "hwaccels", "--no-env", "--no-common", "--no-cache")
	require.Equal(t, 2, appcli.Run(t.Context(), optsCI))
	require.Empty(t, outCI.String())
	require.Contains(t, errCI.String(), "available FFmpeg installations:")
	require.Contains(t, errCI.String(), "hint:")
	require.Contains(t, errCI.String(), "--installation-id")

	// 3. Interactive mode: user picks #2 via stdin and command succeeds.
	t.Setenv("CI", "")
	optsInteractive, outInteractive, errInteractive := testOptions("capabilities", "hwaccels", "--no-env", "--no-common", "--no-cache")
	optsInteractive.Interactive = new(true)
	optsInteractive.Stdin = strings.NewReader("2\n")
	require.Equal(t, 0, appcli.Run(t.Context(), optsInteractive))
	require.Contains(t, errInteractive.String(), "Multiple FFmpeg installations found:")
	require.Contains(t, outInteractive.String(), "hwaccels: 2 entries")

	// 4. Interactive mode cancel ('q') returns OMF-E1011 (exit 130).
	optsCancel, _, _ := testOptions("capabilities", "hwaccels", "--no-env", "--no-common", "--no-cache")
	optsCancel.Interactive = new(true)
	optsCancel.Stdin = strings.NewReader("q\n")
	require.Equal(t, 130, appcli.Run(t.Context(), optsCancel))
}
