package verify_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/feature/preflight/verify"
)

func TestSubtitleSynthesisAndValidation(t *testing.T) {
	t.Parallel()

	tmp := t.TempDir()
	for _, fmtName := range []string{"srt", "ass", "vtt"} {
		p := filepath.Join(tmp, "sample."+fmtName)
		require.NoError(t, verify.WriteSampleTextSubtitle(p, fmtName))
		raw, err := os.ReadFile(p)
		require.NoError(t, err)
		require.Contains(t, string(raw), "OneMoreFFmpeg Preflight Subtitle")
	}

	srtRaw, err := os.ReadFile(filepath.Join(tmp, "sample.srt"))
	require.NoError(t, err)
	cues, err := verify.ValidateExtractedTextSubtitle(string(srtRaw))
	require.NoError(t, err)
	require.Equal(t, 1, cues)

	_, err = verify.ValidateExtractedTextSubtitle("")
	require.Error(t, err)

	pgsPath := filepath.Join(tmp, "sample.sup")
	require.NoError(t, verify.WriteSampleBitmapSubtitle(pgsPath))
	pgsBytes, err := os.ReadFile(pgsPath)
	require.NoError(t, err)
	require.True(t, strings.HasPrefix(string(pgsBytes), "PG"))
	require.Greater(t, len(pgsBytes), 150)

	require.True(t, verify.IsBitmapSubtitleCodec("hdmv_pgs_subtitle"))
	require.True(t, verify.IsBitmapSubtitleCodec("dvdsub"))
	require.False(t, verify.IsBitmapSubtitleCodec("subrip"))
}

func TestSignalAndSeverityChecks(t *testing.T) {
	t.Parallel()

	require.NotEmpty(t, verify.CheckDecodedVideoSignal("[blackdetect @ 0x0] black_start:0 black_end:0.333 black_duration:0.333"))
	require.Empty(t, verify.CheckDecodedVideoSignal("frame=10 fps=0.0 q=-0.0 Lsize=N/A"))

	require.NotEmpty(t, verify.CheckDecodedAudioSignal("n_samples: 0\nmax_volume: -91.0 dB", false))
	require.NotEmpty(t, verify.CheckDecodedAudioSignal("n_samples: 19200\nmax_volume: -85.2 dB", false))
	require.Empty(t, verify.CheckDecodedAudioSignal("n_samples: 19200\nmax_volume: -1.5 dB", false))
	require.Empty(t, verify.CheckDecodedAudioSignal("n_samples: 19200\nmax_volume: -85.2 dB", true))

	require.True(t, verify.IsPSNRIdentical("[Parsed_psnr_0 @ 0x0] PSNR y:inf u:inf v:inf average:inf min:inf max:inf"))
	require.False(t, verify.IsPSNRIdentical("[Parsed_psnr_0 @ 0x0] PSNR y:31.5 u:40.2 v:40.2 average:34.1 min:30.0 max:38.0"))

	davs2Stderr := `[davs2 info]: Manager 19e78bd4aa0: Sequence Resolution: 3840x2160.
[davs2 error]: Dec[ 0] 19e78bd5620: Un-supported bit-depth 10 in this version.`
	require.True(t, verify.HasSevereProbeError(davs2Stderr))
	require.True(t, verify.HasSeverePlaybackError(davs2Stderr))
}

func TestCodecAliasesAndFFprobeValidation(t *testing.T) {
	t.Parallel()

	require.True(t, verify.CodecFamiliesMatch("h264", "libx264", "avc"))
	require.True(t, verify.CodecFamiliesMatch("hevc", "libx265", "h265"))
	require.False(t, verify.CodecFamiliesMatch("h264", "libx264", "rv20"))

	badJSON := `{"streams":[{"index":0,"codec_type":"video","codec_name":"rv20","nb_read_frames":"N/A"}],"format":{"format_name":"rm","nb_streams":1}}`
	_, msg := verify.ValidateFFprobeStreams(badJSON, []string{"h264"}, []string{"video"}, nil)
	require.Contains(t, msg, "rv20")

	goodJSON := `{"streams":[{"index":0,"codec_type":"video","codec_name":"h264","width":320,"height":240,"nb_read_frames":"5"}],"format":{"format_name":"mp4","nb_streams":1}}`
	streams, msg := verify.ValidateFFprobeStreams(goodJSON, []string{"h264"}, []string{"video"}, nil)
	require.Empty(t, msg)
	require.Len(t, streams, 1)
}
