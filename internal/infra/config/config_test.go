package config_test

import (
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"

	apperrors "github.com/FroyoCatqwq/OneMoreFFmpeg/internal/core/errors"
	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/infra/config"
)

func TestParseValidConfig(t *testing.T) {
	cfg, err := config.Parse(strings.NewReader(`
schema = "onemoreffmpeg.config/v1"

[log]
level = "debug"
json = true
color = "never"
`))
	require.NoError(t, err)
	require.Equal(t, config.SchemaVersion, cfg.Schema)
	require.Equal(t, "debug", cfg.Log.Level)
	require.True(t, cfg.Log.JSON)
	require.Equal(t, "never", cfg.Log.Color)
}

func TestRejectUnknownKey(t *testing.T) {
	_, err := config.Parse(strings.NewReader(`
schema = "onemoreffmpeg.config/v1"
unknown = true
`))
	typed, ok := apperrors.As(err)
	require.True(t, ok)
	require.Equal(t, apperrors.E7004, typed.Code)
}

func TestRejectSyntaxError(t *testing.T) {
	_, err := config.Parse(strings.NewReader(`
schema = "onemoreffmpeg.config/v1"
[log
level = "info"
`))
	typed, ok := apperrors.As(err)
	require.True(t, ok)
	require.Equal(t, apperrors.E7002, typed.Code)
}

func TestRejectDuplicateKey(t *testing.T) {
	_, err := config.Parse(strings.NewReader(`
schema = "onemoreffmpeg.config/v1"
schema = "onemoreffmpeg.config/v1"
`))
	typed, ok := apperrors.As(err)
	require.True(t, ok)
	require.Equal(t, apperrors.E7002, typed.Code)
}

func TestRejectSchemaMismatch(t *testing.T) {
	_, err := config.Parse(strings.NewReader(`schema = "wrong/v1"`))
	typed, ok := apperrors.As(err)
	require.True(t, ok)
	require.Equal(t, apperrors.E7003, typed.Code)
}

func TestRejectMissingSchema(t *testing.T) {
	_, err := config.Parse(strings.NewReader(`
[log]
level = "info"
`))
	typed, ok := apperrors.As(err)
	require.True(t, ok)
	require.Equal(t, apperrors.E7003, typed.Code)
}

func TestLoadRejectsDirectory(t *testing.T) {
	_, err := config.Load(t.TempDir())
	typed, ok := apperrors.As(err)
	require.True(t, ok)
	require.Equal(t, apperrors.E7007, typed.Code)
}

func TestRejectTypeMismatch(t *testing.T) {
	_, err := config.Parse(strings.NewReader(`
schema = "onemoreffmpeg.config/v1"

[log]
level = 123
`))
	typed, ok := apperrors.As(err)
	require.True(t, ok)
	require.Equal(t, apperrors.E7005, typed.Code)
}

func repoRoot(t *testing.T) string {
	t.Helper()
	dir, err := os.Getwd()
	require.NoError(t, err)
	for {
		if _, err := os.Stat(filepath.Join(dir, "go.mod")); err == nil {
			return dir
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			t.Fatalf("could not locate go.mod above %s", dir)
		}
		dir = parent
	}
}

func TestExampleConfigParses(t *testing.T) {
	_, err := config.Load(filepath.Join(repoRoot(t), "config.example.toml"))
	require.NoError(t, err)
}

func TestDefaultsForNetworkAndDownload(t *testing.T) {
	cfg, err := config.Parse(strings.NewReader(`schema = "onemoreffmpeg.config/v1"`))
	require.NoError(t, err)
	require.Equal(t, "30s", cfg.Network.Timeout)
	require.Equal(t, 3, cfg.Network.MaxAttempts)
	require.Equal(t, "https://api.github.com", cfg.Network.GitHubAPI)
	require.Empty(t, cfg.Network.Proxy)
	require.Equal(t, "auto", cfg.Network.GitHubMirror)
	require.Equal(t, int64(512<<20), cfg.Download.MaxBytes)
	require.Equal(t, 5, cfg.Download.MaxRedirects)
	require.Empty(t, cfg.Download.Dir)
}

