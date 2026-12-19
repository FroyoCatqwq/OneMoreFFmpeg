package cli_test

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"testing"

	"github.com/stretchr/testify/require"

	appcli "github.com/FroyoCatqwq/OneMoreFFmpeg/internal/cli"
	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/core/buildinfo"
	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/core/model"
	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/testutil"
)

func testUpdateAssetName(version string) string {
	switch runtime.GOOS + "/" + runtime.GOARCH {
	case "windows/amd64":
		return "one-more-ffmpeg-v" + version + "-windows-amd64.exe"
	case "linux/amd64":
		return "one-more-ffmpeg-v" + version + "-linux-amd64"
	case "linux/arm64":
		return "one-more-ffmpeg-v" + version + "-linux-arm64"
	case "darwin/arm64":
		return "one-more-ffmpeg-v" + version + "-darwin-arm64"
	default:
		return "one-more-ffmpeg-v" + version + "-linux-amd64"
	}
}

func TestUpdateCLIChannelAndPrereleaseFlags(t *testing.T) {
	digest := sha256.Sum256([]byte("preview-bin"))
	sum := hex.EncodeToString(digest[:])
	preName := testUpdateAssetName("1.2.14-pre2")
	api := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`[
			{"tag_name":"v1.2.14-pre2","draft":false,"prerelease":true,"assets":[{"name":"` + preName + `","digest":"sha256:` + sum + `","browser_download_url":"https://example.invalid/pre2"}]},
			{"tag_name":"v1.2.13","draft":false,"prerelease":false,"assets":[]}
		]`))
	}))
	defer api.Close()

	cfgDir := t.TempDir()
	cfgPath := filepath.Join(cfgDir, "config.toml")
	require.NoError(t, os.WriteFile(cfgPath, []byte(
		"schema = \"onemoreffmpeg.config/v1\"\n[network]\ngithub_api = \""+api.URL+"\"\n",
	), 0o600))

	// 1) Stable build default check ignores prerelease.
	opts, out, _ := testOptions("--config", cfgPath, "update", "--output-format", "json", "--detail", "full")
	opts.Version = buildinfo.Info{Version: "1.2.13"}
	require.Equal(t, 0, appcli.Run(t.Context(), opts))
	var env map[string]any
	require.NoError(t, json.Unmarshal(out.Bytes(), &env))
	data := env["data"].(map[string]any)
	require.Equal(t, "omf.update/v2", env["schema"])
	require.Equal(t, "stable", data["channel"])
	require.Equal(t, false, data["update_available"])

	// 2) Stable build with --prerelease discovers v1.2.14-pre2.
	optsPre, outPre, _ := testOptions("--config", cfgPath, "update", "--prerelease", "--output-format", "json", "--detail", "full")
	optsPre.Version = buildinfo.Info{Version: "1.2.13"}
	require.Equal(t, 0, appcli.Run(t.Context(), optsPre))
	env = nil
	require.NoError(t, json.Unmarshal(outPre.Bytes(), &env))
	data = env["data"].(map[string]any)
	require.Equal(t, "prerelease", data["channel"])
	require.Equal(t, true, data["update_available"])
	require.Equal(t, true, data["prerelease"])
	require.Equal(t, "1.2.14-pre2", data["latest_version"])

	// 3) Prerelease build (1.2.14-pre1) automatically follows prerelease channel without flags.
	optsAutoPre, outAutoPre, _ := testOptions("--config", cfgPath, "update", "--output-format", "json", "--detail", "full")
	optsAutoPre.Version = buildinfo.Info{Version: "1.2.14-pre1"}
	require.Equal(t, 0, appcli.Run(t.Context(), optsAutoPre))
	env = nil
	require.NoError(t, json.Unmarshal(outAutoPre.Bytes(), &env))
	data = env["data"].(map[string]any)
	require.Equal(t, "prerelease", data["channel"])
	require.Equal(t, true, data["update_available"])
	require.Equal(t, "1.2.14-pre2", data["latest_version"])

	// 4) Human output shows channel & [prerelease] tag.
	optsHuman, outHuman, _ := testOptions("--config", cfgPath, "update", "--channel", "pre")
	optsHuman.Version = buildinfo.Info{Version: "1.2.13"}
	require.Equal(t, 0, appcli.Run(t.Context(), optsHuman))
	require.Contains(t, outHuman.String(), "channel: prerelease")
	require.Contains(t, outHuman.String(), "1.2.14-pre2 [prerelease]")

	// 5) Flag conflicts & invalid channel errors.
	conflictCases := []struct {
		args []string
		code string
		exit int
	}{
		{[]string{"update", "--prerelease", "--channel", "stable", "--output-format", "json", "--detail", "full"}, "OMF-E1001", 1},
		{[]string{"update", "--recover", "--prerelease", "--output-format", "json", "--detail", "full"}, "OMF-E1001", 1},
		{[]string{"update", "--recover", "--channel", "prerelease", "--output-format", "json", "--detail", "full"}, "OMF-E1001", 1},
		{[]string{"update", "--channel", "nightly", "--output-format", "json", "--detail", "full"}, "OMF-E7005", 2},
	}
	for _, tc := range conflictCases {
		o, b, _ := testOptions(tc.args...)
		require.Equal(t, tc.exit, appcli.Run(t.Context(), o), tc.args)
		var errEnv map[string]any
		require.NoError(t, json.Unmarshal(b.Bytes(), &errEnv))
		require.Equal(t, tc.code, v2ErrCode(errEnv), tc.args)
	}
}

