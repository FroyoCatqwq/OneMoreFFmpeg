package cli_test

import (
	"bytes"
	"encoding/json"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/cli"
	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/core/buildinfo"
	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/core/contractv2"
	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/testutil"
)

func TestPreflightCommandCLIModesAndValidation(t *testing.T) {
	fake := testutil.NewFakeFFmpeg(t)
	t.Setenv("OMF_FAKE_ASSERT_HIDE_BANNER", "1")
	t.Setenv("OMF_FAKE_STDOUT_VERSION", "ffmpeg version n9.0.2\nconfiguration: --enable-gpl\n")
	t.Setenv("OMF_FAKE_STDOUT_LICENSE", "GPL version 3 or later\n")
	t.Setenv("OMF_FAKE_STDOUT_HWACCELS", "Hardware acceleration methods:\ncuda\nd3d11va\nvulkan\n")
	t.Setenv("OMF_FAKE_STDOUT_ENCODERS", "Encoders:\n ------\n V..... libx264  libx264 H.264 (codec h264)\n V..... h261  H.261\n V..... h264_nvenc  NVIDIA NVENC H.264 (codec h264)\n V..... av1_amf  AMD AMF AV1 (codec av1)\n V..... flv  FLV1 (codec flv1)\n V..... mjpeg  MJPEG (Motion JPEG)\n V..... png  PNG (Portable Network Graphics) image\n V..... libwebp  libwebp WebP image (codec webp)\n A..... aac  AAC\n S..... mov_text  3GPP Timed Text subtitle\n")
	t.Setenv("OMF_FAKE_STDOUT_MUXERS", "File formats:\n  E mp4  MP4\n  E image2  image2 sequence\n  E webp  WebP\n")
	t.Setenv("OMF_FAKE_STDOUT_HELP_MUXER_IMAGE2", "Muxer image2 [image2 sequence]:\n    Common extensions: jpg,jpeg,png,bmp.\n    Default video codec: mjpeg.\n")
	t.Setenv("OMF_FAKE_STDOUT_HELP_MUXER_WEBP", "Muxer webp [WebP]:\n    Common extensions: webp.\n    Default video codec: webp.\n")
	t.Setenv("OMF_FAKE_FAIL_CONTAINS", "av1_amf=CreateComponent(AMFVideoEncoderHW_AV1) failed with error 30;;-c:v flv -t 0.4 -ac 2 -c:a aac=Could not find tag for codec flv1 in stream #0, codec not currently supported in container;;-c:v png -f webp=webp muxer supports only codec webp for type video;;-c:v mjpeg -f webp=webp muxer supports only codec webp for type video")

	cacheDir := t.TempDir()

	// 1a. Bare preflight defaults to scope=auto (hardware + software baseline).
	{
		var autoOut, autoErr bytes.Buffer
		autoCode := cli.Run(t.Context(), cli.RunOptions{
			Args:    []string{"one-more-ffmpeg", "preflight", "--dir", fake.Dir, "--no-hardware", "--cache-dir", cacheDir, "--output-format", "json", "--detail", "full"},
			Stdout:  &autoOut,
			Stderr:  &autoErr,
			Version: buildinfo.Info{Version: "1.4.1"},
		})
		require.Equal(t, 0, autoCode, autoErr.String())
		require.Contains(t, autoOut.String(), `"scope":"auto"`)
	}

	// 1b. Bare --format without encoders/--all must still fail with OMF-E7001.
	for _, missingArgs := range [][]string{
		{"one-more-ffmpeg", "preflight", "--dir", fake.Dir, "--format", "mp4", "--output-format", "json", "--detail", "full"},
		{"one-more-ffmpeg", "preflight", "--dir", fake.Dir, "--format", "webp", "--output-format", "json", "--detail", "full"},
	} {
		var stdout, stderr bytes.Buffer
		code := cli.Run(t.Context(), cli.RunOptions{
			Args:    missingArgs,
			Stdout:  &stdout,
			Stderr:  &stderr,
			Version: buildinfo.Info{Version: "1.3.0-pre4"},
		})
		require.Equal(t, 2, code, missingArgs)
		require.Contains(t, stdout.String(), "OMF-E7001", missingArgs)
	}

	// 2. JSON mode: --all probes all non-experimental encoders + hwaccels.
	var stdout, stderr bytes.Buffer
	code := cli.Run(t.Context(), cli.RunOptions{
		Args: []string{
			"one-more-ffmpeg", "preflight",
			"--dir", fake.Dir,
			"--all",
			"--no-hardware",
			"--cache-dir", cacheDir,
			"--output-format", "json", "--detail", "full",
		},
		Stdout:  &stdout,
		Stderr:  &stderr,
		Version: buildinfo.Info{Version: "1.3.0-pre4"},
	})
	require.Equal(t, 0, code, stderr.String())

	var env struct {
		Schema  string                   `json:"schema"`
		OK      bool                     `json:"ok"`
		Command string                   `json:"command"`
		Data    contractv2.PreflightView `json:"data"`
	}
	require.NoError(t, json.Unmarshal(stdout.Bytes(), &env))
	require.Equal(t, contractv2.SchemaPreflight, env.Schema)
	require.True(t, env.OK)
	require.Equal(t, "preflight", env.Command)
	require.Equal(t, "all", env.Data.Scope)
	require.False(t, env.Data.CacheHit != nil && *env.Data.CacheHit)
	require.GreaterOrEqual(t, env.Data.Summary.Total, 10)
	for _, c := range env.Data.Checks {
		require.Empty(t, c.RawStderr)
	}

	// 3. Human output for --format webp --all folds format_incompatible rows and keeps supported clean.
	stdout.Reset()
	stderr.Reset()
	code = cli.Run(t.Context(), cli.RunOptions{
		Args: []string{
			"one-more-ffmpeg", "preflight",
			"--dir", fake.Dir,
			"--format", "webp",
			"--all",
			"--no-hardware",
			"--no-cache",
		},
		Stdout:  &stdout,
		Stderr:  &stderr,
		Version: buildinfo.Info{Version: "1.3.0-pre4"},
	})
	require.Equal(t, 0, code, stderr.String())
	require.Contains(t, stdout.String(), "libwebp")
	require.Contains(t, stdout.String(), "incompatible/unavailable encoder(s) omitted")
	require.NotContains(t, stdout.String(), "  webp       png")

	// 4. --format jpg --all resolves via image2 and shows mjpeg supported.
	stdout.Reset()
	stderr.Reset()
	code = cli.Run(t.Context(), cli.RunOptions{
		Args: []string{
			"one-more-ffmpeg", "preflight",
			"--dir", fake.Dir,
			"--format", "jpg",
			"--all",
			"--no-hardware",
			"--no-cache",
		},
		Stdout:  &stdout,
		Stderr:  &stderr,
		Version: buildinfo.Info{Version: "1.3.0-pre4"},
	})
	require.Equal(t, 0, code, stderr.String())
	require.Contains(t, stdout.String(), "mjpeg")
	require.Contains(t, stdout.String(), "image2")

	// 5. Human output for explicit --format + '+' combo displays format_incompatible verbatim.
	stdout.Reset()
	stderr.Reset()
	code = cli.Run(t.Context(), cli.RunOptions{
		Args: []string{
			"one-more-ffmpeg", "preflight",
			"--dir", fake.Dir,
			"--format", "mp4",
			"--encoder", "flv+aac",
			"--no-hardware",
			"--no-cache",
		},
		Stdout:  &stdout,
		Stderr:  &stderr,
		Version: buildinfo.Info{Version: "1.3.0-pre4"},
	})
	require.Equal(t, 0, code, stderr.String())
	require.NotContains(t, stdout.String(), "[experimental]")
	require.Contains(t, stdout.String(), "preflight: scope=format")
	require.Contains(t, stdout.String(), "[video] flv + [audio] aac")
	require.Contains(t, stdout.String(), "format_incompatible")

	// 6. Validation errors: invalid scope, invalid media-type, multi-value --codec, '+' without --format.
	for _, badArgs := range [][]string{
		{"one-more-ffmpeg", "preflight", "--dir", fake.Dir, "--scope", "bogus", "--output-format", "json", "--detail", "full"},
		{"one-more-ffmpeg", "preflight", "--dir", fake.Dir, "--all", "--media-type", "bogus", "--output-format", "json", "--detail", "full"},
		{"one-more-ffmpeg", "preflight", "--dir", fake.Dir, "--codec", "h264_nvenc,aac", "--output-format", "json", "--detail", "full"},
		{"one-more-ffmpeg", "preflight", "--dir", fake.Dir, "--codecs", "flv+aac", "--output-format", "json", "--detail", "full"},
		{"one-more-ffmpeg", "preflight", "--dir", fake.Dir, "--format", "mp4", "--codec", "libx264", "--subtitle-mode", "invalid", "--output-format", "json", "--detail", "full"},
		{"one-more-ffmpeg", "preflight", "--dir", fake.Dir, "--format", "mp4", "--codec", "libx264", "--subtitle-format", "invalid", "--output-format", "json", "--detail", "full"},
	} {
		stdout.Reset()
		stderr.Reset()
		code = cli.Run(t.Context(), cli.RunOptions{
			Args:    badArgs,
			Stdout:  &stdout,
			Stderr:  &stderr,
			Version: buildinfo.Info{Version: "1.3.0-pre4"},
		})
		require.Equal(t, 2, code, badArgs)
		require.Contains(t, stdout.String(), "OMF-E7005", badArgs)
	}

	// 7. Dynamic shell completion surfaces updated preflight and completion subcommands/flags.
	for _, tc := range []struct {
		args []string
		want string
	}{
		{[]string{"one-more-ffmpeg", "preflight", "--scope", "", "--generate-shell-completion"}, "auto:"},
		{[]string{"one-more-ffmpeg", "preflight", "--scope", "h", "--generate-shell-completion"}, "hardware:"},
		{[]string{"one-more-ffmpeg", "preflight", "--media-type", "v", "--generate-shell-completion"}, "video:"},
		{[]string{"one-more-ffmpeg", "preflight", "--format", "j", "--generate-shell-completion"}, "jpg:"},
		{[]string{"one-more-ffmpeg", "preflight", "--codec", "h264_", "--generate-shell-completion"}, "h264_nvenc:"},
		{[]string{"one-more-ffmpeg", "preflight", "--codecs", "a", "--generate-shell-completion"}, "all:"},
		{[]string{"one-more-ffmpeg", "preflight", "--subtitle-mode", "b", "--generate-shell-completion"}, "burn:"},
		{[]string{"one-more-ffmpeg", "preflight", "--subtitle-format", "p", "--generate-shell-completion"}, "pgs:"},
		{[]string{"one-more-ffmpeg", "completion", "u", "--generate-shell-completion"}, "update:"},
	} {
		stdout.Reset()
		stderr.Reset()
		code = cli.Run(t.Context(), cli.RunOptions{
			Args:    tc.args,
			Stdout:  &stdout,
			Stderr:  &stderr,
			Version: buildinfo.Info{Version: "1.3.0-pre4"},
		})
		require.Equal(t, 0, code, stderr.String())
		require.True(t, strings.Contains(stdout.String(), tc.want), "args=%v output=%q", tc.args, stdout.String())
	}

	// 8. --log-level info traces ffmpeg/ffprobe/ffplay and hardware system probes to stderr without polluting --json stdout.
	stdout.Reset()
	stderr.Reset()
	code = cli.Run(t.Context(), cli.RunOptions{
		Args: []string{
			"one-more-ffmpeg", "--log-level", "info", "preflight",
			"--dir", fake.Dir,
			"--format", "mp4",
			"--codec", "libx264",
			"--verify-play",
			"--no-cache",
			"--output-format", "json", "--detail", "full",
		},
		Stdout:  &stdout,
		Stderr:  &stderr,
		Version: buildinfo.Info{Version: "1.3.0-pre5"},
	})
	require.Equal(t, 0, code, stderr.String())
	require.Contains(t, stderr.String(), "exec ffmpeg")
	require.Contains(t, stderr.String(), "exec ffprobe")
	require.Contains(t, stderr.String(), "exec ffplay")
	require.Contains(t, stderr.String(), "hardware probe")
	var logEnv map[string]any
	require.NoError(t, json.Unmarshal(stdout.Bytes(), &logEnv), "stdout must stay pure JSON when --log-level info is active")
}
