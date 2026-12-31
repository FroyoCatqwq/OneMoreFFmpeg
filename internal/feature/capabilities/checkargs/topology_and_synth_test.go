package checkargs

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/infra/ffexec"
	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/testutil"
)

func TestParseNegativeMapValue(t *testing.T) {
	t.Parallel()

	tokens, hadBin := StripLeadingFFmpegBinary([]string{"ffmpeg", "-i", "a.mp4", "-map", "0", "-map", "-0:a", "-map", "-0:s?", "out.mp4"})
	require.True(t, hadBin)
	parsed := ParseCommand("ffmpeg -i a.mp4 -map 0 -map -0:a -map -0:s? out.mp4", hadBin, tokens)

	var mapVals []string
	for _, opt := range parsed.outputOpts {
		if opt.baseFlag == "-map" {
			require.True(t, opt.hasValue, "negative -map specifier must be consumed as value")
			mapVals = append(mapVals, opt.value)
		}
	}
	require.Equal(t, []string{"0", "-0:a", "-0:s?"}, mapVals)

	// Genuine missing value before another flag like `-c:v` must NOT be swallowed.
	badTokens, _ := StripLeadingFFmpegBinary([]string{"ffmpeg", "-i", "a.mp4", "-map", "-c:v", "libx264", "out.mp4"})
	badParsed := ParseCommand("ffmpeg -i a.mp4 -map -c:v libx264 out.mp4", true, badTokens)
	for _, opt := range badParsed.outputOpts {
		if opt.baseFlag == "-map" {
			require.False(t, opt.hasValue, "-map must not swallow -c:v")
		}
	}
}

