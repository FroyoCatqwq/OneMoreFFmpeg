package preflight

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/core/model"
	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/testutil"
)

func baseCacheOpts(inputPath string) Options {
	return Options{
		Installation: model.Installation{
			ID:                  "inst-cache-audit",
			Fingerprint:         strings.Repeat("1", 64),
			VersionStdoutSHA256: strings.Repeat("2", 64),
		},
		Codec:   "libx264",
		Timeout: 5 * time.Second,
		Input:   inputPath,
	}
}

func TestPreflightFingerprintChangesAcrossAllDimensions(t *testing.T) {
	dir := t.TempDir()
	inFile := filepath.Join(dir, "sample.mp4")
	require.NoError(t, os.WriteFile(inFile, []byte("0123456789abcdef"), 0o600))

	hw := &model.HardwareData{
		CandidateBackends: []string{"cuda", "nvenc"},
		GPUs:              []model.GPUAdapter{{Vendor: "nvidia", Kind: "discrete", Name: "RTX 4060", DriverVersion: "566.14"}},
		Runtimes:          []model.RuntimeProbe{{Name: "cuda", Available: true, Version: "12.6"}},
	}

	base := computePreflightFingerprint(baseCacheOpts(inFile), "targeted", hw)
	assert.Len(t, base, 64)

	// Same inputs must produce identical fingerprint.
	assert.Equal(t, base, computePreflightFingerprint(baseCacheOpts(inFile), "targeted", hw))

	// Mutating scope, codec, verify_play, format, timeout, hardware, or input size/mtime must invalidate.
	t.Run("scope_change", func(t *testing.T) {
		assert.NotEqual(t, base, computePreflightFingerprint(baseCacheOpts(inFile), "format", hw))
	})
	t.Run("codec_change", func(t *testing.T) {
		o := baseCacheOpts(inFile)
		o.Codec = "libx265"
		assert.NotEqual(t, base, computePreflightFingerprint(o, "targeted", hw))
	})
	t.Run("verify_play_change", func(t *testing.T) {
		o := baseCacheOpts(inFile)
		o.VerifyPlay = true
		assert.NotEqual(t, base, computePreflightFingerprint(o, "targeted", hw))
	})
	t.Run("driver_version_change", func(t *testing.T) {
		hw2 := *hw
		hw2.GPUs = []model.GPUAdapter{{Vendor: "nvidia", Kind: "discrete", Name: "RTX 4060", DriverVersion: "570.00"}}
		assert.NotEqual(t, base, computePreflightFingerprint(baseCacheOpts(inFile), "targeted", &hw2))
	})
	t.Run("input_path_change_same_content", func(t *testing.T) {
		inFile2 := filepath.Join(dir, "sample-copy.mp4")
		require.NoError(t, os.WriteFile(inFile2, []byte("0123456789abcdef"), 0o600))
		assert.NotEqual(t, base, computePreflightFingerprint(baseCacheOpts(inFile2), "targeted", hw))
	})
	t.Run("input_size_change", func(t *testing.T) {
		inSize := filepath.Join(dir, "size.mp4")
		require.NoError(t, os.WriteFile(inSize, []byte("short"), 0o600))
		fp1 := computePreflightFingerprint(baseCacheOpts(inSize), "targeted", hw)
		require.NoError(t, os.WriteFile(inSize, []byte("much-longer-payload"), 0o600))
		fp2 := computePreflightFingerprint(baseCacheOpts(inSize), "targeted", hw)
		assert.NotEqual(t, fp1, fp2)
	})
}

func TestPreflightCacheRoundTripAndInstallationMismatch(t *testing.T) {
	cacheDir := filepath.Join(t.TempDir(), "preflight-cache")
	fp := strings.Repeat("a", 64)
	sample := model.PreflightData{
		Schema:         model.PreflightSchema,
		InstallationID: "inst-1",
		Fingerprint:    fp,
		Scope:          "targeted",
		Checks:         []model.PreflightCheck{{Name: "libx264", Status: "supported"}},
	}
	require.Nil(t, writePreflightCache(cacheDir, fp, sample))

	got, ok := readPreflightCache(cacheDir, fp, "inst-1")
	require.True(t, ok)
	assert.Equal(t, "libx264", got.Checks[0].Name)

	// Different installation ID must not reuse the cached entry.
	_, ok = readPreflightCache(cacheDir, fp, "inst-2")
	assert.False(t, ok)
}