func TestParseNetworkAndDownloadSections(t *testing.T) {
	root := "/"
	if runtime.GOOS == "windows" {
		root = `C:\`
	}
	dir := filepath.Join(root, "tmp", "omf-downloads")
	body := fmt.Sprintf(`
schema = "onemoreffmpeg.config/v1"

[network]
timeout = "45s"
max_attempts = 5
github_api = "https://github.example.invalid/api/v3"
proxy = "socks5://127.0.0.1:1080"
github_mirror = "gh-proxy"

[download]
max_bytes = 1048576
max_redirects = 2
dir = '%s'
`, dir)
	cfg, err := config.Parse(strings.NewReader(body))
	require.NoError(t, err)
	require.Equal(t, "45s", cfg.Network.Timeout)
	require.Equal(t, 5, cfg.Network.MaxAttempts)
	require.Equal(t, "https://github.example.invalid/api/v3", cfg.Network.GitHubAPI)
	require.Equal(t, "socks5://127.0.0.1:1080", cfg.Network.Proxy)
	require.Equal(t, "gh-proxy", cfg.Network.GitHubMirror)
	require.Equal(t, int64(1048576), cfg.Download.MaxBytes)
	require.Equal(t, 2, cfg.Download.MaxRedirects)
	require.Equal(t, dir, cfg.Download.Dir)
}

func TestRejectInvalidNetworkSettings(t *testing.T) {
	cases := []string{
		`
schema = "onemoreffmpeg.config/v1"
[network]
timeout = "soon"
`,
		`
schema = "onemoreffmpeg.config/v1"
[network]
timeout = "0s"
`,
		`
schema = "onemoreffmpeg.config/v1"
[network]
max_attempts = 0
`,
		`
schema = "onemoreffmpeg.config/v1"
[network]
max_attempts = 11
`,
		`
schema = "onemoreffmpeg.config/v1"
[network]
github_api = "http://api.github.com"
`,
		`
schema = "onemoreffmpeg.config/v1"
[network]
github_api = "https://"
`,
		`
schema = "onemoreffmpeg.config/v1"
[network]
proxy = "ftp://127.0.0.1:21"
`,
		`
schema = "onemoreffmpeg.config/v1"
[network]
github_mirror = "http://insecure.mirror.example"
`,
	}
	for _, body := range cases {
		_, err := config.Parse(strings.NewReader(body))
		typed, ok := apperrors.As(err)
		require.True(t, ok, body)
		require.Equal(t, apperrors.E7005, typed.Code, body)
	}
}

func TestAllowsLoopbackHTTPGitHubAPI(t *testing.T) {
	for _, api := range []string{"http://localhost:8080", "http://127.0.0.1:8080/api", "http://[::1]:8080"} {
		body := fmt.Sprintf("schema = \"onemoreffmpeg.config/v1\"\n[network]\ngithub_api = %q\n", api)
		_, err := config.Parse(strings.NewReader(body))
		require.NoError(t, err, api)
	}
}

func TestRejectInvalidDownloadSettings(t *testing.T) {
	cases := []string{
		`
schema = "onemoreffmpeg.config/v1"
[download]
max_bytes = 0
`,
		`
schema = "onemoreffmpeg.config/v1"
[download]
max_bytes = -1
`,
		`
schema = "onemoreffmpeg.config/v1"
[download]
max_redirects = -1
`,
		`
schema = "onemoreffmpeg.config/v1"
[download]
max_redirects = 21
`,
		`
schema = "onemoreffmpeg.config/v1"
[download]
dir = "relative/downloads"
`,
		`
schema = "onemoreffmpeg.config/v1"
[download]
max_bytes = "big"
`,
		`
schema = "onemoreffmpeg.config/v1"
[download]
min_speed_kib = -1
`,
		`
schema = "onemoreffmpeg.config/v1"
[download]
min_speed_kib = 2000000
`,
	}
	for _, body := range cases {
		_, err := config.Parse(strings.NewReader(body))
		typed, ok := apperrors.As(err)
		require.True(t, ok, body)
		require.Equal(t, apperrors.E7005, typed.Code, body)
	}
}

func TestLoadOptionalMissingFileUsesDefaults(t *testing.T) {
	cfg, err := config.LoadOptional(filepath.Join(t.TempDir(), "missing.toml"))
	require.NoError(t, err)
	require.Equal(t, "30s", cfg.Network.Timeout)
	require.Equal(t, 3, cfg.Network.MaxAttempts)
}

func TestLoadOptionalDirectoryFails(t *testing.T) {
	_, err := config.LoadOptional(t.TempDir())
	typed, ok := apperrors.As(err)
	require.True(t, ok)
	require.Equal(t, apperrors.E7007, typed.Code)
}

func TestExampleConfigHasUsableDownloadSettings(t *testing.T) {
	cfg, err := config.Load(filepath.Join(repoRoot(t), "config.example.toml"))
	require.NoError(t, err)
	if cfg.Download.Dir != "" {
		require.True(t, filepath.IsAbs(cfg.Download.Dir), "example dir must be absolute")
	}
	require.Positive(t, cfg.Download.MaxBytes)
	require.GreaterOrEqual(t, cfg.Download.MaxRedirects, 0)
}

func TestRejectInvalidLevel(t *testing.T) {
	_, err := config.Parse(strings.NewReader(`
schema = "onemoreffmpeg.config/v1"

[log]
level = "verbose"
`))
	typed, ok := apperrors.As(err)
	require.True(t, ok)
	require.Equal(t, apperrors.E7005, typed.Code)
}

func TestParseV13SectionsAndDefaults(t *testing.T) {
	root := "/"
	if runtime.GOOS == "windows" {
		root = `C:\`
	}
	cacheDir := filepath.Join(root, "tmp", "omf-cache")
	body := fmt.Sprintf(`
schema = "onemoreffmpeg.config/v1"

[output]
compact = true

[network]
http3 = false

[cache]
dir = '%s'
enabled = false

[capabilities]
probe_timeout = "15s"
concurrency = 6

[preflight]
timeout = "12s"
max_parallel = 4
verify_play = true
subtitle_mode = "both"
subtitle_format = "pgs"
chunk_size_mib = 8
no_hardware = true

[preflight.smb]
max_rtt_ms = 220
max_jitter_ms = 90
min_mbps = 12.5

[update]
channel = "prerelease"
refresh_completions = false
`, cacheDir)
	cfg, err := config.Parse(strings.NewReader(body))
	require.NoError(t, err)
	require.True(t, cfg.Output.Compact)
	require.False(t, cfg.Network.HTTP3Enabled())
	require.Equal(t, cacheDir, cfg.Cache.Dir)
	require.False(t, cfg.Cache.IsEnabled())
	require.Equal(t, "15s", cfg.Capabilities.ProbeTimeout)
	require.Equal(t, 6, cfg.Capabilities.Concurrency)
	require.Equal(t, "12s", cfg.Preflight.Timeout)
	require.Equal(t, 4, cfg.Preflight.MaxParallel)
	require.True(t, cfg.Preflight.VerifyPlay)
	require.Equal(t, "both", cfg.Preflight.SubtitleMode)
	require.Equal(t, "pgs", cfg.Preflight.SubtitleFormat)
	require.Equal(t, 8, cfg.Preflight.ChunkSizeMiB)
	require.True(t, cfg.Preflight.NoHardware)
	require.InDelta(t, 220, cfg.Preflight.SMB.MaxRTTMs, 0.01)
	require.InDelta(t, 90, cfg.Preflight.SMB.MaxJitterMs, 0.01)
	require.InDelta(t, 12.5, cfg.Preflight.SMB.MinMBps, 0.01)
	require.Equal(t, "prerelease", cfg.Update.Channel)
	require.False(t, cfg.Update.ShouldRefreshCompletions())
}

func TestRejectInvalidV13Sections(t *testing.T) {
	cases := []string{
		"schema = \"onemoreffmpeg.config/v1\"\n[cache]\ndir = \"relative/cache\"\n",
		"schema = \"onemoreffmpeg.config/v1\"\n[capabilities]\nprobe_timeout = \"200ms\"\n",
		"schema = \"onemoreffmpeg.config/v1\"\n[capabilities]\nconcurrency = 99\n",
		"schema = \"onemoreffmpeg.config/v1\"\n[preflight]\ntimeout = \"5m\"\n",
		"schema = \"onemoreffmpeg.config/v1\"\n[preflight]\nmax_parallel = 64\n",
		"schema = \"onemoreffmpeg.config/v1\"\n[preflight]\nsubtitle_mode = \"magic\"\n",
		"schema = \"onemoreffmpeg.config/v1\"\n[preflight]\nsubtitle_format = \"pdf\"\n",
		"schema = \"onemoreffmpeg.config/v1\"\n[preflight]\nchunk_size_mib = 128\n",
		"schema = \"onemoreffmpeg.config/v1\"\n[preflight.smb]\nmax_rtt_ms = -1\n",
		"schema = \"onemoreffmpeg.config/v1\"\n[update]\nchannel = \"nightly\"\n",
	}
	for _, body := range cases {
		_, err := config.Parse(strings.NewReader(body))
		typed, ok := apperrors.As(err)
		require.True(t, ok, body)
		require.Equal(t, apperrors.E7005, typed.Code, body)
	}
	// Security boundary: allow_nonfree must still be rejected as an unknown key.
	_, err := config.Parse(strings.NewReader("schema = \"onemoreffmpeg.config/v1\"\n[download]\nallow_nonfree = true\n"))
	typed, ok := apperrors.As(err)
	require.True(t, ok)
	require.Equal(t, apperrors.E7004, typed.Code)
}
