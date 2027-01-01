package checkargs

import (
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/infra/ffexec"
)

func parseTestCmd(t *testing.T, raw string) *ParsedCommand {
	t.Helper()
	toks, err := TokenizeCommand(raw)
	require.NoError(t, err)
	stripped, hadBin := StripLeadingFFmpegBinary(toks)
	return ParseCommand(raw, hadBin, stripped)
}

func TestSyntheticProbeBT709ColorTagsAcrossProfilesAndFallback(t *testing.T) {
	t.Parallel()

	for _, profile := range []string{ProbeSubtitleNone, ProbeSubtitleText, ProbeSubtitleBitmap} {
		dir := t.TempDir()
		tmpOut := filepath.Join(dir, "synth-"+profile+".tmp.mkv")
		args, err := buildSynthProfileArgs(profile, dir, tmpOut)
		require.NoError(t, err)

		require.True(t, slices.ContainsFunc(args, func(a string) bool {
			return strings.Contains(a, "testsrc2=") && strings.Contains(a, synthBT709Setparams)
		}), "profile %s must tag testsrc2 with frame-level BT.709 setparams: %v", profile, args)

		joined := strings.Join(args, " ")
		require.Contains(t, joined, "-color_primaries bt709")
		require.Contains(t, joined, "-color_trc bt709")
		require.Contains(t, joined, "-colorspace bt709")
		require.Contains(t, joined, "-color_range tv")
	}

	// Legacy lavfi fallback (when synthPool fails) must also attach frame-level BT.709 setparams.
	failPool := newSynthPool(t.Context(), ffexec.Runner{Timeout: 2 * time.Second}, filepath.Join(t.TempDir(), "missing-ffmpeg-bin"), 2*time.Second, 2*time.Second)
	defer failPool.Close()
	plan := buildDryRunProbePlan(parseTestCmd(t, `ffmpeg -i missing.mp4 -c:v libx264 out.mp4`), t.TempDir(), failPool, ProbeSubtitleAuto)
	require.True(t, slices.ContainsFunc(plan.args, func(a string) bool {
		return strings.Contains(a, "testsrc2=") && strings.Contains(a, synthBT709Setparams)
	}), "legacy lavfi fallback must attach BT.709 setparams: %v", plan.args)
}

func TestDiagnoseProbeStderrColorspaceMismatchPrecedence(t *testing.T) {
	t.Parallel()

	parsed := parseTestCmd(t, `ffmpeg -i in.mkv -vf zscale=t=linear:npl=100 -c:v libx264 out.mp4`)

	colorspaceCases := []struct {
		name   string
		stderr string
	}{
		{
			name: "zscale_code_3074_with_filter_init_and_format_lines",
			stderr: "[Parsed_zscale_0 @ 000001] code 3074: no path between colorspaces\n" +
				"Impossible to convert between the formats supported by the filter\n" +
				"Error initializing filter 'zscale' with args 't=linear:npl=100'",
		},
		{
			name:   "no_path_between_colorspaces",
			stderr: "[Parsed_zscale_0 @ 0x1] no path between colorspaces",
		},
		{
			name:   "unsupported_input_primaries",
			stderr: "[Parsed_colorspace_0 @ 0x1] Unsupported input primaries 2 (unknown)",
		},
		{
			name:   "unsupported_input_transfer",
			stderr: "[Parsed_colorspace_0 @ 0x1] Unsupported input transfer characteristics 2 (unknown)",
		},
		{
			name:   "unsupported_input_color",
			stderr: "[Parsed_colorspace_0 @ 0x1] Unsupported input color properties",
		},
	}

	for _, tc := range colorspaceCases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			diags, _ := diagnoseProbeStderr(tc.stderr, parsed, "", ".mp4", -1, nil)
			require.Len(t, diags, 1)
			require.Equal(t, "colorspace_mismatch", diags[0].Code)
			require.Equal(t, "error", diags[0].Severity)
			require.Contains(t, diags[0].Suggestion, "setparams")
		})
	}

	// Non-colorspace errors must continue to classify into their existing categories.
	pixDiags, _ := diagnoseProbeStderr("Impossible to convert between the formats supported by the filter 'graph 0 input'", parsed, "", ".mp4", -1, nil)
	require.Len(t, pixDiags, 1)
	require.Equal(t, "pixel_format_mismatch", pixDiags[0].Code)

	fltDiags, _ := diagnoseProbeStderr("Error initializing filter 'scale' with args 'bad=1'", parsed, "", ".mp4", -1, nil)
	require.Len(t, fltDiags, 1)
	require.Equal(t, "invalid_filter_option", fltDiags[0].Code)
}

