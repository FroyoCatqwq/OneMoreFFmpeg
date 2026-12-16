package cli_test

import (
	"bytes"

	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"

	"github.com/stretchr/testify/require"

	appcli "github.com/FroyoCatqwq/OneMoreFFmpeg/internal/cli"
	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/core/buildinfo"
	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/core/model"
	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/infra/paths"
	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/testutil"
)

// TestMain isolates every CLI test from a developer's real data root so the
// default config lookup stays deterministic.
func TestMain(m *testing.M) {
	dir, err := os.MkdirTemp("", "omf-cli-test-")
	if err != nil {
		panic(err)
	}
	_ = os.Setenv(paths.HomeEnv, dir)
	code := m.Run()
	_ = os.RemoveAll(dir)
	os.Exit(code)
}

func testOptions(args ...string) (appcli.RunOptions, *bytes.Buffer, *bytes.Buffer) {
	stdout := &bytes.Buffer{}
	stderr := &bytes.Buffer{}
	return appcli.RunOptions{
		Args:   append([]string{"one-more-ffmpeg"}, args...),
		Stdout: stdout,
		Stderr: stderr,
		Version: buildinfo.Info{
			Version:   "0.1.0-test",
			Commit:    "testcommit",
			BuildTime: "2026-11-10T00:00:00Z",
			GoVersion: "go1.27.3",
			OS:        "windows",
			Arch:      "amd64",
		},
	}, stdout, stderr
}

func TestVersionJSON(t *testing.T) {
	opts, stdout, _ := testOptions("version", "--json")
	code := appcli.Run(t.Context(), opts)
	require.Equal(t, 0, code)

	var result model.Result
	require.NoError(t, json.Unmarshal(stdout.Bytes(), &result))
	require.Equal(t, model.ResultSchema, result.Schema)
	require.True(t, result.OK)
	require.Equal(t, "version", result.Command)
	data, ok := result.Data.(map[string]any)
	require.True(t, ok)
	require.Equal(t, model.VersionSchema, data["schema"])
	require.Equal(t, "0.1.0-test", data["version"])
}

func TestDetectJSONNoSources(t *testing.T) {
	opts, stdout, _ := testOptions("detect", "--json", "--no-path", "--no-env", "--no-common", "--no-validate")
	code := appcli.Run(t.Context(), opts)
	require.Equal(t, 0, code)

	var result model.Result
	require.NoError(t, json.Unmarshal(stdout.Bytes(), &result))
	require.Equal(t, "detect", result.Command)
	data, ok := result.Data.(map[string]any)
	require.True(t, ok)
	require.Equal(t, model.DetectSchema, data["schema"])
	require.NotContains(t, data, "placeholder")
	require.Empty(t, data["installations"])
	require.Empty(t, data["errors"])
}

func TestJSONFlagBeforeCommand(t *testing.T) {
	opts, stdout, _ := testOptions("--json", "version")
	code := appcli.Run(t.Context(), opts)
	require.Equal(t, 0, code)

	var result model.Result
	require.NoError(t, json.Unmarshal(stdout.Bytes(), &result))
	require.True(t, result.OK)
	require.Equal(t, "version", result.Command)
}

func TestJSONEqualsOneOnError(t *testing.T) {
	missing := filepath.Join(t.TempDir(), "missing.toml")
	opts, stdout, _ := testOptions("--json=1", "--config", missing, "version")
	code := appcli.Run(t.Context(), opts)
	require.Equal(t, 2, code)

	var obj model.ErrorObject
	require.NoError(t, json.Unmarshal(stdout.Bytes(), &obj))
	require.False(t, obj.OK)
	require.Equal(t, "OMF-E7007", obj.Code)
}

func TestJSONFalseKeepsHumanOutput(t *testing.T) {
	opts, stdout, _ := testOptions("--json=false", "version")
	code := appcli.Run(t.Context(), opts)
	require.Equal(t, 0, code)
	require.NotContains(t, stdout.String(), `"schema"`)
	require.Contains(t, stdout.String(), "OneMoreFFmpeg")
}

