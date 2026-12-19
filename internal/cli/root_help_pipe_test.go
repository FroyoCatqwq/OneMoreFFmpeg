package cli_test

import (
	"bytes"
	"encoding/json"
	"path/filepath"
	"strings"
	"syscall"
	"testing"

	appcli "github.com/FroyoCatqwq/OneMoreFFmpeg/internal/cli"
	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/core/contractv2"
	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/core/model"
	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/testutil"
	"github.com/stretchr/testify/require"
)

func TestHelp(t *testing.T) {
	opts, stdout, _ := testOptions("--help")
	code := appcli.Run(t.Context(), opts)
	require.Equal(t, 0, code)
	require.Contains(t, stdout.String(), "one-more-ffmpeg")
}

func TestMissingConfigJSONError(t *testing.T) {
	missing := filepath.Join(t.TempDir(), "missing.toml")
	opts, stdout, _ := testOptions("--config", missing, "version", "--output-format", "json", "--detail", "full")
	code := appcli.Run(t.Context(), opts)
	require.Equal(t, 2, code)

	obj := parseV2Error(t, stdout.Bytes())
	require.Equal(t, "omf.error/v2", obj.Schema)
	require.False(t, obj.OK)
	require.Equal(t, "OMF-E7007", obj.Error.Code)
}

func TestCapabilitiesRejectsMultipleTargetsAndNoFFmpegFound(t *testing.T) {
	opts, stdout, _ := testOptions("capabilities", "--dir", t.TempDir(), "--installation-id", "inst-x", "--output-format", "json", "--detail", "full")
	code := appcli.Run(t.Context(), opts)
	require.Equal(t, 2, code)

	obj := parseV2Error(t, stdout.Bytes())
	require.Equal(t, "OMF-E7001", obj.Error.Code)

	opts, stdout, _ = testOptions("capabilities", "--no-path", "--no-env", "--no-common", "--output-format", "json", "--detail", "full")
	code = appcli.Run(t.Context(), opts)
	require.Equal(t, 1, code)
	require.NoError(t, json.Unmarshal(stdout.Bytes(), &obj))
	require.Equal(t, "OMF-E1002", obj.Error.Code)
}

func TestCapabilitiesOnlyReturnsSingleList(t *testing.T) {
	fake := testutil.NewFakeFFmpeg(t)
	setCapabilityEnv(t, fake)

	opts, stdout, _ := testOptions(
		"capabilities",
		"--dir", fake.Dir,
		"--only", "encoders",
		"--no-cache",
		"--output-format", "json", "--detail", "full",
	)
	code := appcli.Run(t.Context(), opts)
	require.Equal(t, 0, code)

	var object map[string]any
	require.NoError(t, json.Unmarshal(stdout.Bytes(), &object))
	data := object["data"].(map[string]any)
	require.Equal(t, contractv2.SchemaCapabilities, object["schema"])
	require.Equal(t, "encoders", data["kind"])
	require.NotEmpty(t, data["items"])
	require.NotContains(t, data, "muxers")
	require.NotContains(t, data, "decoders")
}

func TestCapabilitiesNoValidateRejected(t *testing.T) {
	opts, stdout, _ := testOptions("capabilities", "--dir", t.TempDir(), "--no-validate", "--output-format", "json", "--detail", "full")
	code := appcli.Run(t.Context(), opts)
	require.Equal(t, 2, code)

	obj := parseV2Error(t, stdout.Bytes())
	require.Equal(t, "OMF-E7001", obj.Error.Code)
}

