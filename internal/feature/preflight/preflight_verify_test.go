package preflight

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/core/model"
	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/testutil"
	"github.com/stretchr/testify/require"
)

func TestRoundTripVerificationCatchesSilentMuxerMismatchAndFFplayErrors(t *testing.T) {
	fake := testutil.NewFakeFFmpeg(t)
	t.Setenv("OMF_FAKE_ASSERT_HIDE_BANNER", "1")
	t.Setenv("OMF_FAKE_STDOUT_ENCODERS", "Encoders:\n ------\n V..... libx264  libx264 H.264 (codec h264)\n V..... libvvenc  libvvenc H.266/VVC (codec vvc)\n V..... rv20  RealVideo 2.0\n A..... aac  AAC\n")
	t.Setenv("OMF_FAKE_STDOUT_MUXERS", "File formats:\n  E rm  RealMedia\n  E mp4  MP4\n")
	t.Setenv("OMF_FAKE_STDOUT_HELP_MUXER_RM", "Muxer rm [RealMedia]:\n    Common extensions: rm.\n    Default video codec: rv20.\n    Default audio codec: ac3.\n")
	t.Setenv("OMF_FAKE_STDOUT_HELP_MUXER_MP4", "Muxer mp4 [MP4]:\n    Common extensions: mp4.\n    Default video codec: h264.\n    Default audio codec: aac.\n")

	inst := model.Installation{
		ID:          "inst-fake-verify",
		FFmpeg:      fake.FFmpegPath,
		FFprobe:     fake.FFprobePath,
		FFplay:      fake.FFplayPath,
		Fingerprint: "fp-fake-verify",
	}
	runner := New()

	// 1. libvvenc standalone probe applies 10-bit pixel format and BT.709 color space constraints.
	vvencRes, err := runner.Run(t.Context(), Options{
		Installation: inst,
		Codec:        "libvvenc",
		NoCache:      true,
		SkipHardware: true,
	})
	require.NoError(t, err)
	require.Len(t, vvencRes.Checks, 1)
	require.Equal(t, model.PreflightStatusSupported, vvencRes.Checks[0].Status)
	require.Contains(t, vvencRes.Checks[0].CommandLine, "-pix_fmt yuv420p10le")
	require.Contains(t, vvencRes.Checks[0].CommandLine, "-colorspace bt709")
	require.Contains(t, vvencRes.Checks[0].Hint, "yuv420p10le")

	// 2. Simulate FFmpeg's rm muxer silently tagging libx264 as rv20 with 0 readable frames.
	t.Setenv("OMF_FAKE_STDOUT_FFPROBE", `{"streams":[{"index":0,"codec_type":"video","codec_name":"rv20","nb_read_frames":"N/A"}],"format":{"format_name":"rm","nb_streams":1}}`)
	rmRes, err := runner.Run(t.Context(), Options{
		Installation: inst,
		Format:       "rm",
		Codec:        "libx264",
		NoCache:      true,
		SkipHardware: true,
	})
	require.NoError(t, err)
	require.Len(t, rmRes.FormatProbes, 1)
	require.Equal(t, model.PreflightStatusDeclaredButFailed, rmRes.FormatProbes[0].Status)
	require.Equal(t, ReasonFormatIncompatible, rmRes.FormatProbes[0].FailureReason)
	require.Contains(t, rmRes.FormatProbes[0].Hint, "rv20")

	// 3. Simulate ffplay reporting playback errors on stderr even while returning exit code 0.
	t.Setenv("OMF_FAKE_STDOUT_FFPROBE", "")
	t.Setenv("OMF_FAKE_FFPLAY_STDERR", "[h264 @ 0x1] Invalid data found when processing input")
	playFailRes, err := runner.Run(t.Context(), Options{
		Installation: inst,
		Format:       "mp4",
		Codec:        "libx264",
		VerifyPlay:   true,
		NoCache:      true,
		SkipHardware: true,
	})
	require.NoError(t, err)
	require.Len(t, playFailRes.FormatProbes, 1)
	require.Equal(t, model.PreflightStatusDeclaredButFailed, playFailRes.FormatProbes[0].Status)
	require.Equal(t, ReasonFormatIncompatible, playFailRes.FormatProbes[0].FailureReason)
	require.Contains(t, playFailRes.FormatProbes[0].Hint, "ffplay")
}