func TestUsageErrorJSON(t *testing.T) {
	opts, stdout, _ := testOptions("version", "--bogus", "--json")
	code := appcli.Run(t.Context(), opts)
	require.Equal(t, 2, code)
	require.NotContains(t, stdout.String(), "Incorrect Usage")

	var obj model.ErrorObject
	require.NoError(t, json.Unmarshal(stdout.Bytes(), &obj))
	require.False(t, obj.OK)
	require.Equal(t, "OMF-E7001", obj.Code)
}

func TestUnknownCommandIsUsageError(t *testing.T) {
	opts, stdout, _ := testOptions("bogus", "--json")
	code := appcli.Run(t.Context(), opts)
	require.Equal(t, 2, code)

	var obj model.ErrorObject
	require.NoError(t, json.Unmarshal(stdout.Bytes(), &obj))
	require.Equal(t, "OMF-E7001", obj.Code)
}

func TestExtraPositionalArgumentsRejected(t *testing.T) {
	for _, args := range [][]string{
		{"version", "extra", "--json"},
		{"detect", "--json", "--no-path", "--no-env", "--no-common", "--no-validate", "oops"},
		{"capabilities", "--json", "oops"},
	} {
		opts, stdout, _ := testOptions(args...)
		code := appcli.Run(t.Context(), opts)
		require.Equal(t, 2, code, args)

		var obj model.ErrorObject
		require.NoError(t, json.Unmarshal(stdout.Bytes(), &obj), args)
		require.Equal(t, "OMF-E7001", obj.Code, args)
	}
}

func TestValidateRejectsNoValidateAndDiscoveryFlags(t *testing.T) {
	cases := [][]string{
		{"validate", "--dir", t.TempDir(), "--no-validate", "--json"},
		{"validate", "--installation-id", "inst-x", "--scan", "--json"},
		{"validate", "--installation-id", "inst-x", "--roots", t.TempDir(), "--json"},
		{"validate", "--installation-id", "inst-x", "--recursive", "--json"},
	}
	for _, args := range cases {
		opts, stdout, _ := testOptions(args...)
		code := appcli.Run(t.Context(), opts)
		require.Equal(t, 2, code, args)

		var obj model.ErrorObject
		require.NoError(t, json.Unmarshal(stdout.Bytes(), &obj), args)
		require.Equal(t, "OMF-E7001", obj.Code, args)
	}
}

func TestCapabilitiesHelpHidesNoValidate(t *testing.T) {
	opts, stdout, _ := testOptions("capabilities", "--help")
	code := appcli.Run(t.Context(), opts)
	require.Equal(t, 0, code)
	require.NotContains(t, stdout.String(), "--no-validate")
}

func TestProbeTimeoutMustNotExceedTimeout(t *testing.T) {
	opts, stdout, _ := testOptions("detect", "--timeout", "10", "--probe-timeout", "20", "--json")
	code := appcli.Run(t.Context(), opts)
	require.Equal(t, 2, code)

	var obj model.ErrorObject
	require.NoError(t, json.Unmarshal(stdout.Bytes(), &obj))
	require.Equal(t, "OMF-E7005", obj.Code)
}

func TestTimeoutOverflowRejected(t *testing.T) {
	opts, stdout, _ := testOptions("detect", "--timeout", "10000000000", "--json")
	code := appcli.Run(t.Context(), opts)
	require.Equal(t, 2, code)

	var obj model.ErrorObject
	require.NoError(t, json.Unmarshal(stdout.Bytes(), &obj))
	require.Equal(t, "OMF-E7005", obj.Code)
}

func TestIncludeFlagsRequireScan(t *testing.T) {
	opts, stdout, _ := testOptions("detect", "--include-network", "--json")
	code := appcli.Run(t.Context(), opts)
	require.Equal(t, 2, code)

	var obj model.ErrorObject
	require.NoError(t, json.Unmarshal(stdout.Bytes(), &obj))
	require.Equal(t, "OMF-E7001", obj.Code)
}

func TestDefaultConfigAtDataRootIsLoaded(t *testing.T) {
	root := t.TempDir()
	t.Setenv(paths.HomeEnv, root)
	body := "schema = \"onemoreffmpeg.config/v1\"\n[log]\nlevel = \"bogus\"\n"
	require.NoError(t, os.WriteFile(filepath.Join(root, "config.toml"), []byte(body), 0o644))

	opts, stdout, _ := testOptions("version", "--json")
	code := appcli.Run(t.Context(), opts)
	require.Equal(t, 2, code)

	var obj model.ErrorObject
	require.NoError(t, json.Unmarshal(stdout.Bytes(), &obj))
	require.Equal(t, "OMF-E7005", obj.Code)
}

