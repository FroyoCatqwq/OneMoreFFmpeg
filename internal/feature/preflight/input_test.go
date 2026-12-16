package preflight

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/core/model"
)

func TestRejectUnmountedSMBURL(t *testing.T) {
	_, err := inspectInputTransport("smb://nas/share/movie.mkv", "smb://nas/share/movie.mkv")
	require.Error(t, err)
	require.Contains(t, err.Error(), "smb://")
}

func TestIsAuthenticatedSMBUser(t *testing.T) {
	require.False(t, isAuthenticatedSMBUser(""))
	require.False(t, isAuthenticatedSMBUser("guest"))
	require.False(t, isAuthenticatedSMBUser("Guest"))
	require.False(t, isAuthenticatedSMBUser("ANONYMOUS"))
	require.True(t, isAuthenticatedSMBUser("fr0yo"))
	require.True(t, isAuthenticatedSMBUser("actual-deploy"))
}

func TestCopyFileChunkedIntegrity(t *testing.T) {
	dir := t.TempDir()
	src := filepath.Join(dir, "sample.bin")
	dst := filepath.Join(dir, "staged.bin")

	payload := bytes.Repeat([]byte("OneMoreFFmpeg-SMB-Chunk-Test-0123456789!"), 4096)
	require.NoError(t, os.WriteFile(src, payload, 0o600))

	chunks, written, err := copyFileChunked(context.Background(), src, dst, int64(len(payload)), 32*1024, 4, defaultSMBChunkTimeout)
	require.NoError(t, err)
	require.GreaterOrEqual(t, chunks, 4)
	require.Equal(t, int64(len(payload)), written)

	got, err := os.ReadFile(dst)
	require.NoError(t, err)
	require.Equal(t, payload, got)
}

func TestEvaluateSMBHealthThresholds(t *testing.T) {
	cfg := EffectiveSMBHealthConfig(nil)

	h, reason := EvaluateSMBHealth([]float64{2.1, 3.4, 4.0, 2.8, 3.1}, 0, 85.5, cfg)
	require.True(t, h.Healthy)
	require.Empty(t, reason)
	require.Equal(t, 5, h.Samples)
	require.Equal(t, 0, h.FailedSamples)

	hDrop, reasonDrop := EvaluateSMBHealth([]float64{3.0, 4.0, 3.5, 4.1}, 1, 50.0, cfg)
	require.False(t, hDrop.Healthy)
	require.Contains(t, reasonDrop, "packet loss/disconnect")

	hRTT, reasonRTT := EvaluateSMBHealth([]float64{10.0, 220.0, 15.0, 210.0, 20.0}, 0, 40.0, cfg)
	require.False(t, hRTT.Healthy)
	require.Contains(t, reasonRTT, "p95 RTT")
	require.Contains(t, reasonRTT, "jitter")

	hSlow, reasonSlow := EvaluateSMBHealth([]float64{5.0, 6.0, 5.5, 5.2, 5.8}, 0, 1.2, cfg)
	require.False(t, hSlow.Healthy)
	require.Contains(t, reasonSlow, "throughput")
}

func TestEffectiveSMBHealthConfigPrecedence(t *testing.T) {
	t.Setenv("OMF_SMB_MAX_RTT_MS", "200")
	t.Setenv("OMF_SMB_MAX_JITTER_MS", "95")
	t.Setenv("OMF_SMB_MIN_MBPS", "8")

	fromEnv := EffectiveSMBHealthConfig(nil)
	require.Equal(t, 200.0, fromEnv.MaxP95RTTMs)
	require.Equal(t, 95.0, fromEnv.MaxJitterMs)
	require.Equal(t, 8.0, fromEnv.MinThroughputMBps)

	overridden := EffectiveSMBHealthConfig(&SMBHealthConfig{MaxP95RTTMs: 120})
	require.Equal(t, 120.0, overridden.MaxP95RTTMs)
	require.Equal(t, 95.0, overridden.MaxJitterMs)
	require.Equal(t, 8.0, overridden.MinThroughputMBps)
}

func TestCheckSMBNetworkHealthRejectsImpossibleThreshold(t *testing.T) {
	dir := t.TempDir()
	sample := filepath.Join(dir, "probe.bin")
	require.NoError(t, os.WriteFile(sample, bytes.Repeat([]byte("A"), 512<<10), 0o600))

	okCfg := EffectiveSMBHealthConfig(nil)
	health, err := checkSMBNetworkHealth(context.Background(), sample, 512<<10, okCfg)
	require.NoError(t, err)
	require.True(t, health.Healthy)
	require.Equal(t, 5, health.Samples)

	strictCfg := EffectiveSMBHealthConfig(&SMBHealthConfig{MinThroughputMBps: 1_000_000})
	badHealth, badErr := checkSMBNetworkHealth(context.Background(), sample, 512<<10, strictCfg)
	require.Error(t, badErr)
	require.False(t, badHealth.Healthy)
	require.Contains(t, badErr.Error(), "SMB network condition is too poor")
}