func TestFilterComplexTopologyValidation(t *testing.T) {
	t.Parallel()

	parseCmd := func(raw string) *ParsedCommand {
		toks, err := TokenizeCommand(raw)
		require.NoError(t, err)
		stripped, hadBin := StripLeadingFFmpegBinary(toks)
		return ParseCommand(raw, hadBin, stripped)
	}

	// 1. Valid single-input audio+video, implicit input 0, quoted brackets, negative & optional -map.
	validCases := []string{
		`ffmpeg -i in.mp4 -filter_complex "[0:v]drawtext=text='[LIVE]',scale=640:360[v];[0:a]anull[a]" -map "[v]" -map "[a]" out.mp4`,
		`ffmpeg -i in.mp4 -filter_complex "[v:0]scale=640:360[v];[a]anull[a]" -map "[v]" -map "[a]?" -map -0:s out.mp4`,
		`ffmpeg -i a.mp4 -i b.wav -filter_complex "[0:v]scale=640:360[v];[1:a]volume=0.8[a]" -map "[v]" -map "[a]" out.mp4`,
		// Partial snippet without -i must NOT false-positive on [0:v] or [1:a].
		`-filter_complex "[0:v]scale=640:360[v];[1:a]anull[a]" -map "[v]" -map "[a]"`,
		// Optional dangling -map [opt]? is permitted by FFmpeg.
		`ffmpeg -i a.mp4 -filter_complex "[0:v]scale=640:360[v]" -map "[v]" -map "[opt]?" out.mp4`,
		// Valid sequential pad shadowing (consume [v], re-emit [v]) matching libavfilter/graphparser.c.
		`ffmpeg -i a.mp4 -filter_complex "[0:v]scale=64:64[v];[v]fps=10[v];[v]format=yuv420p[v]" -map "[v]" out.mp4`,
		// Valid forward reference across filterchains.
		`ffmpeg -i a.mp4 -filter_complex "[tmp]fps=10[out];[0:v]scale=64:64[tmp]" -map "[out]" out.mp4`,
		// External -filter_complex_script skips Pass 3 static -map [pad] rejection.
		`ffmpeg -i a.mp4 -filter_complex_script graph.txt -map "[v]" out.mp4`,
		`ffmpeg -i a.mp4 -/filter_complex graph.txt -map "[v]" out.mp4`,
		// Mid-chain output & input link labels across `,`-separated filter nodes.
		`ffmpeg -i in.mp4 -filter_complex "[0:v]split[tmp],scale=640:360[v1];[tmp]scale=320:180[v2]" -map "[v1]" -map "[v2]" out.mp4`,
		`ffmpeg -i a.mp4 -i b.png -filter_complex "[1:v]scale=200:200[wm];[0:v]scale=1280:720,[wm]overlay=10:10[wm]" -map "[wm]" out.mp4`,
		// Commas inside quotes and parenthesized expressions must not split nodes.
		`ffmpeg -i a.mp4 -filter_complex "[0:v]scale=min(1280,iw):-2,drawtext=text='a,b'[v]" -map "[v]" out.mp4`,
	}
	for _, raw := range validCases {
		diags, fatal := analyzeFilterComplexTopology(parseCmd(raw))
		require.False(t, fatal, "expected valid topology for %s, got %+v", raw, diags)
		require.Empty(t, diags, "expected zero diags for %s", raw)
	}

	// Mid-chain out-of-bounds stream index and unbound input pad must be caught.
	diagsMidOOB, fatalMidOOB := analyzeFilterComplexTopology(parseCmd(
		`ffmpeg -i a.mp4 -filter_complex "[0:v]scale=1280:720,[5:v]overlay[out]" -map "[out]" out.mp4`,
	))
	require.True(t, fatalMidOOB)
	require.Equal(t, "invalid_stream_index", diagsMidOOB[0].Code)

	diagsMidUnbound, fatalMidUnbound := analyzeFilterComplexTopology(parseCmd(
		`ffmpeg -i a.mp4 -filter_complex "[0:v]scale=1280:720,[ghost]overlay[out]" -map "[out]" out.mp4`,
	))
	require.True(t, fatalMidUnbound)
	require.Equal(t, "unbound_filter_pad", diagsMidUnbound[0].Code)

	// Self-looping undefined pad in a single chain must NOT satisfy itself.
	diags, fatal := analyzeFilterComplexTopology(parseCmd(
		`ffmpeg -i a.mp4 -filter_complex "[ghost]fps=10[ghost]" -map "[ghost]" out.mp4`,
	))
	require.True(t, fatal)
	require.Equal(t, "unbound_filter_pad", diags[0].Code)

	// Mapping an already-consumed intermediate pad must fail.
	diags, fatal = analyzeFilterComplexTopology(parseCmd(
		`ffmpeg -i a.mp4 -filter_complex "[0:v]scale=64:64[mid];[mid]fps=10[out]" -map "[mid]" out.mp4`,
	))
	require.True(t, fatal)
	require.Equal(t, "unbound_filter_pad", diags[0].Code)

	// 2. Out-of-bounds stream index [2:v] with only 2 inputs (0, 1).
	diags, fatal = analyzeFilterComplexTopology(parseCmd(
		`ffmpeg -i a.mp4 -i b.wav -filter_complex "[2:v]scale=640:360[v]" -map "[v]" out.mp4`,
	))
	require.True(t, fatal)
	require.Len(t, diags, 1)
	require.Equal(t, "invalid_stream_index", diags[0].Code)

	// 3. Duplicate output pad [v].
	diags, fatal = analyzeFilterComplexTopology(parseCmd(
		`ffmpeg -i a.mp4 -filter_complex "[0:v]scale=640:360[v];[0:v]scale=320:180[v]" -map "[v]" out.mp4`,
	))
	require.True(t, fatal)
	require.Equal(t, "duplicate_filter_pad", diags[0].Code)

	// 4. Unbound input pad [ghost].
	diags, fatal = analyzeFilterComplexTopology(parseCmd(
		`ffmpeg -i a.mp4 -filter_complex "[ghost]scale=640:360[v]" -map "[v]" out.mp4`,
	))
	require.True(t, fatal)
	require.Equal(t, "unbound_filter_pad", diags[0].Code)

	// 5. Dangling -map [missing].
	diags, fatal = analyzeFilterComplexTopology(parseCmd(
		`ffmpeg -i a.mp4 -filter_complex "[0:v]scale=640:360[v]" -map "[missing]" out.mp4`,
	))
	require.True(t, fatal)
	require.Equal(t, "unbound_filter_pad", diags[0].Code)
}

