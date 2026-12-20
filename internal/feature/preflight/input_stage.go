package preflight

import (
	"context"
	"time"

	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/core/model"
	preflightinput "github.com/FroyoCatqwq/OneMoreFFmpeg/internal/feature/preflight/input"
	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/infra/ffexec"
)

// SMBHealthConfig defines thresholds for gating SMB input reads when the
// underlying network is unstable, high-latency, lossy, or too slow.
type SMBHealthConfig = preflightinput.SMBHealthConfig

// DarwinSMBShare describes one mounted SMB share returned by `smbutil statshares -a`.
type DarwinSMBShare = preflightinput.DarwinSMBShare

type (
	stagedInput    = preflightinput.Staged
	validatedInput = preflightinput.Validated
)

// EffectiveSMBHealthConfig resolves thresholds in precedence order:
// explicit flag (>0) > OMF_SMB_* env var > built-in strict practical defaults.
func EffectiveSMBHealthConfig(override *SMBHealthConfig) SMBHealthConfig {
	return preflightinput.EffectiveSMBHealthConfig(override)
}

// EffectiveSMBHealthConfigWithBase resolves thresholds in precedence order:
// explicit CLI flag (override) > OMF_SMB_* env var > caller base > built-in defaults.
func EffectiveSMBHealthConfigWithBase(base, override *SMBHealthConfig) SMBHealthConfig {
	return preflightinput.EffectiveSMBHealthConfigWithBase(base, override)
}

// EvaluateSMBHealth evaluates sampled probe latencies, failures, and measured
// throughput against cfg.
func EvaluateSMBHealth(rttsMs []float64, failedSamples int, throughputMBps float64, cfg SMBHealthConfig) (model.PreflightSMBHealth, string) {
	return preflightinput.EvaluateSMBHealth(rttsMs, failedSamples, throughputMBps, cfg)
}

// ParseDarwinSmbUtilStatshares parses `smbutil statshares -a` stdout on macOS.
func ParseDarwinSmbUtilStatshares(output string) []DarwinSMBShare {
	return preflightinput.ParseDarwinSmbUtilStatshares(output)
}

// EvaluateDarwinSMBShare validates SMB2/SMB3 dialect and authentication state.
func EvaluateDarwinSMBShare(share DarwinSMBShare) (dialect string, authenticated bool, errReason string) {
	return preflightinput.EvaluateDarwinSMBShare(share)
}

func validatePreflightInput(ctx context.Context, opts Options) (*validatedInput, error) {
	return preflightinput.Validate(ctx, opts.Input, opts.SMBHealthConfig)
}

func hasSevereDecodeError(stderr string) bool {
	return preflightinput.HasSevereDecodeError(stderr)
}

func (r *Runner) stageValidatedInput(
	ctx context.Context,
	ffmpeg, ffprobe string,
	opts Options,
	validated *validatedInput,
) (*stagedInput, error) {
	return preflightinput.Stage(ctx, preflightinput.StageOptions{
		FFmpeg:         ffmpeg,
		FFprobe:        ffprobe,
		ChunkSizeBytes: opts.ChunkSizeBytes,
		Timeout:        opts.Timeout,
		ExecRunner:     func(timeout time.Duration) ffexec.Runner { return r.execRunner(timeout) },
		CreateTempDir:  func(prefix string) (string, error) { return createProbeTempDir(opts, prefix) },
		CleanupDir:     cleanupProbeDir,
		RemoveFile:     removeProbeFile,
		ClassifyFailure: func(target, stderr string, err error) (string, string, string) {
			reason, hint := ClassifyFailure("decoder", target, "cpu", stderr, err, nil)
			if reason == ReasonUnknownError {
				reason = ReasonInputDecodeFailed
			}
			return reason, hint, stderrSummary(stderr)
		},
	}, validated)
}
