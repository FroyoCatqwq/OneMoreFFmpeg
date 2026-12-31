package checkargs

import (
	"context"
	"math/rand/v2"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/infra/ffexec"
	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/testutil"
)

func TestFormatCodecMismatchSuggestions(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name              string
		cmd               string
		stderr            string
		wantToken         string
		wantSubstrings    []string
		forbidSubstrings  []string
		wantSuggestedPart string
	}{
		{
			name:              "rv20_in_explicit_matroska_never_suggests_matroska",
			cmd:               "-c:v rv20 -f matroska",
			stderr:            "[matroska @ 000001] The Matroska muxer does not yet support muxing rv20\nCould not write header for output file #0",
			wantToken:         "-f matroska",
			wantSubstrings:    []string{"rv20", "-f rm", ".rm"},
			forbidSubstrings:  []string{".mkv", "e.g. .mkv / -f matroska", "for .mp4"},
			wantSuggestedPart: "-f rm",
		},
		{
			name:              "rv10_in_mkv_extension",
			cmd:               "ffmpeg -i in.mp4 -c:v rv10 out.mkv",
			stderr:            "The Matroska muxer does not yet support muxing rv10",
			wantToken:         ".mkv",
			wantSubstrings:    []string{"rv10", ".rm", "-f rm"},
			forbidSubstrings:  []string{"e.g. .mkv / -f matroska"},
			wantSuggestedPart: "out.rm",
		},
		{
			name:              "flv_in_mp4_preserves_legacy_hint",
			cmd:               "ffmpeg -i in.mp4 -c:v flv out.mp4",
			stderr:            "Could not find tag for codec flv1 in stream #0, codec not currently supported in container",
			wantToken:         ".mp4",
			wantSubstrings:    []string{"FLV1", ".flv", "libx264"},
			forbidSubstrings:  []string{"e.g. .mkv / -f matroska"},
			wantSuggestedPart: "out.flv",
		},
		{
			name:             "unknown_codec_in_matroska_avoids_self_contradiction",
			cmd:              "-c:v snow -f matroska",
			stderr:           "Could not write header for output file #0",
			wantToken:        "-f matroska",
			wantSubstrings:   []string{"Matroska", "native container", "libx264"},
			forbidSubstrings: []string{"e.g. .mkv / -f matroska", "for .mp4"},
		},
		{
			name:             "generic_codec_in_webm_tailors_webm_example",
			cmd:              "ffmpeg -i in.mp4 -c:v libx264 out.webm",
			stderr:           "Only VP8 or VP9 or AV1 video and Vorbis or Opus audio are supported for WebM",
			wantToken:        ".webm",
			wantSubstrings:   []string{".mkv", "-f matroska", "libvpx-vp9", ".webm"},
			forbidSubstrings: []string{"for .mp4"},
		},
		{
			name:              "wmv2_in_mp4_suggests_asf",
			cmd:               "ffmpeg -i in.mp4 -c:v wmv2 out.mp4",
			stderr:            "Could not find tag for codec wmv2 in stream #0",
			wantToken:         ".mp4",
			wantSubstrings:    []string{"wmv2", ".asf", "-f asf"},
			forbidSubstrings:  []string{"e.g. .mkv / -f matroska"},
			wantSuggestedPart: "out.asf",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			rawTokens, err := TokenizeCommand(tc.cmd)
			require.NoError(t, err)
			tokens, hadBinary := StripLeadingFFmpegBinary(rawTokens)
			parsed := ParseCommand(tc.cmd, hadBinary, tokens)

			outExt := ""
			if len(parsed.outputs) > 0 {
				outExt = strings.ToLower(filepath.Ext(parsed.outputs[0]))
			}
			explicitMuxer, muxValTokIdx := extractExplicitMuxer(parsed)

			diags, replaces := diagnoseProbeStderr(tc.stderr, parsed, explicitMuxer, outExt, muxValTokIdx, nil)
			require.Len(t, diags, 1)
			d := diags[0]
			require.Equal(t, "format_codec_mismatch", d.Code)
			require.Equal(t, tc.wantToken, d.Token)
			for _, want := range tc.wantSubstrings {
				require.Contains(t, d.Suggestion, want)
			}
			for _, forbid := range tc.forbidSubstrings {
				require.NotContains(t, d.Suggestion, forbid)
			}
			if tc.wantSuggestedPart != "" {
				suggTokens := append([]string(nil), tokens...)
				for idx, repl := range replaces {
					suggTokens[idx] = repl
				}
				suggested := formatSuggestedFFmpegCommand(hadBinary, suggTokens)
				require.Contains(t, suggested, tc.wantSuggestedPart)
			}
		})
	}
}