func TestResolveSubtitleProfileAndNormalize(t *testing.T) {
	t.Parallel()

	norm, err := NormalizeProbeSubtitle("")
	require.NoError(t, err)
	require.Equal(t, ProbeSubtitleAuto, norm)

	_, err = NormalizeProbeSubtitle("invalid_mode")
	require.Error(t, err)

	parseCmd := func(raw string) *ParsedCommand {
		toks, err := TokenizeCommand(raw)
		require.NoError(t, err)
		stripped, hadBin := StripLeadingFFmpegBinary(toks)
		return ParseCommand(raw, hadBin, stripped)
	}

	require.Equal(t, ProbeSubtitleNone, resolveSubtitleProfile(parseCmd(`ffmpeg -i in.mp4 -c:v libx264 out.mp4`), ProbeSubtitleAuto))
	require.Equal(t, ProbeSubtitleNone, resolveSubtitleProfile(parseCmd(`ffmpeg -i in.mp4 -map 0:m:language:spa out.mp4`), ProbeSubtitleAuto))
	require.Equal(t, ProbeSubtitleNone, resolveSubtitleProfile(parseCmd(`ffmpeg -i in.mp4 -filter_complex "[0:v]scale=64:64[v:small];[v:small]fps=10[out]" -map "[out]" out.mp4`), ProbeSubtitleAuto))
	// Custom [s] intermediate video/audio link labels must NOT be mistaken for implicit input-0 subtitle streams.
	require.Equal(t, ProbeSubtitleNone, resolveSubtitleProfile(parseCmd(`ffmpeg -i in.mp4 -filter_complex "[0:v]scale=640:360[s];[s]fps=30" out.mp4`), ProbeSubtitleAuto))
	require.Equal(t, ProbeSubtitleText, resolveSubtitleProfile(parseCmd(`ffmpeg -i in.mkv -filter_complex "[0:v]scale=640:360[s];[s]fps=30[v]" -map "[v]" -map 0:s -c:s mov_text out.mp4`), ProbeSubtitleAuto))
	require.Equal(t, ProbeSubtitleText, resolveSubtitleProfile(parseCmd(`ffmpeg -i in.mkv -map 0:v -map 0:s -c:s mov_text out.mp4`), ProbeSubtitleAuto))
	require.Equal(t, ProbeSubtitleBitmap, resolveSubtitleProfile(parseCmd(`ffmpeg -i in.mkv -filter_complex "[0:s:0]format=rgba[s];[0:v][s]overlay[v]" -map "[v]" out.mp4`), ProbeSubtitleAuto))
	require.Equal(t, ProbeSubtitleBitmap, resolveSubtitleProfile(parseCmd(`ffmpeg -i in.mkv -filter_complex "[0:v]scale=1280:720,[0:s:0]overlay[v]" -map "[v]" out.mkv`), ProbeSubtitleAuto))
	require.Equal(t, ProbeSubtitleText, resolveSubtitleProfile(parseCmd(`ffmpeg -i in.mp4 out.mp4`), ProbeSubtitleText))
	require.Equal(t, ProbeSubtitleBitmap, resolveSubtitleProfile(parseCmd(`ffmpeg -i in.mp4 out.mp4`), ProbeSubtitleBitmap))
	require.Equal(t, ProbeSubtitleNone, resolveSubtitleProfile(parseCmd(`ffmpeg -i in.mkv -map 0:s out.mkv`), ProbeSubtitleNone))
}

func TestBuildDryRunProbePlanIndexAlignmentAndInputModes(t *testing.T) {
	fake := testutil.NewFakeFFmpeg(t)
	runner := ffexec.Runner{Timeout: 5 * time.Second}
	pool := newSynthPool(t.Context(), runner, fake.FFmpegPath, 5*time.Second, 5*time.Second)
	defer pool.Close()

	realFile := filepath.Join(t.TempDir(), "real.mp4")
	require.NoError(t, os.WriteFile(realFile, []byte("stub"), 0o600))

	parseCmd := func(raw string) *ParsedCommand {
		toks, err := TokenizeCommand(raw)
		require.NoError(t, err)
		stripped, hadBin := StripLeadingFFmpegBinary(toks)
		return ParseCommand(raw, hadBin, stripped)
	}
	countInputFlags := func(args []string) int {
		n := 0
		for _, a := range args {
			if a == "-i" {
				n++
			}
		}
		return n
	}

	// 1. Partial mode -> single synthetic .mkv (-i count == 1).
	pPartial := buildDryRunProbePlan(parseCmd(`-filter_complex "[0:v]scale=160:120[v];[0:a]anull[a]" -map "[v]" -map "[a]"`), t.TempDir(), pool, ProbeSubtitleAuto)
	require.Equal(t, ProbeInputModeSynthetic, pPartial.inputMode)
	require.Equal(t, 1, countInputFlags(pPartial.args))
	require.Empty(t, pPartial.warnings)

	// 2. Two missing inputs -> strictly 2 `-i` flags (1:1 alignment, no index shift!).
	pTwo := buildDryRunProbePlan(parseCmd(`ffmpeg -i a.mp4 -i b.wav -map 0:v -map 1:a out.mp4`), t.TempDir(), pool, ProbeSubtitleAuto)
	require.Equal(t, ProbeInputModeSynthetic, pTwo.inputMode)
	require.Equal(t, 2, countInputFlags(pTwo.args))

	// 3. Real local file -> real_input mode.
	pReal := buildDryRunProbePlan(parseCmd(`ffmpeg -i "`+realFile+`" -c:v libx264 out.mp4`), t.TempDir(), pool, ProbeSubtitleAuto)
	require.Equal(t, ProbeInputModeReal, pReal.inputMode)
	require.Equal(t, 1, countInputFlags(pReal.args))

	// 4. Original lavfi -> lavfi mode (even when a local file shares the same path/name).
	pLavfi := buildDryRunProbePlan(parseCmd(`ffmpeg -f lavfi -i testsrc2=size=64x64 -f null -`), t.TempDir(), pool, ProbeSubtitleAuto)
	require.Equal(t, ProbeInputModeLavfi, pLavfi.inputMode)
	pLavfiShadow := buildDryRunProbePlan(parseCmd(`ffmpeg -f lavfi -i "`+realFile+`" -f null -`), t.TempDir(), pool, ProbeSubtitleAuto)
	require.Equal(t, ProbeInputModeLavfi, pLavfiShadow.inputMode)

	// 5. Real + missing -> mixed mode with 2 `-i` flags.
	pMixed := buildDryRunProbePlan(parseCmd(`ffmpeg -i "`+realFile+`" -i missing.wav -map 0:v -map 1:a out.mp4`), t.TempDir(), pool, ProbeSubtitleAuto)
	require.Equal(t, ProbeInputModeMixed, pMixed.inputMode)
	require.Equal(t, 2, countInputFlags(pMixed.args))
}

