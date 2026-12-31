package cli_test

import (
	"encoding/json"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/cli"
	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/core/contractv2"
	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/testutil"
)

func TestCapabilitiesCheckArgsCLIConcurrentAndJSON(t *testing.T) {
	fake := testutil.NewFakeFFmpeg(t)
	for _, pair := range append(fake.CapabilityEnv(),
		"OMF_FAKE_STDOUT_ENCODERS=Encoders:\n V..... = Video\n A..... = Audio\n ------\n V....D libx264 H.264 encoder\n A....D aac AAC encoder\n",
		"OMF_FAKE_STDOUT_HELP_FILTER_YADIF=Filter yadif\nyadif AVOptions:\n  mode <int> ..FV..... mode\n",
		"OMF_FAKE_STDOUT_HELP_FILTER_CROP=Filter crop\ncrop AVOptions:\n  out_w <string> ..FV..... width\n  out_h <string> ..FV..... height\n",
		"OMF_FAKE_STDOUT_HELP_FILTER_FPS=Filter fps\nfps AVOptions:\n  round <int> ..FV..... round\n     down 2 ..FV..... down\n",
		"OMF_FAKE_STDOUT_HELP_FILTER_ROUND=Unknown filter 'round'.\n",
	) {
		k, v := splitEnvPair(pair)
		t.Setenv(k, v)
	}

	stdout, _, code := runCLICapture(t, []string{
		"one-more-ffmpeg", "capabilities", "check-args",
		"--dir", fake.Dir, "--no-cache", "--static-only", "--output-format", "json", "--detail", "full",
		"--cmd", "ffmpeg -i in.mp4 -c:v libx264 -c:a aac out.mp4",
		"--cmd", "-vf yadif,crop=640:480,round=down",
	})
	require.Equal(t, 0, code, stdout)

	var env map[string]any
	require.NoError(t, json.Unmarshal([]byte(stdout), &env))
	require.Equal(t, true, env["ok"])
	require.Equal(t, "capabilities", env["command"])
	dataMap, ok := env["data"].(map[string]any)
	require.True(t, ok)
	require.Equal(t, contractv2.SchemaCapabilities, env["schema"])
	require.Equal(t, float64(2), dataMap["total"])
	require.Equal(t, float64(1), dataMap["valid"])
	require.Equal(t, float64(1), dataMap["invalid"])

	// Unquoted single-dash partial snippet passes through rewriteCapabilitiesCommonArgs cleanly.
	humanOut, _, code2 := runCLICapture(t, []string{
		"one-more-ffmpeg", "capabilities", "check-args",
		"--dir", fake.Dir, "--no-cache", "--static-only",
		"-vf", "yadif,crop=640:480,round=down",
	})
	require.Equal(t, 0, code2, humanOut)
	require.Contains(t, humanOut, "FAIL")
	require.Contains(t, humanOut, "fps=15:round=down")
}

func TestCapabilitiesCheckArgsMissingArgsReturnsE7001(t *testing.T) {
	out, _, code := runCLICapture(t, []string{
		"one-more-ffmpeg", "capabilities", "check-args", "--output-format", "json", "--detail", "full",
	})
	require.Equal(t, 2, code)
	require.Contains(t, out, "OMF-E7001")
}

func TestCapabilitiesCheckArgsRejectsRemovedFileFlag(t *testing.T) {
	out, _, code := runCLICapture(t, []string{
		"one-more-ffmpeg", "capabilities", "check-args", "--file", "cmds.txt", "--output-format", "json", "--detail", "full",
	})
	require.Equal(t, 2, code)
	require.Contains(t, out, "OMF-E7001")
}

func TestCapabilitiesRejectsMisplacedOMFFlagsAfterDashDash(t *testing.T) {
	cases := [][]string{
		{"one-more-ffmpeg", "capabilities", "check-args", "--", "ffmpeg", "-i", "in.mp4", "--output-format", "json"},
		{"one-more-ffmpeg", "capabilities", "check-args", "--", "ffmpeg", "-i", "in.mp4", "--output-format=json"},
		{"one-more-ffmpeg", "capabilities", "inspect", "--", "-vf", "scale=640:360", "--detail", "full"},
		{"one-more-ffmpeg", "capabilities", "common-args", "--", "-crf", "--where", "name == 'crf'"},
	}
	for _, argv := range cases {
		stdout, stderr, code := runCLICapture(t, argv)
		require.Equal(t, 2, code, "argv=%v stdout=%s stderr=%s", argv, stdout, stderr)
		require.Contains(t, stdout+stderr, "OMF-E7001", "argv=%v", argv)
	}

	// Single-dash FFmpeg flags and quoted command strings after `--` must NOT trigger false positives.
	fake := testutil.NewFakeFFmpeg(t)
	for _, pair := range fake.CapabilityEnv() {
		k, v := splitEnvPair(pair)
		t.Setenv(k, v)
	}
	stdout, stderr, code := runCLICapture(t, []string{
		"one-more-ffmpeg", "capabilities", "check-args",
		"--dir", fake.Dir, "--no-cache", "--static-only", "--output-format", "json", "--detail", "compact",
		"--", "ffmpeg -i in.mp4 -c:v libx264 out.mp4",
	})
	require.Equal(t, 0, code, "stdout=%s stderr=%s", stdout, stderr)
}

func runCLICapture(t *testing.T, args []string) (string, string, int) {
	t.Helper()
	var stdout, stderr stringsBuilderWrapper
	code := cli.Run(t.Context(), cli.RunOptions{
		Args:   args,
		Stdout: &stdout,
		Stderr: &stderr,
	})
	return stdout.String(), stderr.String(), code
}

type stringsBuilderWrapper struct {
	buf []byte
}

func (w *stringsBuilderWrapper) Write(p []byte) (int, error) {
	w.buf = append(w.buf, p...)
	return len(p), nil
}

func (w *stringsBuilderWrapper) String() string {
	return string(w.buf)
}

func splitEnvPair(pair string) (string, string) {
	for i := range len(pair) {
		if pair[i] == '=' {
			return pair[:i], pair[i+1:]
		}
	}
	return pair, ""
}