func TestCapabilitiesTopicFormatsAndFormatName(t *testing.T) {
	fake := testutil.NewFakeFFmpeg(t)
	setCapabilityEnv(t, fake)
	t.Setenv("OMF_FAKE_ASSERT_HIDE_BANNER", "1")
	t.Setenv("OMF_FAKE_STDOUT_HELP_FULL", "AVFormatContext AVOptions:\n  -probesize         <int64>      .D......... set probing size (default 5000000)\nAVCodecContext AVOptions:\n  -b                 <int64>      E..VA...... bitrate\n")
	t.Setenv("OMF_FAKE_STDOUT_HELP_MUXER_MP4", "Muxer mp4 [MP4 (MPEG-4 Part 14)]:\n    Default video codec: h264.\nmov/mp4 muxer AVOptions:\n  -brand             <string>     E.......... Override major brand\n")
	t.Setenv("OMF_FAKE_STDOUT_HELP_DEMUXER_MP4", "Demuxer mov,mp4 [QuickTime / MOV]:\n    Common extensions: mov,mp4.\nmov,mp4 AVOptions:\n  -ignore_editlist   <boolean>    .D.V....... Ignore edit list\n")

	// 1) `capabilities topic formats --json`
	opts1, out1, _ := testOptions("capabilities", "topic", "formats", "--dir", fake.Dir, "--no-cache", "--output-format", "json", "--detail", "full")
	require.Equal(t, 0, appcli.Run(t.Context(), opts1))
	var env1 map[string]any
	require.NoError(t, json.Unmarshal(out1.Bytes(), &env1))
	data1 := env1["data"].(map[string]any)
	require.Equal(t, model.CapabilityHelpSchema, data1["schema"])
	require.Equal(t, "formats", data1["topic"])
	require.Equal(t, true, data1["found"])
	require.Equal(t, "https://ffmpeg.org/ffmpeg-formats.html#Format-Options", data1["docs_url"])
	require.Len(t, data1["options"].([]any), 1)

	// 2) `capabilities --help-topic format=mp4 --json`
	opts2, out2, _ := testOptions("capabilities", "--help-topic", "format=mp4", "--dir", fake.Dir, "--no-cache", "--output-format", "json", "--detail", "full")
	require.Equal(t, 0, appcli.Run(t.Context(), opts2))
	var env2 map[string]any
	require.NoError(t, json.Unmarshal(out2.Bytes(), &env2))
	data2 := env2["data"].(map[string]any)
	require.Equal(t, model.CapabilityHelpSchema, data2["schema"])
	require.Equal(t, "format=mp4", data2["topic"])
	require.Equal(t, true, data2["found"])
	require.Equal(t, "https://ffmpeg.org/ffmpeg-formats.html#mp4", data2["docs_url"])
	require.Len(t, data2["options"].([]any), 2)

	// 3) Human output for `capabilities topic formats=mp4`
	opts3, out3, _ := testOptions("capabilities", "topic", "formats=mp4", "--dir", fake.Dir, "--no-cache")
	require.Equal(t, 0, appcli.Run(t.Context(), opts3))
	require.Contains(t, out3.String(), "help format=mp4: found")
	require.Contains(t, out3.String(), "https://ffmpeg.org/ffmpeg-formats.html#mp4")
	require.Contains(t, out3.String(), "-brand")
	require.Contains(t, out3.String(), "-ignore_editlist")
}