func TestCapabilitiesHappyPath(t *testing.T) {
	fake := testutil.NewFakeFFmpeg(t)
	setCapabilityEnv(t, fake)

	opts, stdout, _ := testOptions(
		"capabilities",
		"--dir", fake.Dir,
		"--no-cache",
		"--no-path", "--no-env", "--no-common",
		"--output-format", "json", "--detail", "full",
	)
	code := appcli.Run(t.Context(), opts)
	require.Equal(t, 0, code)

	var result model.Result
	require.NoError(t, json.Unmarshal(stdout.Bytes(), &result))
	require.Equal(t, "capabilities", result.Command)
	data, ok := result.Data.(map[string]any)
	require.True(t, ok)
	require.Equal(t, model.CapabilitiesSchema, data["schema"])
	commands, ok := data["commands"].(map[string]any)
	require.True(t, ok)
	require.Len(t, commands, 19)
	// Raw output is omitted by default unless --raw is specified.
	versionObj := data["version"].(map[string]any)
	require.NotContains(t, versionObj, "raw")
}

func TestCapabilitiesDirRejectsScanFlags(t *testing.T) {
	for _, extra := range [][]string{
		{"--scan"},
		{"--recursive"},
		{"--scan", "--roots", t.TempDir()},
	} {
		args := append([]string{"capabilities", "--dir", t.TempDir()}, extra...)
		args = append(args, "--output-format", "json", "--detail", "full")
		opts, stdout, _ := testOptions(args...)
		code := appcli.Run(t.Context(), opts)
		require.Equal(t, 2, code, extra)

		obj := parseV2Error(t, stdout.Bytes())
		require.Equal(t, "OMF-E7001", obj.Error.Code)
	}
}

func TestJSONRejectsHelpAliasAndBoolFlagEquals(t *testing.T) {
	for _, args := range [][]string{
		{"--output-format", "json", "--detail", "full", "h"},
		{"--output-format", "json", "--detail", "full", "provider", "h"},
		{"--output-format", "json", "--detail", "full", "--help=true"},
		{"--output-format", "json", "--detail", "full", "-h=1"},
		{"--output-format", "json", "--detail", "full", "--in-detail-usage=true"},
		{"--output-format", "json", "--detail", "full", "--usage"},
		{"--output-format", "json", "--detail", "full", "capabilities", "--usage"},
	} {
		opts, stdout, _ := testOptions(args...)
		code := appcli.Run(t.Context(), opts)
		require.Equal(t, 1, code, args)

		obj := parseV2Error(t, stdout.Bytes())
		require.Equal(t, "OMF-E1001", obj.Error.Code, args)
	}
}

