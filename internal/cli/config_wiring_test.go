package cli_test

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"

	appcli "github.com/FroyoCatqwq/OneMoreFFmpeg/internal/cli"
	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/testutil"
)

func TestTOMLConfigOutputCompactAndCLIOverride(t *testing.T) {
	root := t.TempDir()
	t.Setenv("ONE_MORE_FFMPEG_HOME", root)
	cfgBody := "schema = \"onemoreffmpeg.config/v1\"\n\n[output]\ncompact = true\n"
	require.NoError(t, os.WriteFile(filepath.Join(root, "config.toml"), []byte(cfgBody), 0o644))

	opts, stdout, stderr := testOptions("version")
	code := appcli.Run(context.Background(), opts)
	require.Equal(t, 0, code, stderr.String())
	require.NotContains(t, stdout.String(), "\n\n")

	optsOverride, stdout2, stderr2 := testOptions("--compact=false", "version")
	code2 := appcli.Run(context.Background(), optsOverride)
	require.Equal(t, 0, code2, stderr2.String())
	require.Contains(t, stdout2.String(), "OneMoreFFmpeg")
}

func TestTOMLConfigPreflightAndCacheHitTraceLogs(t *testing.T) {
	root := t.TempDir()
	cacheDir := filepath.Join(t.TempDir(), "custom-cache")
	t.Setenv("ONE_MORE_FFMPEG_HOME", root)

	fake := testutil.NewFakeFFmpeg(t)
	t.Setenv("OMF_FAKE_STDOUT_VERSION", "ffmpeg version 7.1-fake\nconfiguration: --enable-gpl\n")
	t.Setenv("OMF_FAKE_STDOUT_LICENSE", "GPL version 3 or later\n")
	t.Setenv("OMF_FAKE_STDOUT_ENCODERS", "Encoders:\n ------\n V..... libx264  libx264 H.264 (codec h264)\n A..... aac  AAC\n")
	t.Setenv("OMF_FAKE_STDOUT_MUXERS", "File formats:\n  E mp4  MP4\n")
	t.Setenv("OMF_FAKE_STDOUT_HELP_MUXER_MP4", "Muxer mp4 [MP4]:\n    Common extensions: mp4.\n    Default video codec: h264.\n    Default audio codec: aac.\n")
	cfgBody := "schema = \"onemoreffmpeg.config/v1\"\n\n" +
		"[cache]\n" +
		"dir = '" + cacheDir + "'\n" +
		"enabled = true\n\n" +
		"[preflight]\n" +
		"verify_play = true\n" +
		"subtitle_mode = \"none\"\n" +
		"no_hardware = true\n" +
		"chunk_size_mib = 2\n\n" +
		"[preflight.smb]\n" +
		"max_rtt_ms = 200\n" +
		"max_jitter_ms = 90\n" +
		"min_mbps = 4\n"
	require.NoError(t, os.WriteFile(filepath.Join(root, "config.toml"), []byte(cfgBody), 0o644))

	// First run: cold cache uses config.toml verify_play=true, subtitle_mode=none, cache.dir.
	opts1, out1, err1 := testOptions("--log-level", "trace", "preflight", "--dir", fake.Dir, "--format", "mp4", "--codecs", "libx264+aac", "--output-format", "json", "--detail", "full")
	code1 := appcli.Run(context.Background(), opts1)
	require.Equal(t, 0, code1, err1.String())

	var env1 struct {
		OK   bool `json:"ok"`
		Data struct {
			CacheHit     bool   `json:"cache_hit"`
			SubtitleMode string `json:"subtitle_mode"`
			FormatProbes []struct {
				Status       string   `json:"status"`
				Verified     bool     `json:"verified"`
				VerifyStages []string `json:"verify_stages"`
			} `json:"format_probes"`
		} `json:"data"`
	}
	require.NoError(t, json.Unmarshal(out1.Bytes(), &env1))
	require.True(t, env1.OK)
	require.False(t, env1.Data.CacheHit)
	require.Len(t, env1.Data.FormatProbes, 1)
	require.True(t, env1.Data.FormatProbes[0].Verified, "out=%s\nerr=%s", out1.String(), err1.String())
	require.Equal(t, []string{"ffprobe", "decode", "ffplay"}, env1.Data.FormatProbes[0].VerifyStages)
	require.Contains(t, err1.String(), "exec ffprobe")
	require.Contains(t, err1.String(), "exec ffplay")

	// Second run: cache hit logs cached ffmpeg, ffprobe, decode, and ffplay steps.
	opts2, out2, err2 := testOptions("--log-level", "trace", "preflight", "--dir", fake.Dir, "--format", "mp4", "--codecs", "libx264+aac", "--output-format", "json", "--detail", "full")
	code2 := appcli.Run(context.Background(), opts2)
	require.Equal(t, 0, code2, err2.String())
	var env2 struct {
		Data struct {
			CacheHit     bool `json:"cache_hit"`
			FormatProbes []struct {
				Verified     bool     `json:"verified"`
				VerifyStages []string `json:"verify_stages"`
			} `json:"format_probes"`
		} `json:"data"`
	}
	require.NoError(t, json.Unmarshal(out2.Bytes(), &env2))
	require.True(t, env2.Data.CacheHit)
	require.True(t, env2.Data.FormatProbes[0].Verified)
	require.Equal(t, []string{"ffprobe", "decode", "ffplay"}, env2.Data.FormatProbes[0].VerifyStages)
	require.Contains(t, err2.String(), "exec ffmpeg (cached)")
	require.Contains(t, err2.String(), "exec ffprobe (cached)")
	require.Contains(t, err2.String(), "exec ffplay (cached)")
}

func TestTOMLConfigCacheDisabledDisablesCaching(t *testing.T) {
	root := t.TempDir()
	cacheDir := filepath.Join(t.TempDir(), "disabled-cache")
	t.Setenv("ONE_MORE_FFMPEG_HOME", root)

	fake := testutil.NewFakeFFmpeg(t)
	setCapabilityEnv(t, fake)
	t.Setenv("OMF_FAKE_STDOUT_ENCODERS", "Encoders:\n ------\n V..... libx264  libx264 H.264 (codec h264)\n")
	cfgBody := "schema = \"onemoreffmpeg.config/v1\"\n\n[cache]\ndir = '" + cacheDir + "'\nenabled = false\n"
	require.NoError(t, os.WriteFile(filepath.Join(root, "config.toml"), []byte(cfgBody), 0o644))

	for range 2 {
		opts, stdout, stderr := testOptions("preflight", "--dir", fake.Dir, "--codec", "libx264", "--no-hardware", "--output-format", "json", "--detail", "full")
		code := appcli.Run(context.Background(), opts)
		require.Equal(t, 0, code, stderr.String())
		var env struct {
			Data struct {
				CacheHit bool `json:"cache_hit"`
			} `json:"data"`
		}
		require.NoError(t, json.Unmarshal(stdout.Bytes(), &env))
		require.False(t, env.Data.CacheHit)
	}
}