func TestPreflightRespectsPreCanceledContext(t *testing.T) {
	fake := testutil.NewFakeFFmpeg(t)
	ctx, cancel := context.WithCancel(t.Context())
	cancel()

	_, err := New().Run(ctx, Options{
		Installation: model.Installation{
			ID:          "inst-cancel",
			Fingerprint: strings.Repeat("d", 64),
			RootDir:     fake.Dir,
			FFmpeg:      fake.FFmpegPath,
			FFprobe:     fake.FFprobePath,
			FFplay:      fake.FFplayPath,
		},
		Codec:            "libx264",
		NoCache:          true,
		Timeout:          2 * time.Second,
		HardwareOverride: &model.HardwareData{Schema: model.HardwareSchema},
	})
	require.Error(t, err)
}

func TestAuditP0_CacheFingerprintDetectsContentChangeWithSameSizeAndMtime(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "same-meta.bin")
	fixedTime := time.Date(2026, 12, 17, 12, 0, 0, 0, time.UTC)

	// Small file (<= 4 MiB) uses full_sha256.
	require.NoError(t, os.WriteFile(path, []byte("AAAAAAAAAAAAAAAA"), 0o600))
	require.NoError(t, os.Chtimes(path, fixedTime, fixedTime))
	fp1, s1 := computePreflightFingerprintWithStrength(baseCacheOpts(path), "targeted", nil)
	assert.Equal(t, FingerprintStrengthFullSHA256, s1)

	require.NoError(t, os.WriteFile(path, []byte("BBBBBBBBBBBBBBBB"), 0o600))
	require.NoError(t, os.Chtimes(path, fixedTime, fixedTime))
	fp2, s2 := computePreflightFingerprintWithStrength(baseCacheOpts(path), "targeted", nil)
	assert.Equal(t, FingerprintStrengthFullSHA256, s2)
	assert.NotEqual(t, fp1, fp2, "small file content change with preserved size+mtime must invalidate cache")

	// No input file reports params_only strength.
	_, sNone := computePreflightFingerprintWithStrength(baseCacheOpts(""), "targeted", nil)
	assert.Equal(t, FingerprintStrengthParamsOnly, sNone)

	// Large file (> 4 MiB) uses sampled_sha256 (head/mid/tail) and detects mutation with preserved size+mtime.
	largePath := filepath.Join(dir, "large-sample.bin")
	buf := make([]byte, smallInputFullHashMaxBytes+128*1024)
	require.NoError(t, os.WriteFile(largePath, buf, 0o600))
	require.NoError(t, os.Chtimes(largePath, fixedTime, fixedTime))
	lfp1, ls1 := computePreflightFingerprintWithStrength(baseCacheOpts(largePath), "targeted", nil)
	assert.Equal(t, FingerprintStrengthSampledSHA256, ls1)

	// Mutate tail bytes without changing size or mtime.
	buf[len(buf)-16] = 0xFF
	require.NoError(t, os.WriteFile(largePath, buf, 0o600))
	require.NoError(t, os.Chtimes(largePath, fixedTime, fixedTime))
	lfp2, ls2 := computePreflightFingerprintWithStrength(baseCacheOpts(largePath), "targeted", nil)
	assert.Equal(t, FingerprintStrengthSampledSHA256, ls2)
	assert.NotEqual(t, lfp1, lfp2, "large file tail content change with preserved size+mtime must invalidate cache")
}

func TestDeriveVerificationStageSemantics(t *testing.T) {
	assert.Equal(t, "smoke_tested", deriveVerificationStage(model.PreflightStatusSupported, false, nil, false))
	assert.Equal(t, "input_decode_verified", deriveVerificationStage(model.PreflightStatusSupported, false, nil, true))
	assert.Equal(t, "output_verified", deriveVerificationStage(model.PreflightStatusSupported, true, []string{"ffprobe", "decode"}, false))
	assert.Equal(t, "playback_verified", deriveVerificationStage(model.PreflightStatusSupported, true, []string{"ffprobe", "decode", "ffplay"}, false))
	assert.Equal(t, "failed", deriveVerificationStage(model.PreflightStatusDeclaredButFailed, false, nil, false))
	assert.Equal(t, "not_declared", deriveVerificationStage(model.PreflightStatusNotDeclared, false, nil, false))
	assert.Equal(t, "skipped", deriveVerificationStage(model.PreflightStatusSkipped, false, nil, false))
}