func TestRunLiveProbePreservesInputModeAcrossVerifyDecodeAndEarlyExits(t *testing.T) {
	fake := testutil.NewFakeFFmpeg(t)
	runner := ffexec.Runner{Timeout: 5 * time.Second}
	pool := newSynthPool(t.Context(), runner, fake.FFmpegPath, 5*time.Second, 5*time.Second)
	defer pool.Close()

	parseCmd := func(raw string) *ParsedCommand {
		toks, err := TokenizeCommand(raw)
		require.NoError(t, err)
		stripped, hadBin := StripLeadingFFmpegBinary(toks)
		return ParseCommand(raw, hadBin, stripped)
	}

	// Dangerous option early exit returns ProbeInputModeNone.
	dangerOut := runLiveProbe(t.Context(), liveProbeRequest{
		runner: runner, ffmpeg: fake.FFmpegPath, timeout: 3 * time.Second,
		parsed: parseCmd(`ffmpeg -i http://evil.example/a.mp4 out.mp4`),
	})
	require.Equal(t, "failed", dangerOut.Status)
	require.Equal(t, ProbeInputModeNone, dangerOut.InputMode)

	// VerifyDecode preserves ProbeInputModeSynthetic on decode-verify path.
	decOut := runLiveProbe(t.Context(), liveProbeRequest{
		runner: runner, ffmpeg: fake.FFmpegPath, timeout: 5 * time.Second,
		verifyDecode: true, probeSubtitle: ProbeSubtitleAuto, synth: pool,
		parsed: parseCmd(`ffmpeg -i missing.mp4 -c:v libx264 -c:a aac out.mp4`),
	})
	require.Equal(t, "passed", decOut.Status)
	require.Equal(t, "passed", decOut.DecodeStatus)
	require.Equal(t, ProbeInputModeSynthetic, decOut.InputMode)

	// Concurrent singleflight reuse across goroutines produces identical synth path and cleans up on Close.
	var builtDir string
	var matched atomic.Int32
	done := make(chan string, 4)
	for range 4 {
		go func() {
			p, reason := pool.Get(ProbeSubtitleBitmap)
			if reason == "" && strings.HasSuffix(p, "synth-bitmap.mkv") {
				matched.Add(1)
			}
			done <- p
		}()
	}
	firstPath := <-done
	builtDir = filepath.Dir(firstPath)
	for range 3 {
		require.Equal(t, firstPath, <-done)
	}
	require.Equal(t, int32(4), matched.Load())
	// Staggered post-flight callers reuse the exact cached file without rewriting or truncating it.
	infoBefore, statBeforeErr := os.Stat(firstPath)
	require.NoError(t, statBeforeErr)
	secondPath, secondReason := pool.Get(ProbeSubtitleBitmap)
	require.Empty(t, secondReason)
	require.Equal(t, firstPath, secondPath)
	infoAfter, statAfterErr := os.Stat(firstPath)
	require.NoError(t, statAfterErr)
	require.True(t, infoBefore.ModTime().Equal(infoAfter.ModTime()), "cached synth file must not be rewritten on staggered Get")
	pool.Close()
	_, statErr := os.Stat(builtDir)
	require.ErrorIs(t, statErr, os.ErrNotExist)
}

