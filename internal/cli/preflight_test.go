package cli_test

import (
	"bytes"
	"encoding/json"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/cli"
	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/core/buildinfo"
	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/core/model"
	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/testutil"
)

func TestPreflightCommandCLIModesAndValidation(t *testing.T) {
	fake := testutil.NewFakeFFmpeg(t)
	t.Setenv("OMF_FAKE_ASSERT_HIDE_BANNER", "1")
	t.Setenv("OMF_FAKE_STDOUT_VERSION", "ffmpeg version n9.0.2\nconfiguration: --enable-gpl\n")
	t.Setenv("OMF_FAKE_STDOUT_LICENSE", "GPL version 3 or later\n")
	t.Setenv("OMF_FAKE_STDOUT_HWACCELS", "Hardware acceleration methods:\ncuda\nd3d11va\nvulkan\n")
	t.Setenv("OMF_FAKE_STDOUT_ENCODERS", "Encoders:\n ------\n V..... libx264  H.264\n V..... h264_nvenc  NVENC\n V..... av1_amf  AMF AV1\n V..... flv  FLV1\n A..... aac  AAC\n")
	t.Setenv("OMF_FAKE_STDOUT_MUXERS", "File formats:\n  E mp4  MP4\n")
	t.Setenv("OMF_FAKE_FAIL_CONTAINS", "av1_amf=CreateComponent(AMFVideoEncoderHW_AV1) failed with error 30;;-c:v flv=Could not find tag for codec flv1 in stream #0, codec not currently supported in container")

	cacheDir := t.TempDir()

	// 1. JSON mode: --scope hardware with --no-hardware.
	var stdout, stderr bytes.Buffer
	code := cli.Run(t.Context(), cli.RunOptions{
		Args: []string{
			"one-more-ffmpeg", "preflight",
			"--dir", fake.Dir,
			"--scope", "hardware",
			"--no-hardware",
			"--cache-dir", cacheDir,
			"--json",
		},
		Stdout:  &stdout,
		Stderr:  &stderr,
		Version: buildinfo.Info{Version: "1.3.0-pre2"},
	})
	require.Equal(t, 0, code, stderr.String())

	var env struct {
		Schema  string              `json:"schema"`
		OK      bool                `json:"ok"`
		Command string              `json:"command"`
		Data    model.PreflightData `json:"data"`
	}
	require.NoError(t, json.Unmarshal(stdout.Bytes(), &env))
	require.Equal(t, model.ResultSchema, env.Schema)
	require.True(t, env.OK)
	require.Equal(t, "preflight", env.Command)
	require.Equal(t, model.PreflightSchema, env.Data.Schema)
	require.True(t, env.Data.Experimental)
	require.Equal(t, "hardware", env.Data.Scope)
	require.False(t, env.Data.CacheHit)
	require.GreaterOrEqual(t, env.Data.Summary.Total, 4)
	// Raw stderr is stripped by default without --raw.
	for _, c := range env.Data.Checks {
		require.Empty(t, c.RawStderr)
	}

	// 2. --raw preserves raw stderr on failed checks.
	stdout.Reset()
	stderr.Reset()
	code = cli.Run(t.Context(), cli.RunOptions{
		Args: []string{
			"one-more-ffmpeg", "preflight",
			"--dir", fake.Dir,
			"--encoder", "av1_amf",
			"--no-hardware",
			"--no-cache",
			"--raw",
			"--json",
		},
		Stdout:  &stdout,
		Stderr:  &stderr,
		Version: buildinfo.Info{Version: "1.3.0-pre2"},
	})
	require.Equal(t, 0, code, stderr.String())
	require.NoError(t, json.Unmarshal(stdout.Bytes(), &env))
	require.Len(t, env.Data.Checks, 1)
	require.Equal(t, model.PreflightStatusDeclaredButFailed, env.Data.Checks[0].Status)
	require.Contains(t, env.Data.Checks[0].RawStderr, "CreateComponent(AMFVideoEncoderHW_AV1)")

	// 3. Human output for muxer x codec probe.
	stdout.Reset()
	stderr.Reset()
	code = cli.Run(t.Context(), cli.RunOptions{
		Args: []string{
			"one-more-ffmpeg", "preflight",
			"--dir", fake.Dir,
			"--muxer", "mp4",
			"--encoder", "flv",
			"--audio-encoder", "aac",
			"--no-hardware",
			"--no-cache",
		},
		Stdout:  &stdout,
		Stderr:  &stderr,
		Version: buildinfo.Info{Version: "1.3.0-pre2"},
	})
	require.Equal(t, 0, code, stderr.String())
	require.Contains(t, stdout.String(), "[experimental] preflight: scope=muxer")
	require.Contains(t, stdout.String(), "muxer_incompatible")

	// 4. Invalid scope returns exit code 2 (OMF-E7005).
	stdout.Reset()
	stderr.Reset()
	code = cli.Run(t.Context(), cli.RunOptions{
		Args: []string{
			"one-more-ffmpeg", "preflight",
			"--dir", fake.Dir,
			"--scope", "invalid",
			"--json",
		},
		Stdout:  &stdout,
		Stderr:  &stderr,
		Version: buildinfo.Info{Version: "1.3.0-pre2"},
	})
	require.Equal(t, 2, code)
	require.Contains(t, stdout.String(), "OMF-E7005")

	// 5. Dynamic shell completion surfaces preflight flag values.
	for _, tc := range []struct {
		args []string
		want string
	}{
		{[]string{"one-more-ffmpeg", "preflight", "--scope", "", "--generate-shell-completion"}, "auto:"},
		{[]string{"one-more-ffmpeg", "preflight", "--prefer", "", "--generate-shell-completion"}, "balanced:"},
		{[]string{"one-more-ffmpeg", "preflight", "--muxer", "m", "--generate-shell-completion"}, "mp4:"},
		{[]string{"one-more-ffmpeg", "preflight", "--encoder", "h264_", "--generate-shell-completion"}, "h264_nvenc:"},
	} {
		stdout.Reset()
		stderr.Reset()
		code = cli.Run(t.Context(), cli.RunOptions{
			Args:    tc.args,
			Stdout:  &stdout,
			Stderr:  &stderr,
			Version: buildinfo.Info{Version: "1.3.0-pre2"},
		})
		require.Equal(t, 0, code, stderr.String())
		require.True(t, strings.Contains(stdout.String(), tc.want), "args=%v output=%q", tc.args, stdout.String())
	}
}