func TestPerCommandHelpAndUsageScoping(t *testing.T) {
	// 1. Global --usage and --in-detail-usage return full overview.
	for _, flag := range []string{"--usage", "--in-detail-usage"} {
		opts, stdout, _ := testOptions(flag)
		code := appcli.Run(t.Context(), opts)
		require.Equal(t, 0, code)
		require.Contains(t, stdout.String(), "OneMoreFFmpeg - detailed usage")
		require.Contains(t, stdout.String(), "DISCOVERY, CAPABILITIES & PREFLIGHT")
		require.Contains(t, stdout.String(), "PROVIDERS, DOWNLOAD & LIFECYCLE")
	}

	// 2. Scoped --usage / --in-detail-usage (both leading and trailing, including aliases).
	scopedUsageCases := []struct {
		args       []string
		wantHeader string
		wantBody   string
		forbid     string
	}{
		{[]string{"capabilities", "--usage"}, "detailed usage: capabilities", "capabilities inspect", "PROVIDERS / DOWNLOAD / INSTALL"},
		{[]string{"--usage", "capabilities"}, "detailed usage: capabilities", "capabilities batch", "PROVIDERS / DOWNLOAD / INSTALL"},
		{[]string{"download", "--in-detail-usage"}, "detailed usage: download", "--release FILE", "DISCOVERY & CAPABILITIES"},
		{[]string{"--in-detail-usage", "download"}, "detailed usage: download", "--release FILE", "DISCOVERY & CAPABILITIES"},
		{[]string{"one-install", "--usage"}, "detailed usage: one-key-install-ffmpeg", "one-key-install-ffmpeg", "DISCOVERY & CAPABILITIES"},
		{[]string{"--usage", "one-install"}, "detailed usage: one-key-install-ffmpeg", "one-key-install-ffmpeg", "DISCOVERY & CAPABILITIES"},
		{[]string{"preflight", "--usage"}, "detailed usage: preflight", "--format <fmt>", "PROVIDERS / DOWNLOAD / INSTALL"},
	}
	for _, tc := range scopedUsageCases {
		opts, stdout, _ := testOptions(tc.args...)
		code := appcli.Run(t.Context(), opts)
		require.Equal(t, 0, code, tc.args)
		require.Contains(t, stdout.String(), tc.wantHeader, tc.args)
		require.Contains(t, stdout.String(), tc.wantBody, tc.args)
		require.NotContains(t, stdout.String(), tc.forbid, tc.args)
	}

	// 3. Unknown command with --usage returns usage error (exit 2).
	opts, _, stderr := testOptions("not-a-cmd", "--usage")
	require.Equal(t, 2, appcli.Run(t.Context(), opts))
	require.Contains(t, stderr.String(), "OMF-E7001")

	// 4. Scoped --help / -h (both `<cmd> --help` and `--help <cmd>` and `help <cmd>`, including aliases).
	scopedHelpCases := []struct {
		args   []string
		want   string
		forbid string
	}{
		{[]string{"--help", "capabilities"}, "one-more-ffmpeg capabilities", "one-key-uninstall-ffmpeg"},
		{[]string{"-h", "download"}, "one-more-ffmpeg download", "one-key-uninstall-ffmpeg"},
		{[]string{"--help", "one-install"}, "one-more-ffmpeg one-key-install-ffmpeg", "one-key-uninstall-ffmpeg"},
		{[]string{"one-install", "--help"}, "one-more-ffmpeg one-key-install-ffmpeg", "one-key-uninstall-ffmpeg"},
		{[]string{"help", "preflight"}, "one-more-ffmpeg preflight", "one-key-uninstall-ffmpeg"},
	}
	for _, tc := range scopedHelpCases {
		opts, stdout, _ := testOptions(tc.args...)
		code := appcli.Run(t.Context(), opts)
		require.Equal(t, 0, code, tc.args)
		require.Contains(t, stdout.String(), tc.want, tc.args)
		require.NotContains(t, stdout.String(), tc.forbid, tc.args)
	}
}

func TestHelpAndUsageAfterValueTakingFlagsNotMisparsed(t *testing.T) {
	usageCases := []struct {
		args       []string
		wantHeader string
	}{
		{[]string{"preflight", "--scope", "hardware", "--input", "--usage"}, "detailed usage: preflight"},
		{[]string{"preflight", "--format", "--usage"}, "detailed usage: preflight"},
		{[]string{"capabilities", "--help-topic", "--in-detail-usage"}, "detailed usage: capabilities"},
		{[]string{"download", "--provider", "--usage"}, "detailed usage: download"},
	}
	for _, tc := range usageCases {
		opts, stdout, stderr := testOptions(tc.args...)
		code := appcli.Run(t.Context(), opts)
		require.Equal(t, 0, code, "args=%v stderr=%s", tc.args, stderr.String())
		require.Contains(t, stdout.String(), tc.wantHeader, tc.args)
	}

	helpCases := []struct {
		args []string
		want string
	}{
		{[]string{"preflight", "--scope", "hardware", "--input", "--help"}, "one-more-ffmpeg preflight"},
		{[]string{"preflight", "--codec", "-h"}, "one-more-ffmpeg preflight"},
		{[]string{"capabilities", "check-args", "--cmd", "--help"}, "check-args"},
		{[]string{"download", "--release", "--help"}, "one-more-ffmpeg download"},
	}
	for _, tc := range helpCases {
		opts, stdout, stderr := testOptions(tc.args...)
		code := appcli.Run(t.Context(), opts)
		require.Equal(t, 0, code, "args=%v stderr=%s", tc.args, stderr.String())
		require.Contains(t, stdout.String(), tc.want, tc.args)
	}

	// Combining --json with `--input --usage` must still refuse plain-text usage cleanly.
	opts, stdout, _ := testOptions("--output-format", "json", "--detail", "full", "preflight", "--input", "--usage")
	require.Equal(t, 1, appcli.Run(t.Context(), opts))
	obj := parseV2Error(t, stdout.Bytes())
	require.Equal(t, "OMF-E1001", obj.Error.Code)
}

