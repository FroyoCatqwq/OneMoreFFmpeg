package cli_test

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	appcli "github.com/FroyoCatqwq/OneMoreFFmpeg/internal/cli"
	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/core/buildinfo"
	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/core/model"
	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/infra/paths"
	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/testutil"
	"github.com/stretchr/testify/require"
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
	// Built-in providers: official (Windows/Linux default) and martin-riedl (macOS default, Linux optional).
	require.Len(t, providers, 2)
	require.Equal(t, "official", providers[0].(map[string]any)["id"])
	require.Equal(t, "martin-riedl", providers[1].(map[string]any)["id"])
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
