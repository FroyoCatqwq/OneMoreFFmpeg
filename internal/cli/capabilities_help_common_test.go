package cli_test

import (
	"encoding/json"
	"strings"
	"testing"

	appcli "github.com/FroyoCatqwq/OneMoreFFmpeg/internal/cli"
	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/core/contractv2"
	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/core/model"
	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/testutil"
	"github.com/stretchr/testify/require"
)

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
	optsJSON, stdoutJSON, stderrJSON := testOptions("capabilities", "encoders", "--dir", fake.Dir, "--no-cache", "--output-format", "json", "--detail", "full")
	require.Equal(t, 0, appcli.Run(t.Context(), optsJSON))
	require.Empty(t, strings.TrimSpace(stderrJSON.String()))
	var listEnv struct {
		Data contractv2.CapabilityListView `json:"data"`
	}
	require.NoError(t, json.Unmarshal(stdoutJSON.Bytes(), &listEnv))
	require.Contains(t, listEnv.Data.CommandLine, "-encoders")

	optsTopicJSON, stdoutTopicJSON, stderrTopicJSON := testOptions("capabilities", "topic", "encoder=libx264", "--dir", fake.Dir, "--no-cache", "--output-format", "json", "--detail", "full")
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

	optsJSON, outJSON, _ := testOptions("capabilities", "topic", "encoder=libopenh264", "--dir", fake.Dir, "--no-cache", "--output-format", "json", "--detail", "full")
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

	optsFiltered, outFiltered, _ := testOptions("capabilities", "options", "--match", "pixel", "--dir", fake.Dir, "--no-cache", "--output-format", "json", "--detail", "full")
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
	optsBasic, outBasic, _ := testOptions("capabilities", "options", "basic", "--dir", fake.Dir, "--no-cache", "--output-format", "json", "--detail", "full")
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
	optsFmt, outFmt, errFmt := testOptions("capabilities", "formats", "--dir", fake.Dir, "--no-cache", "--output-format", "json", "--detail", "full")
	require.Equal(t, 0, appcli.Run(t.Context(), optsFmt), errFmt.String())
	var fmtEnv struct {
		Data contractv2.CapabilityListView `json:"data"`
	}
	require.NoError(t, json.Unmarshal(outFmt.Bytes(), &fmtEnv))
	require.Equal(t, "formats", fmtEnv.Data.Kind)
	require.Contains(t, fmtEnv.Data.CommandLine, "-hide_banner -formats")
	require.Equal(t, "https://ffmpeg.org/ffmpeg-formats.html", fmtEnv.Data.DocsURL)
	require.Len(t, fmtEnv.Data.Items, 2)

	// 2. `capabilities buildconf` runs WITHOUT -hide_banner, keeps quoted values intact, and avoids duplicate --raw lines.
	optsBC, outBC, errBC := testOptions("capabilities", "buildconf", "--dir", fake.Dir, "--no-cache", "--output-format", "json", "--detail", "full")
	require.Equal(t, 0, appcli.Run(t.Context(), optsBC), errBC.String())
	var bcEnv struct {
		Data contractv2.CapabilityListView `json:"data"`
	}
	require.NoError(t, json.Unmarshal(outBC.Bytes(), &bcEnv))
	require.NotContains(t, bcEnv.Data.CommandLine, "-hide_banner")
	require.Len(t, bcEnv.Data.Items, 4)
	for _, entry := range bcEnv.Data.Items {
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