func TestSynthPoolCancellationFallbackStreamDiagAndMixedSlashUNC(t *testing.T) {
	t.Parallel()

	// 1. Pre-canceled batch context aborts immediately without creating temp dir or spawning FFmpeg.
	canceledCtx, cancel := context.WithCancel(t.Context())
	cancel()
	canceledPool := newSynthPool(canceledCtx, ffexec.Runner{Timeout: 5 * time.Second}, "/nonexistent/ffmpeg", 5*time.Second, 5*time.Second)
	defer canceledPool.Close()
	path, reason := canceledPool.Get(ProbeSubtitleNone)
	require.Empty(t, path)
	require.Contains(t, reason, context.Canceled.Error())
	require.Empty(t, canceledPool.dir)

	// 1b. Pre-canceled context in runLiveProbe fails cleanly without synthetic_probe_fallback or spawning FFmpeg.
	parseCmd := func(raw string) *ParsedCommand {
		toks, err := TokenizeCommand(raw)
		require.NoError(t, err)
		stripped, hadBin := StripLeadingFFmpegBinary(toks)
		return ParseCommand(raw, hadBin, stripped)
	}
	cancelOut := runLiveProbe(canceledCtx, liveProbeRequest{
		runner: ffexec.Runner{Timeout: 5 * time.Second}, ffmpeg: "/nonexistent/ffmpeg", timeout: 5 * time.Second,
		parsed: parseCmd(`ffmpeg -i missing.mp4 -c:v libx264 out.mp4`), synth: canceledPool,
	})
	require.Equal(t, "failed", cancelOut.Status)
	require.Equal(t, ProbeInputModeNone, cancelOut.InputMode)
	require.Empty(t, cancelOut.Diagnostics, "canceled context must not emit synthetic_probe_fallback")
	require.Contains(t, cancelOut.StderrSummary, context.Canceled.Error())

	// 2. Failed synthesis emits synthetic_probe_fallback warning and falls back to legacy lavfi.
	failPool := newSynthPool(t.Context(), ffexec.Runner{Timeout: 2 * time.Second}, filepath.Join(t.TempDir(), "missing-ffmpeg-bin"), 2*time.Second, 2*time.Second)
	defer failPool.Close()
	plan := buildDryRunProbePlan(parseCmd(`ffmpeg -i missing.mp4 -c:v libx264 out.mp4`), t.TempDir(), failPool, ProbeSubtitleAuto)
	require.Equal(t, ProbeInputModeSynthetic, plan.inputMode)
	require.Len(t, plan.warnings, 1)
	require.Equal(t, "synthetic_probe_fallback", plan.warnings[0].Code)
	require.Contains(t, plan.args, "lavfi")

	// 3. diagnoseProbeStderr classifies stream_binding_failed.
	for _, stderrMsg := range []string{
		"Stream specifier ':s:0' in filtergraph description matches no streams.",
		"Error binding filtergraph inputs/outputs: Invalid argument",
	} {
		diags, _ := diagnoseProbeStderr(stderrMsg, parseCmd(`ffmpeg -i a.mkv out.mkv`), "", ".mkv", -1, nil)
		require.Len(t, diags, 1)
		require.Equal(t, "stream_binding_failed", diags[0].Code)
	}

	// 4. Mixed-slash Windows UNC paths (/\host\share and \/host\share) and FFmpeg 7+ -/<opt> file loaders are blocked.
	for _, unc := range []string{`\\evil\share\a.mp4`, `//evil/share/a.mp4`, `/\evil\share\a.mp4`, `\/evil\share\a.mp4`} {
		require.True(t, isUNCPath(unc), "expected UNC detection for %q", unc)
		diags := CheckDangerousProbeOptions(parseCmd(`ffmpeg -i "` + unc + `" out.mp4`))
		require.NotEmpty(t, diags, "expected CheckDangerousProbeOptions to block %q", unc)
		require.Equal(t, "unsafe_probe_option", diags[0].Code)
	}
	for _, rawCmd := range []string{
		`ffmpeg -i a.mp4 -/filter_complex /etc/passwd -map "[v]" out.mp4`,
		`ffmpeg -i a.mp4 -/lavfi secret.txt out.mp4`,
		`ffmpeg -i a.mp4 -/vf:v secret.txt out.mp4`,
		`ffmpeg -i a.mp4 -/metadata secret.txt out.mp4`,
	} {
		diags := CheckDangerousProbeOptions(parseCmd(rawCmd))
		require.NotEmpty(t, diags, "expected CheckDangerousProbeOptions to block file-backed option in %q", rawCmd)
		require.Equal(t, "unsafe_probe_option", diags[0].Code)
	}
}