func TestFormatCodecMismatchRandomizedNoSelfContradiction(t *testing.T) {
	t.Parallel()
	rng := rand.New(rand.NewPCG(42, 141))
	codecs := []string{"rv10", "rv20", "flv", "wmv1", "wmv2", "libvpx", "libopus", "flac", "snow", "libx264"}
	containers := []struct {
		flag string
		out  string
	}{
		{"-f matroska", ""},
		{"", "out.mkv"},
		{"-f mp4", ""},
		{"", "out.mp4"},
		{"-f webm", ""},
		{"", "out.webm"},
		{"-f avi", ""},
		{"-f rm", ""},
	}
	for range 40 {
		c := codecs[rng.IntN(len(codecs))]
		ct := containers[rng.IntN(len(containers))]
		cmd := strings.TrimSpace("ffmpeg -i in.mp4 -c:v " + c + " " + ct.flag + " " + ct.out)
		rawTokens, err := TokenizeCommand(cmd)
		require.NoError(t, err)
		tokens, hadBinary := StripLeadingFFmpegBinary(rawTokens)
		parsed := ParseCommand(cmd, hadBinary, tokens)
		outExt := ""
		if len(parsed.outputs) > 0 {
			outExt = strings.ToLower(filepath.Ext(parsed.outputs[0]))
		}
		explicitMuxer, muxValTokIdx := extractExplicitMuxer(parsed)
		diags, _ := diagnoseProbeStderr("Could not write header for output file #0", parsed, explicitMuxer, outExt, muxValTokIdx, nil)
		require.Len(t, diags, 1)
		if isMatroskaContainer(explicitMuxer, outExt) {
			require.NotContains(t, diags[0].Suggestion, "e.g. .mkv / -f matroska", "cmd=%s", cmd)
		}
	}
}

func TestRunLiveProbeVerifyDecode(t *testing.T) {
	fake := testutil.NewFakeFFmpeg(t)

	t.Run("encode_and_decode_pass", func(t *testing.T) {
		rawTokens, err := TokenizeCommand("ffmpeg -i in.mp4 -c:v libx264 out.mp4")
		require.NoError(t, err)
		tokens, hadBinary := StripLeadingFFmpegBinary(rawTokens)
		parsed := ParseCommand("ffmpeg -i in.mp4 -c:v libx264 out.mp4", hadBinary, tokens)

		runner := ffexec.Runner{Timeout: 5 * time.Second}
		outcome := runLiveProbe(context.Background(), liveProbeRequest{
			runner: runner, ffmpeg: fake.FFmpegPath, timeout: 5 * time.Second, verifyDecode: true, parsed: parsed,
		})
		require.Equal(t, "passed", outcome.Status)
		require.Equal(t, "passed", outcome.DecodeStatus)
		require.NotEmpty(t, outcome.DecodeCommand)
		require.Empty(t, outcome.Diagnostics)
	})

	t.Run("encode_pass_decode_fail_rv20_avi", func(t *testing.T) {
		rawTokens, err := TokenizeCommand("-c:v rv20 -f avi")
		require.NoError(t, err)
		tokens, hadBinary := StripLeadingFFmpegBinary(rawTokens)
		parsed := ParseCommand("-c:v rv20 -f avi", hadBinary, tokens)

		runner := ffexec.Runner{
			Timeout: 5 * time.Second,
			Env: []string{
				"OMF_FAKE_FAIL_CONTAINS=-xerror -i=rawvideo Invalid buffer size",
			},
		}
		outcome := runLiveProbe(context.Background(), liveProbeRequest{
			runner: runner, ffmpeg: fake.FFmpegPath, timeout: 5 * time.Second, verifyDecode: true, parsed: parsed,
		})
		require.Equal(t, "failed", outcome.Status)
		require.Equal(t, "failed", outcome.DecodeStatus)
		require.NotEmpty(t, outcome.DecodeCommand)
		require.Contains(t, outcome.DecodeStderr, "Invalid buffer size")
		require.Len(t, outcome.Diagnostics, 1)
		require.Equal(t, "decode_roundtrip_failed", outcome.Diagnostics[0].Code)
		require.Equal(t, "-f avi", outcome.Diagnostics[0].Token)
		require.Contains(t, outcome.Diagnostics[0].Suggestion, "-f rm")
		require.NotEmpty(t, outcome.SuggestedReplace)
	})

	t.Run("null_muxer_skips_decode", func(t *testing.T) {
		rawTokens, err := TokenizeCommand("-c:v libx264 -f null")
		require.NoError(t, err)
		tokens, hadBinary := StripLeadingFFmpegBinary(rawTokens)
		parsed := ParseCommand("-c:v libx264 -f null", hadBinary, tokens)

		runner := ffexec.Runner{Timeout: 5 * time.Second}
		outcome := runLiveProbe(context.Background(), liveProbeRequest{
			runner: runner, ffmpeg: fake.FFmpegPath, timeout: 5 * time.Second, verifyDecode: true, parsed: parsed,
		})
		require.Equal(t, "passed", outcome.Status)
		require.Equal(t, "skipped", outcome.DecodeStatus)
	})

	t.Run("empty_muxed_file_fails_decode", func(t *testing.T) {
		tmpFile := filepath.Join(t.TempDir(), "empty.avi")
		require.NoError(t, os.WriteFile(tmpFile, nil, 0o600))
		rawTokens, err := TokenizeCommand("-c:v rv20 -f avi")
		require.NoError(t, err)
		tokens, hadBinary := StripLeadingFFmpegBinary(rawTokens)
		parsed := ParseCommand("-c:v rv20 -f avi", hadBinary, tokens)

		outcome := runDecodeVerifyProbe(context.Background(), decodeVerifyInput{
			runner:           ffexec.Runner{Timeout: 5 * time.Second},
			ffmpeg:           fake.FFmpegPath,
			timeout:          5 * time.Second,
			parsed:           parsed,
			outFile:          tmpFile,
			explicitMuxer:    "avi",
			outExt:           "",
			muxValTokIdx:     3,
			encodeCmd:        "ffmpeg ...",
			encodeDurationMs: 12,
		})
		require.Equal(t, "failed", outcome.Status)
		require.Equal(t, "failed", outcome.DecodeStatus)
		require.Len(t, outcome.Diagnostics, 1)
		require.Equal(t, "decode_roundtrip_failed", outcome.Diagnostics[0].Code)
	})
}