type brokenPipeWriter struct{}

func (brokenPipeWriter) Write([]byte) (int, error) {
	return 0, syscall.EPIPE
}

func TestCompactAndBrokenPipeExitsZeroSilently(t *testing.T) {
	// --compact removes blank lines and leading whitespace for grep/rg pipelines.
	opts, stdout, _ := testOptions("--compact", "version")
	require.Equal(t, 0, appcli.Run(t.Context(), opts))
	for line := range strings.SplitSeq(strings.TrimSuffix(stdout.String(), "\n"), "\n") {
		require.NotEmpty(t, strings.TrimSpace(line))
		require.Equal(t, strings.TrimSpace(line), line)
	}

	// Broken pipe on human stdout exits 0 with zero stderr noise.
	stderrHuman := &bytes.Buffer{}
	codeHuman := appcli.Run(t.Context(), appcli.RunOptions{
		Args:    []string{"one-more-ffmpeg", "version"},
		Stdout:  brokenPipeWriter{},
		Stderr:  stderrHuman,
		Version: opts.Version,
	})
	require.Equal(t, 0, codeHuman, stderrHuman.String())
	require.Empty(t, stderrHuman.String())

	// Broken pipe on JSON stdout also exits 0 with zero stderr noise.
	stderrJSON := &bytes.Buffer{}
	codeJSON := appcli.Run(t.Context(), appcli.RunOptions{
		Args:    []string{"one-more-ffmpeg", "version", "--output-format", "json", "--detail", "full"},
		Stdout:  brokenPipeWriter{},
		Stderr:  stderrJSON,
		Version: opts.Version,
	})
	require.Equal(t, 0, codeJSON, stderrJSON.String())
	require.Empty(t, stderrJSON.String())

	// Broken pipe on --help (urfave template output) exits 0 with zero stderr noise.
	stderrHelp := &bytes.Buffer{}
	codeHelp := appcli.Run(t.Context(), appcli.RunOptions{
		Args:    []string{"one-more-ffmpeg", "capabilities", "--help"},
		Stdout:  brokenPipeWriter{},
		Stderr:  stderrHelp,
		Version: opts.Version,
	})
	require.Equal(t, 0, codeHelp, stderrHelp.String())
	require.Empty(t, stderrHelp.String())

	// Broken pipe when a failing --json command tries to write its error envelope
	// (e.g. `one-more-ffmpeg badcmd --json | jq '.bad['`) must NOT print a bogus OMF-E7006 error.
	stderrFailJSON := &bytes.Buffer{}
	codeFailJSON := appcli.Run(t.Context(), appcli.RunOptions{
		Args:    []string{"one-more-ffmpeg", "not-a-command", "--output-format", "json", "--detail", "full"},
		Stdout:  brokenPipeWriter{},
		Stderr:  stderrFailJSON,
		Version: opts.Version,
	})
	require.Equal(t, 2, codeFailJSON)
	require.Empty(t, stderrFailJSON.String())
}