func TestMissingDefaultConfigIsIgnored(t *testing.T) {
	t.Setenv(paths.HomeEnv, t.TempDir())
	opts, stdout, _ := testOptions("version", "--json")
	code := appcli.Run(t.Context(), opts)
	require.Equal(t, 0, code)
	require.True(t, json.Valid(stdout.Bytes()))
}

func TestExplicitEmptyConfigUsesDefaults(t *testing.T) {
	t.Setenv(paths.HomeEnv, "relative-root")
	opts, stdout, _ := testOptions("--config", "", "version", "--json")
	code := appcli.Run(t.Context(), opts)
	require.Equal(t, 0, code)
	require.True(t, json.Valid(stdout.Bytes()))
}

func TestRelativeDataRootOverrideIsReported(t *testing.T) {
	t.Setenv(paths.HomeEnv, "relative-root")
	opts, stdout, _ := testOptions("version", "--json")
	code := appcli.Run(t.Context(), opts)
	require.Equal(t, 2, code)

	var obj model.ErrorObject
	require.NoError(t, json.Unmarshal(stdout.Bytes(), &obj))
	require.Equal(t, "OMF-E7007", obj.Code)
}

func TestCapabilitiesProbeTimeoutIsIndependentOfDetectBudget(t *testing.T) {
	opts, stdout, _ := testOptions("capabilities", "--dir", filepath.Join(t.TempDir(), "missing"),
		"--probe-timeout", "30", "--json")
	code := appcli.Run(t.Context(), opts)
	require.Equal(t, 1, code)

	var obj model.ErrorObject
	require.NoError(t, json.Unmarshal(stdout.Bytes(), &obj))
	require.Equal(t, "OMF-E1001", obj.Code)
}

func TestEnvProxyOverridesConfigFile(t *testing.T) {
	root := t.TempDir()
	t.Setenv(paths.HomeEnv, root)
	cfgPath := filepath.Join(root, "config.toml")
	// Config sets a valid proxy; ONE_MORE_FFMPEG_PROXY sets an invalid scheme.
	// If env correctly takes precedence over config.toml, resolve must reject
	// the env proxy with OMF-E7005 instead of keeping the config.toml proxy.
	body := "schema = \"onemoreffmpeg.config/v1\"\n[network]\nproxy = \"http://127.0.0.1:7890\"\n"
	require.NoError(t, os.WriteFile(cfgPath, []byte(body), 0o644))
	t.Setenv("ONE_MORE_FFMPEG_PROXY", "ftp://invalid.proxy:21")

	opts, stdout, _ := testOptions("--config", cfgPath, "resolve", "--json")
	code := appcli.Run(t.Context(), opts)
	require.Equal(t, 2, code)

	var obj model.ErrorObject
	require.NoError(t, json.Unmarshal(stdout.Bytes(), &obj))
	require.Equal(t, "OMF-E7005", obj.Code)
}

func TestCapabilitiesRejectsRelativeCacheDir(t *testing.T) {
	fake := testutil.NewFakeFFmpeg(t)
	setCapabilityEnv(t, fake)
	opts, stdout, _ := testOptions("capabilities", "--dir", fake.Dir,
		"--cache-dir", "relative-cache", "--json")
	code := appcli.Run(t.Context(), opts)
	require.Equal(t, 2, code)

	var obj model.ErrorObject
	require.NoError(t, json.Unmarshal(stdout.Bytes(), &obj))
	require.Equal(t, "OMF-E7001", obj.Code)
}

func TestProviderListJSON(t *testing.T) {
	opts, stdout, _ := testOptions("provider", "list", "--json")
	code := appcli.Run(t.Context(), opts)
	require.Equal(t, 0, code)

	var result model.Result
	require.NoError(t, json.Unmarshal(stdout.Bytes(), &result))
	require.Equal(t, "provider.list", result.Command)
	data, ok := result.Data.(map[string]any)
	require.True(t, ok)
	require.Equal(t, model.ProviderListSchema, data["schema"])

	providers, ok := data["providers"].([]any)
	require.True(t, ok)
	// The official FFmpeg-Builds provider is available by default; custom
	// providers can be added on top.
	require.Len(t, providers, 1)
	require.Equal(t, "official", providers[0].(map[string]any)["id"])
}

