package checkargs_test

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/feature/capabilities/checkargs"
)

func TestCheckDangerousProbeOptionsBlocksSideEffectsAndSSRF(t *testing.T) {
	t.Parallel()

	pwnFile := filepath.Join(t.TempDir(), "should-not-exist.txt")

	dangerousCases := []struct {
		name string
		cmd  string
	}{
		{"report flag", "ffmpeg -report -i in.mp4 out.mp4"},
		{"vstats_file", "ffmpeg -i in.mp4 -vstats_file " + pwnFile + " out.mp4"},
		{"progress file", "ffmpeg -i in.mp4 -progress " + pwnFile + " out.mp4"},
		{"passlogfile", "ffmpeg -i in.mp4 -passlogfile " + pwnFile + " out.mp4"},
		{"sdp_file", "ffmpeg -i in.mp4 -sdp_file " + pwnFile + " out.mp4"},
		{"dump_attachment", "ffmpeg -dump_attachment:t " + pwnFile + " -i in.mp4 out.mp4"},
		{"segment_list", "ffmpeg -i in.mp4 -segment_list " + pwnFile + " out.mp4"},
		{"hls_segment_filename", "ffmpeg -i in.mp4 -hls_segment_filename " + pwnFile + " out.m3u8"},
		{"dash init_seg_name", "ffmpeg -i in.mp4 -init_seg_name " + pwnFile + " out.mpd"},
		{"dash media_seg_name", "ffmpeg -i in.mp4 -media_seg_name " + pwnFile + " out.mpd"},
		{"filter_complex_script", "ffmpeg -i in.mp4 -filter_complex_script " + pwnFile + " out.mp4"},
		{"protocol_whitelist", "ffmpeg -protocol_whitelist file,http -i in.mp4 out.mp4"},
		{"tee muxer", `ffmpeg -i in.mp4 -f tee "[f=mp4]` + pwnFile + `"`},
		{"fifo muxer", "ffmpeg -i in.mp4 -f fifo out.mp4"},
		{"http input ssrf", "ffmpeg -i http://169.254.169.254/latest/meta-data/ out.mp4"},
		{"smb scheme input", "ffmpeg -i smb://10.0.0.1/share/in.mp4 out.mp4"},
		{"cifs scheme input", "ffmpeg -i cifs://10.0.0.1/share/in.mp4 out.mp4"},
		{"pipe scheme input", "ffmpeg -i pipe:0 out.mp4"},
		{"unc backslash input", `ffmpeg -i \\attacker\share\in.mp4 out.mp4`},
		{"unc forward slash input", "ffmpeg -i //attacker/share/in.mp4 out.mp4"},
		{"file scheme input", "ffmpeg -i file:///etc/passwd out.mp4"},
		{"concat scheme input", "ffmpeg -i concat:/etc/passwd out.mp4"},
		{"lavfi movie file read", "ffmpeg -f lavfi -i movie=/etc/passwd out.mp4"},
		{"vf movie file read", "ffmpeg -i in.mp4 -vf movie=/etc/passwd out.mp4"},
		{"vf drawtext textfile", "ffmpeg -i in.mp4 -vf drawtext=textfile=/etc/passwd out.mp4"},
		{"vf subtitles file read", "ffmpeg -i in.mp4 -vf subtitles=/etc/passwd out.mp4"},
		{"vf ass file read", "ffmpeg -i in.mp4 -vf ass=/etc/passwd out.mp4"},
		{"vf lut3d file read", "ffmpeg -i in.mp4 -vf lut3d=/etc/passwd out.mp4"},
		{"vf sendcmd", "ffmpeg -i in.mp4 -vf sendcmd=f=/etc/passwd out.mp4"},
	}

	for _, tc := range dangerousCases {
		t.Run(tc.name, func(t *testing.T) {
			rawTokens, err := checkargs.TokenizeCommand(tc.cmd)
			require.NoError(t, err)
			tokens, hadBin := checkargs.StripLeadingFFmpegBinary(rawTokens)
			parsed := checkargs.ParseCommand(tc.cmd, hadBin, tokens)

			diags := checkargs.CheckDangerousProbeOptions(parsed)
			require.NotEmpty(t, diags, "expected unsafe_probe_option diagnostic for %q", tc.cmd)
			require.Equal(t, "unsafe_probe_option", diags[0].Code)
			require.Equal(t, "error", diags[0].Severity)
		})
	}

	safeCases := []string{
		"ffmpeg -i in.mp4 -c:v libx264 -crf 23 -c:a aac out.mp4",
		"-vf yadif,crop=640:480,scale=1280:720",
		"ffmpeg -f lavfi -i testsrc2=size=320x240:rate=25 -c:v libx264 out.mp4",
		"ffmpeg -i in.mp4 -c:v libxvid -b:v 512k -bufsize 1024k -s 640x360 out.avi",
		"ffmpeg -i in.mp4 -f image2 out.png",
	}
	for _, cmd := range safeCases {
		rawTokens, err := checkargs.TokenizeCommand(cmd)
		require.NoError(t, err)
		tokens, hadBin := checkargs.StripLeadingFFmpegBinary(rawTokens)
		parsed := checkargs.ParseCommand(cmd, hadBin, tokens)
		require.Empty(t, checkargs.CheckDangerousProbeOptions(parsed), "false positive on safe command %q", cmd)
	}

	_, statErr := os.Stat(pwnFile)
	require.True(t, os.IsNotExist(statErr), "probe security check must never create files")
}