func TestCapabilitiesFormatsAliasesAndFlagsCLI(t *testing.T) {
	fake := testutil.NewFakeFFmpeg(t)
	setCapabilityEnv(t, fake)
	t.Setenv("OMF_FAKE_STDOUT_FORMATS", "File formats:\n D.. = Demuxing supported\n .E. = Muxing supported\n --\n DE image2          image2 sequence\n D  jpeg_pipe       piped jpeg sequence\n D  jpegxl_anim     Animated JPEG XL\n D  jpegxl_pipe     piped jpegxl sequence\n  E matroska        Matroska\n D  matroska,webm   Matroska / WebM\n DE mjpeg           raw MJPEG video\n D  png_pipe        piped png sequence\n DE apng            Animated Portable Network Graphics\n")
	t.Setenv("OMF_FAKE_STDOUT_FILTERS", "Filters:\n  T.. = Timeline support\n  .S. = Slice threading\n  ..C = Command support\n --\n TSC scale   V->V Scale video\n T.. volume  A->A Change audio volume\n ... testsrc |->V Generate test video\n")
	t.Setenv("OMF_FAKE_STDOUT_PIX_FMTS", "Pixel formats:\n I.... = Supported input format\n .O... = Supported output format\n ..H.. = Hardware accelerated format\nFLAGS NAME            NB_COMPONENTS BITS_PER_PIXEL BIT_DEPTHS\n-----\nIO... yuv420p                3             12      8-8-8\nIO... rgba                   4             32      8-8-8-8\n..H.. cuda                   0              0\n")

	// 1. formats --match jxl resolves jpegxl_anim, jpegxl_pipe, image2 + match_hints.
	opts, stdout, stderr := testOptions("capabilities", "formats", "--match", "jxl", "--dir", fake.Dir, "--no-cache", "--output-format", "json", "--detail", "full")
	require.Equal(t, 0, appcli.Run(t.Context(), opts), stderr.String())
	var jxlRes struct {
		OK   bool                          `json:"ok"`
		Data contractv2.CapabilityListView `json:"data"`
	}
	require.NoError(t, json.Unmarshal(stdout.Bytes(), &jxlRes))
	require.True(t, jxlRes.OK)
	require.Len(t, jxlRes.Data.Items, 3)

	// 2. formats --match jpg human output renders hint line + image2/mjpeg.
	opts, stdout, stderr = testOptions("capabilities", "formats", "--match", "jpg", "--dir", fake.Dir, "--no-cache")
	require.Equal(t, 0, appcli.Run(t.Context(), opts), stderr.String())
	require.Contains(t, stdout.String(), "hint: jpg ->")
	require.Contains(t, stdout.String(), "image2")
	require.Contains(t, stdout.String(), "mjpeg")

	// 3. filters --flags Video returns video filters (not 0/N!).
	opts, stdout, stderr = testOptions("capabilities", "filters", "--flags", "Video", "--dir", fake.Dir, "--no-cache", "--output-format", "json", "--detail", "full")
	require.Equal(t, 0, appcli.Run(t.Context(), opts), stderr.String())
	var fltRes struct {
		Data contractv2.CapabilityListView `json:"data"`
	}
	require.NoError(t, json.Unmarshal(stdout.Bytes(), &fltRes))
	require.Len(t, fltRes.Data.Items, 2)

	// 4. pix-fmts --flags 8-8-8 matches yuv420p (not 0/N and not rgba 8-8-8-8!).
	opts, stdout, stderr = testOptions("capabilities", "pix-fmts", "--flags", "8-8-8", "--dir", fake.Dir, "--no-cache", "--output-format", "json", "--detail", "full")
	require.Equal(t, 0, appcli.Run(t.Context(), opts), stderr.String())
	var pixRes struct {
		Data contractv2.CapabilityListView `json:"data"`
	}
	require.NoError(t, json.Unmarshal(stdout.Bytes(), &pixRes))
	require.Len(t, pixRes.Data.Items, 1)
	require.Equal(t, "yuv420p", pixRes.Data.Items[0].Name)

	// 5. Flagless kind hwaccels --flags returns OMF-E7001.
	opts, stdout, _ = testOptions("capabilities", "hwaccels", "--flags", "cuda", "--dir", fake.Dir, "--no-cache", "--output-format", "json", "--detail", "full")
	require.Equal(t, 2, appcli.Run(t.Context(), opts))
	errObj := parseV2Error(t, stdout.Bytes())
	require.Equal(t, "OMF-E7001", errObj.Error.Code)
}