func TestProviderUnknownSubcommand(t *testing.T) {
	opts, stdout, _ := testOptions("provider", "bogus", "--json")
	code := appcli.Run(t.Context(), opts)
	require.Equal(t, 2, code)

	var obj model.ErrorObject
	require.NoError(t, json.Unmarshal(stdout.Bytes(), &obj))
	require.Equal(t, "OMF-E7001", obj.Code)
}

func TestProviderListRejectsExtraArgs(t *testing.T) {
	opts, stdout, _ := testOptions("provider", "list", "extra", "--json")
	code := appcli.Run(t.Context(), opts)
	require.Equal(t, 2, code)

	var obj model.ErrorObject
	require.NoError(t, json.Unmarshal(stdout.Bytes(), &obj))
	require.Equal(t, "OMF-E7001", obj.Code)
}

func TestRootsRequireScan(t *testing.T) {
	opts, stdout, _ := testOptions("detect", "--roots", "/tmp", "--json")
	code := appcli.Run(t.Context(), opts)
	require.Equal(t, 2, code)

	var obj model.ErrorObject
	require.NoError(t, json.Unmarshal(stdout.Bytes(), &obj))
	require.Equal(t, "OMF-E7001", obj.Code)
}

func TestValidateRejectsMultipleTargetsAndNoFFmpegFound(t *testing.T) {
	opts, stdout, _ := testOptions("validate", "--dir", t.TempDir(), "--installation-id", "inst-x", "--json")
	code := appcli.Run(t.Context(), opts)
	require.Equal(t, 2, code)

	var obj model.ErrorObject
	require.NoError(t, json.Unmarshal(stdout.Bytes(), &obj))
	require.Equal(t, "OMF-E7001", obj.Code)

	opts, stdout, _ = testOptions("validate", "--no-path", "--no-env", "--no-common", "--json")
	code = appcli.Run(t.Context(), opts)
	require.Equal(t, 1, code)
	require.NoError(t, json.Unmarshal(stdout.Bytes(), &obj))
	require.Equal(t, "OMF-E1002", obj.Code)
}

func TestHelp(t *testing.T) {
	opts, stdout, _ := testOptions("--help")
	code := appcli.Run(t.Context(), opts)
	require.Equal(t, 0, code)
	require.Contains(t, stdout.String(), "one-more-ffmpeg")
}

func TestMissingConfigJSONError(t *testing.T) {
	missing := filepath.Join(t.TempDir(), "missing.toml")
	opts, stdout, _ := testOptions("--config", missing, "version", "--json")
	code := appcli.Run(t.Context(), opts)
	require.Equal(t, 2, code)

	var obj model.ErrorObject
	require.NoError(t, json.Unmarshal(stdout.Bytes(), &obj))
	require.Equal(t, model.ErrorSchema, obj.Schema)
	require.False(t, obj.OK)
	require.Equal(t, "OMF-E7007", obj.Code)
}

func TestCapabilitiesRejectsMultipleTargetsAndNoFFmpegFound(t *testing.T) {
	opts, stdout, _ := testOptions("capabilities", "--dir", t.TempDir(), "--installation-id", "inst-x", "--json")
	code := appcli.Run(t.Context(), opts)
	require.Equal(t, 2, code)

	var obj model.ErrorObject
	require.NoError(t, json.Unmarshal(stdout.Bytes(), &obj))
	require.Equal(t, "OMF-E7001", obj.Code)

	opts, stdout, _ = testOptions("capabilities", "--no-path", "--no-env", "--no-common", "--json")
	code = appcli.Run(t.Context(), opts)
	require.Equal(t, 1, code)
	require.NoError(t, json.Unmarshal(stdout.Bytes(), &obj))
	require.Equal(t, "OMF-E1002", obj.Code)
}

