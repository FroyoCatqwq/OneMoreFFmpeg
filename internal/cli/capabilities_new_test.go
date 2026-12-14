package cli_test

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"

	appcli "github.com/FroyoCatqwq/OneMoreFFmpeg/internal/cli"
	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/core/model"
	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/testutil"
)

func TestCapabilitiesHelpTopicOnlyProbesRequestedTopic(t *testing.T) {
	fake := testutil.NewFakeFFmpeg(t)
	setCapabilityEnv(t, fake)
	t.Setenv("ONE_MORE_FFMPEG_DIR", fake.Dir)
	t.Setenv("FFMPEG_DIR", "")
	t.Setenv("LAE_FFMPEG_DIR", "")
	t.Setenv("PATH", "")

	// Detect first to get the installation ID, matching the reported bug scenario.
	detectOpts, detectOut, _ := testOptions("detect", "--no-path", "--no-common", "--json")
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
		"--json",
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
	optsNoRaw, outNoRaw, _ := testOptions("capabilities", "encoders", "--dir", fake.Dir, "--cache-dir", cacheDir, "--json")
	require.Equal(t, 0, appcli.Run(t.Context(), optsNoRaw))
	require.NotContains(t, outNoRaw.String(), `"raw"`)

	optsWithRaw, outWithRaw, _ := testOptions("capabilities", "encoders", "--dir", fake.Dir, "--cache-dir", cacheDir, "--raw", "--json")
	require.Equal(t, 0, appcli.Run(t.Context(), optsWithRaw))
	require.Contains(t, outWithRaw.String(), `"raw"`)

	// 2. Help topic: default omits raw, --raw includes raw.
	optsTopicNoRaw, outTopicNoRaw, _ := testOptions("capabilities", "topic", "encoder=libx264", "--dir", fake.Dir, "--cache-dir", cacheDir, "--json")
	require.Equal(t, 0, appcli.Run(t.Context(), optsTopicNoRaw))
	require.NotContains(t, outTopicNoRaw.String(), `"raw"`)

	optsTopicRaw, outTopicRaw, _ := testOptions("capabilities", "topic", "encoder=libx264", "--dir", fake.Dir, "--cache-dir", cacheDir, "--raw", "--json")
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
	optsJSON, outJSON, _ := testOptions("capabilities", "pix-fmts", "--dir", fake.Dir, "--no-cache", "--json", "--raw")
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
		{[]string{"capabilities", "hwaccels", "--dir", fake.Dir, "--match", "cuda", "--no-cache", "--json"}, "hwaccels", "cuda"},
		{[]string{"capabilities", "protocols", "--dir", fake.Dir, "--flags", "IO", "--no-cache", "--json"}, "protocols", "file"},
		{[]string{"capabilities", "bsfs", "--dir", fake.Dir, "--no-cache", "--json"}, "bsfs", "h264_mp4toannexb"},
		{[]string{"capabilities", "codecs", "--dir", fake.Dir, "--no-cache", "--json"}, "codecs", "h264"},
		{[]string{"capabilities", "buildconf", "--dir", fake.Dir, "--match", "cuda", "--no-cache", "--json"}, "buildconf", "--enable-cuda-nvcc"},
		{[]string{"capabilities", "list", "pix-fmts", "--dir", fake.Dir, "--no-cache", "--json"}, "pixel_formats", "yuv420p"},
		{[]string{"capabilities", "--ffmpeg", fake.FFmpegPath, "encoders", "--no-cache", "--json"}, "encoders", "libx264"},
	}

	for _, tc := range cases {
		opts, stdout, _ := testOptions(tc.args...)
		code := appcli.Run(t.Context(), opts)
		require.Equal(t, 0, code, tc.args)

		var env struct {
			OK   bool                     `json:"ok"`
			Data model.CapabilityListData `json:"data"`
		}
		require.NoError(t, json.Unmarshal(stdout.Bytes(), &env), tc.args)
		require.True(t, env.OK)
		require.Equal(t, model.CapabilityListSchema, env.Data.Schema)
		require.Equal(t, tc.wantKind, env.Data.Kind)
		require.NotEmpty(t, env.Data.Entries)
		found := false
		for _, e := range env.Data.Entries {
			require.Empty(t, e.Raw, "raw must be omitted by default")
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
	t.Setenv("LAE_FFMPEG_DIR", "")
	t.Setenv("PATH", "")

	optsSingle, outSingle, _ := testOptions("capabilities", "hwaccels", "--no-path", "--no-common", "--no-cache")
	require.Equal(t, 0, appcli.Run(t.Context(), optsSingle))
	require.Contains(t, outSingle.String(), "hwaccels: 2 entries")
	require.Contains(t, outSingle.String(), "cuda")

	// Multiple installations discovered via PATH.
	t.Setenv("ONE_MORE_FFMPEG_DIR", "")
	t.Setenv("PATH", fake1.Dir+string(os.PathListSeparator)+fake2.Dir)

	// 1. Non-interactive JSON mode (Agent/CI): returns E7001 with installations list and guidance.
	optsJSON, outJSON, _ := testOptions("capabilities", "hwaccels", "--no-env", "--no-common", "--no-cache", "--json")
	require.Equal(t, 2, appcli.Run(t.Context(), optsJSON))
	var errObj model.ErrorObject
	require.NoError(t, json.Unmarshal(outJSON.Bytes(), &errObj))
	require.Equal(t, "OMF-E7001", errObj.Code)
	require.Equal(t, "json_mode", errObj.Details["non_interactive_reason"])
	installs, ok := errObj.Details["installations"].([]any)
	require.True(t, ok)
	require.Len(t, installs, 2)
	require.NotEmpty(t, errObj.Details["hint"])
	require.NotEmpty(t, errObj.Details["examples"])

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

func TestDefaultHumanOutputIsConciseAcrossCommands(t *testing.T) {
	fake := testutil.NewFakeFFmpeg(t)
	setCapabilityEnv(t, fake)

	// detect human lists installation id & path
	opts, stdout, _ := testOptions("detect", "--dir", fake.Dir, "--no-path", "--no-env", "--no-common")
	require.Equal(t, 0, appcli.Run(t.Context(), opts))
	require.False(t, json.Valid(stdout.Bytes()))
	require.Contains(t, stdout.String(), "detect: 1 installation(s)")
	require.Contains(t, stdout.String(), "inst-")
	require.Contains(t, stdout.String(), fake.FFmpegPath)

	// validate human lists status & checks
	opts, stdout, _ = testOptions("validate", "--dir", fake.Dir)
	require.Equal(t, 0, appcli.Run(t.Context(), opts))
	require.False(t, json.Valid(stdout.Bytes()))
	require.Contains(t, stdout.String(), "validate: inst-")
	require.Contains(t, stdout.String(), "status=")

	// capabilities all human prints concise counts summary without noisy ffmpeg command lines by default
	opts, stdout, stderr := testOptions("capabilities", "--dir", fake.Dir, "--no-cache")
	require.Equal(t, 0, appcli.Run(t.Context(), opts))
	require.False(t, json.Valid(stdout.Bytes()))
	require.Contains(t, stdout.String(), "capabilities: inst-")
	require.Contains(t, stdout.String(), "hwaccels=")
	require.Contains(t, stdout.String(), "buildconf=")
	require.NotContains(t, stdout.String(), "command: ")
	require.NotContains(t, stderr.String(), "running:")
	require.NotContains(t, stderr.String(), "exec ffmpeg")
}

func TestFFmpegCommandLoggingRequiresLogEnabled(t *testing.T) {
	fake := testutil.NewFakeFFmpeg(t)
	setCapabilityEnv(t, fake)
	cacheDir := t.TempDir()

	// 1. Default human mode keeps ffmpeg command lines hidden on both stderr and stdout.
	opts, stdout, stderr := testOptions("capabilities", "encoders", "--dir", fake.Dir, "--cache-dir", cacheDir)
	require.Equal(t, 0, appcli.Run(t.Context(), opts))
	require.NotContains(t, stderr.String(), "running:")
	require.NotContains(t, stderr.String(), "exec ffmpeg")
	require.NotContains(t, stdout.String(), "command: ")

	// 2. Enabling --log-level debug prints executed ffmpeg commands to stderr.
	optsDebug, stdoutDebug, stderrDebug := testOptions("--log-level", "debug", "capabilities", "encoders", "--dir", fake.Dir, "--no-cache")
	require.Equal(t, 0, appcli.Run(t.Context(), optsDebug))
	require.Contains(t, stderrDebug.String(), "exec ffmpeg")
	require.Contains(t, stderrDebug.String(), "-encoders")
	require.NotContains(t, stdoutDebug.String(), "command: ")

	// 3. Enabling --log-level info explicitly also prints executed ffmpeg commands, including cache hits.
	optsInfo, _, stderrInfo := testOptions("--log-level", "info", "capabilities", "encoders", "--dir", fake.Dir, "--cache-dir", cacheDir)
	require.Equal(t, 0, appcli.Run(t.Context(), optsInfo))
	require.Contains(t, stderrInfo.String(), "exec ffmpeg (cached)")
	require.Contains(t, stderrInfo.String(), "-encoders")

	// 4. --quiet and --log-level warn suppress ffmpeg command logs.
	optsQuiet, _, stderrQuiet := testOptions("--quiet", "--log-level", "debug", "capabilities", "encoders", "--dir", fake.Dir, "--no-cache")
	require.Equal(t, 0, appcli.Run(t.Context(), optsQuiet))
	require.NotContains(t, stderrQuiet.String(), "exec ffmpeg")

	optsWarn, _, stderrWarn := testOptions("--log-level", "warn", "capabilities", "encoders", "--dir", fake.Dir, "--no-cache")
	require.Equal(t, 0, appcli.Run(t.Context(), optsWarn))
	require.NotContains(t, stderrWarn.String(), "exec ffmpeg")

	// 5. --json keeps stderr clean by default and still populates command_line in JSON payload.
	optsJSON, stdoutJSON, stderrJSON := testOptions("capabilities", "encoders", "--dir", fake.Dir, "--no-cache", "--json")
	require.Equal(t, 0, appcli.Run(t.Context(), optsJSON))
	require.Empty(t, strings.TrimSpace(stderrJSON.String()))
	var listEnv struct {
		Data model.CapabilityListData `json:"data"`
	}
	require.NoError(t, json.Unmarshal(stdoutJSON.Bytes(), &listEnv))
	require.Contains(t, listEnv.Data.CommandLine, "-encoders")

	optsTopicJSON, stdoutTopicJSON, stderrTopicJSON := testOptions("capabilities", "topic", "encoder=libx264", "--dir", fake.Dir, "--no-cache", "--json")
	require.Equal(t, 0, appcli.Run(t.Context(), optsTopicJSON))
	require.Empty(t, strings.TrimSpace(stderrTopicJSON.String()))
	var helpEnv struct {
		Data model.CapabilityHelpData `json:"data"`
	}
	require.NoError(t, json.Unmarshal(stdoutTopicJSON.Bytes(), &helpEnv))
	require.Contains(t, helpEnv.Data.CommandLine, "-h encoder=libx264")
	require.Equal(t, "https://ffmpeg.org/ffmpeg-codecs.html#libx264", helpEnv.Data.DocsURL)
}

func TestCapabilitiesHelpEnumValuesAndCommonOptions(t *testing.T) {
	fake := testutil.NewFakeFFmpeg(t)
	setCapabilityEnv(t, fake)

	// 1. Indented enum values in human output and optional `values` in JSON + anchored docs URL.
	optsHuman, outHuman, errHuman := testOptions("capabilities", "topic", "encoder=libopenh264", "--dir", fake.Dir, "--no-cache")
	require.Equal(t, 0, appcli.Run(t.Context(), optsHuman))
	require.Empty(t, strings.TrimSpace(errHuman.String()))
	require.Contains(t, outHuman.String(), "https://ffmpeg.org/ffmpeg-codecs.html#libopenh264")
	require.Contains(t, outHuman.String(), "-rc_mode")
	require.Contains(t, outHuman.String(), "off")
	require.Contains(t, outHuman.String(), "= -1")
	require.Contains(t, outHuman.String(), "bit rate control off")

	optsJSON, outJSON, _ := testOptions("capabilities", "topic", "encoder=libopenh264", "--dir", fake.Dir, "--no-cache", "--json")
	require.Equal(t, 0, appcli.Run(t.Context(), optsJSON))
	var helpEnv struct {
		Data model.CapabilityHelpData `json:"data"`
	}
	require.NoError(t, json.Unmarshal(outJSON.Bytes(), &helpEnv))
	require.Equal(t, "https://ffmpeg.org/ffmpeg-codecs.html#libopenh264", helpEnv.Data.DocsURL)
	require.Len(t, helpEnv.Data.Options, 1)
	require.Len(t, helpEnv.Data.Options[0].Values, 3)
	require.Equal(t, "off", helpEnv.Data.Options[0].Values[0].Name)
	require.Equal(t, "-1", helpEnv.Data.Options[0].Values[0].Value)

	// 2. Common options via `capabilities options` (default long) and `--match`.
	optsCommon, outCommon, _ := testOptions("capabilities", "options", "--dir", fake.Dir, "--no-cache")
	require.Equal(t, 0, appcli.Run(t.Context(), optsCommon))
	require.Contains(t, outCommon.String(), "https://ffmpeg.org/ffmpeg-all.html#Options")
	require.Contains(t, outCommon.String(), "[Global options")
	require.Contains(t, outCommon.String(), "-pix_fmt[:<stream_spec>]")

	optsFiltered, outFiltered, _ := testOptions("capabilities", "options", "--match", "pixel", "--dir", fake.Dir, "--no-cache", "--json")
	require.Equal(t, 0, appcli.Run(t.Context(), optsFiltered))
	var filteredEnv struct {
		Data model.CapabilityHelpData `json:"data"`
	}
	require.NoError(t, json.Unmarshal(outFiltered.Bytes(), &filteredEnv))
	require.Equal(t, "long", filteredEnv.Data.Topic)
	require.Equal(t, "pixel", filteredEnv.Data.Match)
	require.Equal(t, 4, filteredEnv.Data.TotalOptions)
	require.Len(t, filteredEnv.Data.Options, 1)
	require.Equal(t, "-pix_fmt[:<stream_spec>]", filteredEnv.Data.Options[0].Name)

	// 3. `capabilities options basic` and `capabilities --help-topic basic --match bitrate`.
	optsBasic, outBasic, _ := testOptions("capabilities", "options", "basic", "--dir", fake.Dir, "--no-cache", "--json")
	require.Equal(t, 0, appcli.Run(t.Context(), optsBasic))
	var basicEnv struct {
		Data model.CapabilityHelpData `json:"data"`
	}
	require.NoError(t, json.Unmarshal(outBasic.Bytes(), &basicEnv))
	require.Equal(t, "basic", basicEnv.Data.Topic)
	require.Equal(t, "-hide_banner -h", basicEnv.Data.Command)
	require.Len(t, basicEnv.Data.Options, 4)

	optsRootMatch, outRootMatch, _ := testOptions("capabilities", "--help-topic", "basic", "--match", "bitrate", "--dir", fake.Dir, "--no-cache")
	require.Equal(t, 0, appcli.Run(t.Context(), optsRootMatch))
	require.Contains(t, outRootMatch.String(), "options (1/4, match=\"bitrate\")")
	require.Contains(t, outRootMatch.String(), "-b")
}

func TestCapabilitiesFormatsAndBuildConfFixAndHideBanner(t *testing.T) {
	fake := testutil.NewFakeFFmpeg(t)
	setCapabilityEnv(t, fake)
	t.Setenv("OMF_FAKE_ASSERT_HIDE_BANNER", "1")
	t.Setenv("OMF_FAKE_STDOUT_BUILDCONF",
		"  configuration:\n"+
			"    --pkg-config=pkg-config --cross-prefix=x86_64-ffbuild-linux-gnu-\n"+
			"    --extra-libs='-lgomp -ldl'\n"+
			"    --enable-gpl\n")

	// 1. `capabilities formats` runs `ffmpeg -hide_banner -formats` and decodes D/E/d flags.
	optsFmt, outFmt, errFmt := testOptions("capabilities", "formats", "--dir", fake.Dir, "--no-cache", "--json")
	require.Equal(t, 0, appcli.Run(t.Context(), optsFmt), errFmt.String())
	var fmtEnv struct {
		Data model.CapabilityListData `json:"data"`
	}
	require.NoError(t, json.Unmarshal(outFmt.Bytes(), &fmtEnv))
	require.Equal(t, "formats", fmtEnv.Data.Kind)
	require.Equal(t, "-hide_banner -formats", fmtEnv.Data.Command)
	require.Contains(t, fmtEnv.Data.CommandLine, "-hide_banner -formats")
	require.Equal(t, "https://ffmpeg.org/ffmpeg-formats.html", fmtEnv.Data.DocsURL)
	require.Len(t, fmtEnv.Data.Entries, 2)

	// 2. `capabilities buildconf` runs WITHOUT -hide_banner, keeps quoted values intact, and avoids duplicate --raw lines.
	optsBC, outBC, errBC := testOptions("capabilities", "buildconf", "--dir", fake.Dir, "--no-cache", "--json")
	require.Equal(t, 0, appcli.Run(t.Context(), optsBC), errBC.String())
	var bcEnv struct {
		Data model.CapabilityListData `json:"data"`
	}
	require.NoError(t, json.Unmarshal(outBC.Bytes(), &bcEnv))
	require.Equal(t, "-buildconf", bcEnv.Data.Command)
	require.NotContains(t, bcEnv.Data.CommandLine, "-hide_banner")
	require.Len(t, bcEnv.Data.Entries, 4)
	for _, entry := range bcEnv.Data.Entries {
		require.NotEqual(t, "-ldl'", entry.Name)
		if entry.Name == "--extra-libs" {
			require.Equal(t, "-lgomp -ldl", entry.Description)
		}
	}

	optsBCRaw, outBCRaw, errBCRaw := testOptions("capabilities", "buildconf", "--raw", "--dir", fake.Dir, "--no-cache")
	require.Equal(t, 0, appcli.Run(t.Context(), optsBCRaw), errBCRaw.String())
	rawText := outBCRaw.String()
	require.Equal(t, 1, strings.Count(rawText, "--pkg-config=pkg-config"))
	require.Equal(t, 1, strings.Count(rawText, "--cross-prefix=x86_64-ffbuild-linux-gnu-"))
	require.Equal(t, 1, strings.Count(rawText, "--extra-libs='-lgomp -ldl'"))
}