func TestBitrateConstraintsSubtitleAndSignalChecks(t *testing.T) {
	// 1. Bitrate extraction from FFmpeg stderr.
	require.Equal(t, "12.2k", extractBitrateHintFromStderr("Bitrate 128000 is not allowed, valid bitrates are 4.75k, 12.2k"))
	require.Equal(t, "6300", extractBitrateHintFromStderr("Invalid bit rate. Valid bitrates are 5300, 6300"))
	require.Equal(t, "90M", extractBitrateHintFromStderr("Valid video bitrates: 36M, 90M"))

	// 2. Known bitrate-sensitive encoder profiles & noisy YUY2 + loud audio sources.
	amr := knownEncoderProfile("libopencore_amrnb", "audio")
	require.Equal(t, 8000, amr.SampleRate)
	require.Equal(t, "mono", amr.ChannelLayout)
	require.Equal(t, "12.2k", amr.AudioBitrate)
	require.Contains(t, amr.audioLavfiSource(), "sine=frequency=1760:sample_rate=8000")

	vid := knownEncoderProfile("libx264", "video")
	require.Contains(t, vid.videoLavfiSource(true), "noise=alls=20:allf=t+u,format=yuyv422")
	require.Contains(t, vid.videoLavfiSource(false), "format=yuyv422")

	// 3. go-astisub subtitle synthesis + extracted SRT verification + PGS bitmap header.
	tmp := t.TempDir()
	for _, fmtName := range []string{"srt", "ass", "vtt"} {
		p := filepath.Join(tmp, "sample."+fmtName)
		require.NoError(t, writeSampleTextSubtitle(p, fmtName))
		raw, err := os.ReadFile(p)
		require.NoError(t, err)
		require.Contains(t, string(raw), "OneMoreFFmpeg Preflight Subtitle")
	}
	srtRaw, err := os.ReadFile(filepath.Join(tmp, "sample.srt"))
	require.NoError(t, err)
	cues, err := validateExtractedTextSubtitle(string(srtRaw))
	require.NoError(t, err)
	require.Equal(t, 1, cues)
	_, err = validateExtractedTextSubtitle("")
	require.Error(t, err)

	pgsPath := filepath.Join(tmp, "sample.sup")
	require.NoError(t, writeSampleBitmapSubtitle(pgsPath))
	pgsBytes, err := os.ReadFile(pgsPath)
	require.NoError(t, err)
	require.True(t, strings.HasPrefix(string(pgsBytes), "PG"))
	require.Greater(t, len(pgsBytes), 150)

	// 4. Signal checks catch black video, silent audio, and pixel-identical burn-in.
	require.NotEmpty(t, checkDecodedVideoSignal("[blackdetect @ 0x0] black_start:0 black_end:0.333 black_duration:0.333"))
	require.Empty(t, checkDecodedVideoSignal("frame=10 fps=0.0 q=-0.0 Lsize=N/A"))
	require.NotEmpty(t, checkDecodedAudioSignal("n_samples: 0\nmax_volume: -91.0 dB", false))
	require.NotEmpty(t, checkDecodedAudioSignal("n_samples: 19200\nmax_volume: -85.2 dB", false))
	require.Empty(t, checkDecodedAudioSignal("n_samples: 19200\nmax_volume: -1.5 dB", false))
	require.Empty(t, checkDecodedAudioSignal("n_samples: 19200\nmax_volume: -85.2 dB", true))
	require.True(t, isPSNRIdentical("[Parsed_psnr_0 @ 0x0] PSNR y:inf u:inf v:inf average:inf min:inf max:inf"))
	require.False(t, isPSNRIdentical("[Parsed_psnr_0 @ 0x0] PSNR y:31.5 u:40.2 v:40.2 average:34.1 min:30.0 max:38.0"))

	// 5. Stale temp directory sweep removes old omf-preflight-* dirs and spares fresh ones.
	sweepRoot := t.TempDir()
	staleDir := filepath.Join(sweepRoot, "omf-preflight-fmt-stale")
	freshDir := filepath.Join(sweepRoot, "omf-preflight-fmt-fresh")
	otherDir := filepath.Join(sweepRoot, "unrelated-dir")
	require.NoError(t, os.MkdirAll(staleDir, 0o755))
	require.NoError(t, os.MkdirAll(freshDir, 0o755))
	require.NoError(t, os.MkdirAll(otherDir, 0o755))
	oldTime := time.Now().Add(-2 * time.Hour)
	require.NoError(t, os.Chtimes(staleDir, oldTime, oldTime))
	removed := sweepStaleProbeTempDirs(t.Context(), Options{CacheDir: sweepRoot}, time.Now())
	require.GreaterOrEqual(t, removed, 1)
	_, err = os.Stat(staleDir)
	require.True(t, os.IsNotExist(err))
	_, err = os.Stat(freshDir)
	require.NoError(t, err)
	_, err = os.Stat(otherDir)
	require.NoError(t, err)
}