func TestCapabilitiesOnlyReturnsSingleList(t *testing.T) {
	fake := testutil.NewFakeFFmpeg(t)
	setCapabilityEnv(t, fake)

	opts, stdout, _ := testOptions(
		"capabilities",
		"--dir", fake.Dir,
		"--only", "encoders",
		"--no-cache",
		"--json",
	)
	code := appcli.Run(t.Context(), opts)
	require.Equal(t, 0, code)

	var object map[string]any
	require.NoError(t, json.Unmarshal(stdout.Bytes(), &object))
	data := object["data"].(map[string]any)
	require.Equal(t, "onemoreffmpeg.capability-list/v1", data["schema"])
	require.Equal(t, "encoders", data["kind"])
	require.NotEmpty(t, data["entries"])
	require.NotContains(t, data, "muxers")
	require.NotContains(t, data, "decoders")
}

func TestCapabilitiesNoValidateRejected(t *testing.T) {
	opts, stdout, _ := testOptions("capabilities", "--dir", t.TempDir(), "--no-validate", "--json")
	code := appcli.Run(t.Context(), opts)
	require.Equal(t, 2, code)

	var obj model.ErrorObject
	require.NoError(t, json.Unmarshal(stdout.Bytes(), &obj))
	require.Equal(t, "OMF-E7001", obj.Code)
}

func TestCapabilitiesHappyPath(t *testing.T) {
	fake := testutil.NewFakeFFmpeg(t)
	setCapabilityEnv(t, fake)

	opts, stdout, _ := testOptions(
		"capabilities",
		"--dir", fake.Dir,
		"--no-cache",
		"--no-path", "--no-env", "--no-common",
		"--json",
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
		args = append(args, "--json")
		opts, stdout, _ := testOptions(args...)
		code := appcli.Run(t.Context(), opts)
		require.Equal(t, 2, code, extra)

		var obj model.ErrorObject
		require.NoError(t, json.Unmarshal(stdout.Bytes(), &obj))
		require.Equal(t, "OMF-E7001", obj.Code)
	}
}

func TestJSONRejectsHelpAliasAndBoolFlagEquals(t *testing.T) {
	for _, args := range [][]string{
		{"--json", "h"},
		{"--json", "provider", "h"},
		{"--json", "--help=true"},
		{"--json", "-h=1"},
		{"--json", "--in-detail-usage=true"},
		{"--json", "--usage"},
		{"--json", "capabilities", "--usage"},
	} {
		opts, stdout, _ := testOptions(args...)
		code := appcli.Run(t.Context(), opts)
		require.Equal(t, 1, code, args)

		var obj model.ErrorObject
		require.NoError(t, json.Unmarshal(stdout.Bytes(), &obj), "stdout must be valid JSON: %s", stdout.String())
		require.Equal(t, "OMF-E1001", obj.Code, args)
	}
}

func TestPerCommandHelpAndUsageScoping(t *testing.T) {
	// 1. Global --usage and --in-detail-usage return full overview.
	for _, flag := range []string{"--usage", "--in-detail-usage"} {
		opts, stdout, _ := testOptions(flag)
		code := appcli.Run(t.Context(), opts)
		require.Equal(t, 0, code)
		require.Contains(t, stdout.String(), "OneMoreFFmpeg - detailed usage")
		require.Contains(t, stdout.String(), "DISCOVERY & CAPABILITIES")
		require.Contains(t, stdout.String(), "PROVIDERS / DOWNLOAD / INSTALL")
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
	opts, stdout, _ := testOptions("--json", "preflight", "--input", "--usage")
	require.Equal(t, 1, appcli.Run(t.Context(), opts))
	var obj model.ErrorObject
	require.NoError(t, json.Unmarshal(stdout.Bytes(), &obj))
	require.Equal(t, "OMF-E1001", obj.Code)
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
		Args:    []string{"one-more-ffmpeg", "version", "--json"},
		Stdout:  brokenPipeWriter{},
		Stderr:  stderrJSON,
		Version: opts.Version,
	})
	require.Equal(t, 0, codeJSON, stderrJSON.String())
	require.Empty(t, stderrJSON.String())
}

func setCapabilityEnv(t *testing.T, fake *testutil.FakeFFmpeg) {
	t.Helper()
	for _, pair := range fake.CapabilityEnv() {
		key, value, ok := strings.Cut(pair, "=")
		if !ok {
			continue
		}
		t.Setenv(key, value)
	}
}
