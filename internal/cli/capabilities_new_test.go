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
	require.Contains(t, outHuman.String(), "https://ffmpeg.org/ffmpeg-codecs.html")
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

	// capabilities all human prints concise counts summary
	opts, stdout, stderr := testOptions("capabilities", "--dir", fake.Dir, "--no-cache")
	require.Equal(t, 0, appcli.Run(t.Context(), opts))
	require.False(t, json.Valid(stdout.Bytes()))
	require.Contains(t, stdout.String(), "capabilities: inst-")
	require.Contains(t, stdout.String(), "hwaccels=")
	require.Contains(t, stdout.String(), "buildconf=")
	require.Contains(t, stdout.String(), "command: ")
	require.Contains(t, stderr.String(), "running: ")
	require.Contains(t, stderr.String(), "-encoders")
}

func TestFFmpegCommandEchoAndReproducibility(t *testing.T) {
	fake := testutil.NewFakeFFmpeg(t)
	setCapabilityEnv(t, fake)
	cacheDir := t.TempDir()

	// 1. Human mode prints reproducible `running:` commands to stderr and `command:` on stdout.
	opts, stdout, stderr := testOptions("capabilities", "encoders", "--dir", fake.Dir, "--cache-dir", cacheDir)
	require.Equal(t, 0, appcli.Run(t.Context(), opts))
	require.Contains(t, stderr.String(), "running: ")
	require.Contains(t, stderr.String(), "-encoders")
	require.Contains(t, stdout.String(), "command: ")
	require.Contains(t, stdout.String(), "-encoders")

	// 2. Cache hit still reports reproducible `command:` on stdout.
	optsCached, stdoutCached, stderrCached := testOptions("capabilities", "encoders", "--dir", fake.Dir, "--cache-dir", cacheDir)
	require.Equal(t, 0, appcli.Run(t.Context(), optsCached))
	require.Contains(t, stdoutCached.String(), "cache=true")
	require.Contains(t, stdoutCached.String(), "command: ")
	require.Contains(t, stdoutCached.String(), "-encoders")
	require.NotContains(t, stderrCached.String(), "-encoders")

	// 3. Help topic human output reports `command:` and `running:`.
	optsTopic, stdoutTopic, stderrTopic := testOptions("capabilities", "topic", "encoder=libx264", "--dir", fake.Dir, "--no-cache")
	require.Equal(t, 0, appcli.Run(t.Context(), optsTopic))
	require.Contains(t, stderrTopic.String(), "running: ")
	require.Contains(t, stderrTopic.String(), "-h encoder=libx264")
	require.Contains(t, stdoutTopic.String(), "command: ")
	require.Contains(t, stdoutTopic.String(), "-h encoder=libx264")

	// 4. --quiet suppresses `running:` lines on stderr.
	optsQuiet, stdoutQuiet, stderrQuiet := testOptions("--quiet", "capabilities", "encoders", "--dir", fake.Dir, "--no-cache")
	require.Equal(t, 0, appcli.Run(t.Context(), optsQuiet))
	require.NotContains(t, stderrQuiet.String(), "running:")
	require.Contains(t, stdoutQuiet.String(), "command: ")

	// 5. --json never emits `running:` lines on stderr and includes `command_line` in JSON payload.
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
}