func TestStandaloneVerifyPlayRunsFFprobeDecodeAndFFplay(t *testing.T) {
	fake := testutil.NewFakeFFmpeg(t)
	t.Setenv("OMF_FAKE_STDOUT_ENCODERS", "Encoders:\n ------\n V..... libx264  libx264 H.264 (codec h264)\n A..... aac  AAC\n V..... png  PNG image\n")
	inst := model.Installation{
		ID:      "inst-standalone-vp",
		FFmpeg:  fake.FFmpegPath,
		FFprobe: fake.FFprobePath,
		FFplay:  fake.FFplayPath,
	}
	res, err := New().Run(t.Context(), Options{
		Installation: inst,
		Codecs:       []string{"libx264", "aac", "png"},
		VerifyPlay:   true,
		SkipHardware: true,
		NoCache:      true,
	})
	require.NoError(t, err)
	require.Len(t, res.Checks, 3)
	for _, c := range res.Checks {
		require.Equal(t, model.PreflightStatusSupported, c.Status, c.Name)
		require.True(t, c.Verified, c.Name)
		require.Equal(t, []string{"verify_encode", "ffprobe", "decode", "ffplay"}, c.VerifyStages, c.Name)
		require.Len(t, c.VerifyCommands, 4, c.Name)
	}
}

func TestMissingFFprobeEmitsWarningAndClearsVerified(t *testing.T) {
	fake := testutil.NewFakeFFmpeg(t)
	t.Setenv("OMF_FAKE_STDOUT_ENCODERS", "Encoders:\n ------\n V..... libx264  libx264 H.264 (codec h264)\n A..... aac  AAC\n")
	t.Setenv("OMF_FAKE_STDOUT_MUXERS", "File formats:\n  E mp4  MP4\n")
	t.Setenv("OMF_FAKE_STDOUT_HELP_MUXER_MP4", "Muxer mp4 [MP4]:\n    Common extensions: mp4.\n    Default video codec: h264.\n    Default audio codec: aac.\n")
	// Copy only ffmpeg + ffplay into an isolated dir (omitting ffprobe).
	isoDir := t.TempDir()
	copyBin := func(src, dst string) {
		raw, rErr := os.ReadFile(src)
		require.NoError(t, rErr)
		require.NoError(t, os.WriteFile(dst, raw, 0o755))
	}
	ffDst := filepath.Join(isoDir, filepath.Base(fake.FFmpegPath))
	playDst := filepath.Join(isoDir, filepath.Base(fake.FFplayPath))
	copyBin(fake.FFmpegPath, ffDst)
	copyBin(fake.FFplayPath, playDst)

	res, err := New().Run(t.Context(), Options{
		Installation: model.Installation{
			ID:     "inst-no-ffprobe",
			FFmpeg: ffDst,
			FFplay: playDst,
		},
		Format:       "mp4",
		Codecs:       []string{"libx264+aac"},
		VerifyPlay:   true,
		SkipHardware: true,
		NoCache:      true,
	})
	require.NoError(t, err)
	require.Len(t, res.FormatProbes, 1)
	require.Equal(t, model.PreflightStatusSupported, res.FormatProbes[0].Status)
	require.False(t, res.FormatProbes[0].Verified)
	require.Equal(t, []string{"decode", "ffplay"}, res.FormatProbes[0].VerifyStages)
	var hasWarn bool
	for _, w := range res.Warnings {
		if strings.Contains(w.Message, "ffprobe binary not found") {
			hasWarn = true
		}
	}
	require.True(t, hasWarn, "expected ffprobe missing warning")
}

func TestSMBHealthPrecedenceWithConfigBase(t *testing.T) {
	t.Setenv("OMF_SMB_MAX_RTT_MS", "")
	t.Setenv("OMF_SMB_MAX_JITTER_MS", "")
	t.Setenv("OMF_SMB_MIN_MBPS", "")

	base := &SMBHealthConfig{MaxP95RTTMs: 220, MaxJitterMs: 95, MinThroughputMBps: 12}
	eff := EffectiveSMBHealthConfigWithBase(base, nil)
	require.InDelta(t, 220, eff.MaxP95RTTMs, 0.01)
	require.InDelta(t, 95, eff.MaxJitterMs, 0.01)
	require.InDelta(t, 12, eff.MinThroughputMBps, 0.01)

	// Env var overrides config base.
	t.Setenv("OMF_SMB_MAX_RTT_MS", "300")
	effEnv := EffectiveSMBHealthConfigWithBase(base, nil)
	require.InDelta(t, 300, effEnv.MaxP95RTTMs, 0.01)

	// Explicit CLI flag overrides both env and config base.
	effCLI := EffectiveSMBHealthConfigWithBase(base, &SMBHealthConfig{MaxP95RTTMs: 111})
	require.InDelta(t, 111, effCLI.MaxP95RTTMs, 0.01)
	require.InDelta(t, 95, effCLI.MaxJitterMs, 0.01)
}
