package input_test

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/feature/preflight/input"
)

func TestRejectUnmountedSMBURL(t *testing.T) {
	_, err := input.InspectTransport("smb://nas/share/movie.mkv", "smb://nas/share/movie.mkv")
	require.Error(t, err)
	require.Contains(t, err.Error(), "smb://")
}

func TestIsAuthenticatedSMBUser(t *testing.T) {
	require.False(t, input.IsAuthenticatedSMBUser(""))
	require.False(t, input.IsAuthenticatedSMBUser("guest"))
	require.False(t, input.IsAuthenticatedSMBUser("Guest"))
	require.False(t, input.IsAuthenticatedSMBUser("ANONYMOUS"))
	require.True(t, input.IsAuthenticatedSMBUser("fr0yo"))
	require.True(t, input.IsAuthenticatedSMBUser("actual-deploy"))
}

func TestCopyFileChunkedIntegrity(t *testing.T) {
	dir := t.TempDir()
	src := filepath.Join(dir, "sample.bin")
	dst := filepath.Join(dir, "staged.bin")

	payload := bytes.Repeat([]byte("OneMoreFFmpeg-SMB-Chunk-Test-0123456789!"), 4096)
	require.NoError(t, os.WriteFile(src, payload, 0o600))

	chunks, written, err := input.CopyFileChunked(context.Background(), src, dst, int64(len(payload)), 32*1024, 4, input.DefaultSMBChunkTimeout)
	require.NoError(t, err)
	require.GreaterOrEqual(t, chunks, 4)
	require.Equal(t, int64(len(payload)), written)

	got, err := os.ReadFile(dst)
	require.NoError(t, err)
	require.Equal(t, payload, got)
}

func TestEvaluateSMBHealthThresholds(t *testing.T) {
	cfg := input.EffectiveSMBHealthConfig(nil)

	h, reason := input.EvaluateSMBHealth([]float64{2.1, 3.4, 4.0, 2.8, 3.1}, 0, 85.5, cfg)
	require.True(t, h.Healthy)
	require.Empty(t, reason)
	require.Equal(t, 5, h.Samples)
	require.Equal(t, 0, h.FailedSamples)

	hDrop, reasonDrop := input.EvaluateSMBHealth([]float64{3.0, 4.0, 3.5, 4.1}, 1, 50.0, cfg)
	require.False(t, hDrop.Healthy)
	require.Contains(t, reasonDrop, "packet loss/disconnect")

	hRTT, reasonRTT := input.EvaluateSMBHealth([]float64{10.0, 220.0, 15.0, 210.0, 20.0}, 0, 40.0, cfg)
	require.False(t, hRTT.Healthy)
	require.Contains(t, reasonRTT, "p95 RTT")
	require.Contains(t, reasonRTT, "jitter")

	hSlow, reasonSlow := input.EvaluateSMBHealth([]float64{5.0, 6.0, 5.5, 5.2, 5.8}, 0, 1.2, cfg)
	require.False(t, hSlow.Healthy)
	require.Contains(t, reasonSlow, "throughput")
}

func TestEffectiveSMBHealthConfigPrecedence(t *testing.T) {
	t.Setenv("OMF_SMB_MAX_RTT_MS", "200")
	t.Setenv("OMF_SMB_MAX_JITTER_MS", "95")
	t.Setenv("OMF_SMB_MIN_MBPS", "8")

	fromEnv := input.EffectiveSMBHealthConfig(nil)
	require.Equal(t, 200.0, fromEnv.MaxP95RTTMs)
	require.Equal(t, 95.0, fromEnv.MaxJitterMs)
	require.Equal(t, 8.0, fromEnv.MinThroughputMBps)

	overridden := input.EffectiveSMBHealthConfig(&input.SMBHealthConfig{MaxP95RTTMs: 120})
	require.Equal(t, 120.0, overridden.MaxP95RTTMs)
	require.Equal(t, 95.0, overridden.MaxJitterMs)
	require.Equal(t, 8.0, overridden.MinThroughputMBps)
}

func TestSMBHealthPrecedenceWithConfigBase(t *testing.T) {
	t.Setenv("OMF_SMB_MAX_RTT_MS", "")
	t.Setenv("OMF_SMB_MAX_JITTER_MS", "")
	t.Setenv("OMF_SMB_MIN_MBPS", "")

	base := &input.SMBHealthConfig{MaxP95RTTMs: 220, MaxJitterMs: 95, MinThroughputMBps: 12}
	eff := input.EffectiveSMBHealthConfigWithBase(base, nil)
	require.InDelta(t, 220, eff.MaxP95RTTMs, 0.01)
	require.InDelta(t, 95, eff.MaxJitterMs, 0.01)
	require.InDelta(t, 12, eff.MinThroughputMBps, 0.01)

	t.Setenv("OMF_SMB_MAX_RTT_MS", "300")
	effEnv := input.EffectiveSMBHealthConfigWithBase(base, nil)
	require.InDelta(t, 300, effEnv.MaxP95RTTMs, 0.01)

	effCLI := input.EffectiveSMBHealthConfigWithBase(base, &input.SMBHealthConfig{MaxP95RTTMs: 111})
	require.InDelta(t, 111, effCLI.MaxP95RTTMs, 0.01)
	require.InDelta(t, 95, effCLI.MaxJitterMs, 0.01)
}

func TestCheckSMBNetworkHealthRejectsImpossibleThreshold(t *testing.T) {
	dir := t.TempDir()
	sample := filepath.Join(dir, "probe.bin")
	require.NoError(t, os.WriteFile(sample, bytes.Repeat([]byte("A"), 512<<10), 0o600))

	okCfg := input.EffectiveSMBHealthConfig(nil)
	health, err := input.CheckSMBNetworkHealth(context.Background(), sample, 512<<10, okCfg)
	require.NoError(t, err)
	require.True(t, health.Healthy)
	require.Equal(t, 5, health.Samples)

	strictCfg := input.EffectiveSMBHealthConfig(&input.SMBHealthConfig{MinThroughputMBps: 1_000_000})
	badHealth, badErr := input.CheckSMBNetworkHealth(context.Background(), sample, 512<<10, strictCfg)
	require.Error(t, badErr)
	require.False(t, badHealth.Healthy)
	require.Contains(t, badErr.Error(), "SMB network condition is too poor")
}

func TestHasSevereDecodeError(t *testing.T) {
	davs2Stderr := `[davs2 info]: Manager 19e78bd4aa0: Sequence Resolution: 3840x2160.
[davs2 error]: Dec[ 0] 19e78bd5620: Un-supported bit-depth 10 in this version.`
	require.True(t, input.HasSevereDecodeError(davs2Stderr))
	require.False(t, input.HasSevereDecodeError("frame=1 fps=0.0 q=-0.0 Lsize=N/A"))
}