func findRealFFmpegForColorTest(t *testing.T) string {
	t.Helper()
	if envBin := strings.TrimSpace(os.Getenv("OMF_TEST_REAL_FFMPEG")); envBin != "" {
		if st, err := os.Stat(envBin); err == nil && !st.IsDir() {
			return envBin
		}
	}
	if p, err := exec.LookPath("ffmpeg"); err == nil {
		return p
	}
	t.Skip("real ffmpeg binary not found on PATH or OMF_TEST_REAL_FFMPEG")
	return ""
}

func ffmpegHasFilter(t *testing.T, ffmpegBin, filterName string) bool {
	t.Helper()
	runner := ffexec.Runner{Timeout: 5 * time.Second}
	res, err := runner.Run(t.Context(), ffmpegBin, "-hide_banner", "-h", "filter="+filterName)
	if err != nil || res.ExitCode != 0 {
		return false
	}
	return strings.Contains(res.Stdout, "Filter "+filterName)
}

func TestLiveSyntheticProbeSupportsZscaleAndColorspaceFilters(t *testing.T) {
	ffmpegBin := findRealFFmpegForColorTest(t)
	runner := ffexec.Runner{Timeout: 10 * time.Second}
	pool := newSynthPool(t.Context(), runner, ffmpegBin, 10*time.Second, 10*time.Second)
	defer pool.Close()

	if ffmpegHasFilter(t, ffmpegBin, "zscale") && ffmpegHasFilter(t, ffmpegBin, "tonemap") {
		t.Run("zscale_hdr_to_sdr_tonemap", func(t *testing.T) {
			raw := `ffmpeg -i missing_hdr.mkv -vf "zscale=t=linear:npl=100,format=gbrpf32le,zscale=p=bt709,tonemap=tonemap=hable:desat=0,zscale=t=bt709:m=bt709:r=tv,format=yuv420p" -f null -`
			out := runLiveProbe(t.Context(), liveProbeRequest{
				runner:        runner,
				ffmpeg:        ffmpegBin,
				timeout:       10 * time.Second,
				probeSubtitle: ProbeSubtitleAuto,
				synth:         pool,
				parsed:        parseTestCmd(t, raw),
			})
			require.Equal(t, "passed", out.Status, "zscale HDR->SDR tonemap should pass on BT.709-tagged synthetic input; stderr=%s", out.RawStderr)
			require.Equal(t, ProbeInputModeSynthetic, out.InputMode)
		})
	}

	if ffmpegHasFilter(t, ffmpegBin, "colorspace") {
		t.Run("colorspace_bt709", func(t *testing.T) {
			raw := `ffmpeg -i missing_input.mkv -vf "colorspace=all=bt709:trc=bt709" -f null -`
			out := runLiveProbe(t.Context(), liveProbeRequest{
				runner:        runner,
				ffmpeg:        ffmpegBin,
				timeout:       10 * time.Second,
				probeSubtitle: ProbeSubtitleAuto,
				synth:         pool,
				parsed:        parseTestCmd(t, raw),
			})
			require.Equal(t, "passed", out.Status, "colorspace filter should pass on BT.709-tagged synthetic input; stderr=%s", out.RawStderr)
			require.Equal(t, ProbeInputModeSynthetic, out.InputMode)
		})
	}
}