func TestAVS2TenBitDecoderClassification(t *testing.T) {
	davs2Stderr := `[davs2 info]: Manager 19e78bd4aa0: Sequence Resolution: 3840x2160.
[davs2 error]: Dec[ 0] 19e78bd5620: Un-supported bit-depth 10 in this version.`

	require.True(t, hasSevereDecodeError(davs2Stderr))
	require.True(t, hasSevereProbeError(davs2Stderr))
	require.True(t, hasSeverePlaybackError(davs2Stderr))

	reason, hint := ClassifyFailure("decoder", "libdavs2", "cpu", davs2Stderr, nil, nil)
	require.Equal(t, ReasonDecoderBitdepthUnsupported, reason)
	require.Contains(t, hint, "10-bit")
}

func TestPreflightStatusAndTagFiltering(t *testing.T) {
	sf, err := NormalizeStatusFilters([]string{"verified", "failed", "unavailable", "skipped"})
	require.NoError(t, err)
	require.Equal(t, []string{
		FilterStatusVerified,
		FilterStatusDeclaredButFailed,
		FilterStatusNotDeclared,
		FilterStatusSkipped,
	}, sf)

	tf, err := NormalizeTagFilters([]string{"[hwaccel]", "video", "audio", "sub"})
	require.NoError(t, err)
	require.Equal(t, []string{"hwaccel", "video", "audio", "subtitle"}, tf)

	_, err = NormalizeStatusFilters([]string{"bogus"})
	require.Error(t, err)
	_, err = NormalizeTagFilters([]string{"bogus"})
	require.Error(t, err)

	base := model.PreflightData{
		Schema:         model.PreflightSchema,
		InstallationID: "inst-test",
		Fingerprint:    strings.Repeat("a", 64),
		Scope:          "hardware",
		CollectedAt:    "2026-12-16T00:00:00Z",
		Checks: []model.PreflightCheck{
			{Kind: "hwaccel", Name: "cuda", Declared: true, Status: model.PreflightStatusSupported, Verified: true},
			{Kind: "hwaccel", Name: "qsv", Declared: true, Status: model.PreflightStatusDeclaredButFailed},
			{Kind: "encoder", Name: "h264_nvenc", MediaType: "video", Declared: true, Status: model.PreflightStatusSupported, Verified: true},
			{Kind: "encoder", Name: "aac_mf", MediaType: "audio", Declared: true, Status: model.PreflightStatusSupported, Verified: false},
			{Kind: "encoder", Name: "missing_enc", MediaType: "video", Declared: false, Status: model.PreflightStatusNotDeclared},
			{Kind: "encoder", Name: "dsd_enc", MediaType: "audio", Declared: true, Status: model.PreflightStatusSkipped},
		},
	}
	base.Summary = buildPreflightSummary(base.Checks, base.FormatProbes)
	require.Equal(t, 6, base.Summary.Total)
	require.Equal(t, 3, base.Summary.Supported)
	require.Equal(t, 2, base.Summary.Verified)

	// Only verified ("真支持"): cuda + h264_nvenc (excludes unverified aac_mf).
	onlyVerified := ApplyOutputFilters(base, []string{FilterStatusVerified}, nil)
	require.Equal(t, 2, onlyVerified.Summary.Total)
	require.Equal(t, 2, onlyVerified.Summary.Verified)
	require.Equal(t, 6, onlyVerified.UnfilteredTotal)
	require.Len(t, onlyVerified.Checks, 2)

	// Tag filter [hwaccel] + status supported: only cuda.
	hwOnly := ApplyOutputFilters(base, []string{FilterStatusSupported}, []string{"hwaccel"})
	require.Equal(t, 1, hwOnly.Summary.Total)
	require.Equal(t, "cuda", hwOnly.Checks[0].Name)
}

func TestProgressTrackerEmitsNoticeAfterDelaySynctest(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		var buf bytes.Buffer
		tracker := newProbeProgressTracker(&buf, "checks", 2, time.Now)
		tracker.Start("h264_nvenc")
		time.Sleep(defaultProgressInitialDelay + 100*time.Millisecond)
		synctest.Wait()
		tracker.Done("h264_nvenc")
		tracker.Close()

		out := buf.String()
		require.Contains(t, out, "still probing, please wait")
		require.Contains(t, out, "finished checks (1/2")
	})
}
