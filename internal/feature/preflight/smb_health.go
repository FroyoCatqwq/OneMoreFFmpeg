package preflight

import (
	"context"
	"fmt"
	"math"
	"os"
	"slices"
	"strconv"
	"strings"
	"time"

	apperrors "github.com/FroyoCatqwq/OneMoreFFmpeg/internal/core/errors"
	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/core/model"
	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/infra/logging"
)

const (
	defaultSMBMaxP95RTTMs    = 150.0
	defaultSMBMaxJitterMs    = 80.0
	defaultSMBMinThroughput  = 5.0 // MiB/s
	defaultSMBSampleCount    = 5
	defaultSMBSampleBytes    = 64 << 10 // 64 KiB latency/jitter probe read
	defaultSMBThroughputSize = 2 << 20  // up to 2 MiB throughput probe read
	defaultSMBSampleTimeout  = 1500 * time.Millisecond
	defaultSMBChunkTimeout   = 10 * time.Second
)

// SMBHealthConfig defines thresholds for gating SMB input reads when the
// underlying network is unstable, high-latency, lossy, or too slow.
type SMBHealthConfig struct {
	MaxP95RTTMs       float64
	MaxJitterMs       float64
	MinThroughputMBps float64
	SampleCount       int
	SampleTimeout     time.Duration
	ChunkTimeout      time.Duration
}

// EffectiveSMBHealthConfig resolves thresholds in precedence order:
// explicit flag (>0) > OMF_SMB_* env var > built-in strict practical defaults.
func EffectiveSMBHealthConfig(override *SMBHealthConfig) SMBHealthConfig {
	return EffectiveSMBHealthConfigWithBase(nil, override)
}

// EffectiveSMBHealthConfigWithBase resolves thresholds in precedence order:
// explicit CLI flag (override) > OMF_SMB_* env var > config.toml (base) > built-in defaults.
func EffectiveSMBHealthConfigWithBase(base, override *SMBHealthConfig) SMBHealthConfig {
	cfg := SMBHealthConfig{
		MaxP95RTTMs:       defaultSMBMaxP95RTTMs,
		MaxJitterMs:       defaultSMBMaxJitterMs,
		MinThroughputMBps: defaultSMBMinThroughput,
		SampleCount:       defaultSMBSampleCount,
		SampleTimeout:     defaultSMBSampleTimeout,
		ChunkTimeout:      defaultSMBChunkTimeout,
	}
	if base != nil {
		if base.MaxP95RTTMs > 0 {
			cfg.MaxP95RTTMs = base.MaxP95RTTMs
		}
		if base.MaxJitterMs > 0 {
			cfg.MaxJitterMs = base.MaxJitterMs
		}
		if base.MinThroughputMBps > 0 {
			cfg.MinThroughputMBps = base.MinThroughputMBps
		}
	}
	if v, ok := parsePositiveEnvFloat("OMF_SMB_MAX_RTT_MS"); ok {
		cfg.MaxP95RTTMs = v
	}
	if v, ok := parsePositiveEnvFloat("OMF_SMB_MAX_JITTER_MS"); ok {
		cfg.MaxJitterMs = v
	}
	if v, ok := parsePositiveEnvFloat("OMF_SMB_MIN_MBPS"); ok {
		cfg.MinThroughputMBps = v
	}
	if override != nil {
		if override.MaxP95RTTMs > 0 {
			cfg.MaxP95RTTMs = override.MaxP95RTTMs
		}
		if override.MaxJitterMs > 0 {
			cfg.MaxJitterMs = override.MaxJitterMs
		}
		if override.MinThroughputMBps > 0 {
			cfg.MinThroughputMBps = override.MinThroughputMBps
		}
		if override.SampleCount > 0 {
			cfg.SampleCount = override.SampleCount
		}
		if override.SampleTimeout > 0 {
			cfg.SampleTimeout = override.SampleTimeout
		}
		if override.ChunkTimeout > 0 {
			cfg.ChunkTimeout = override.ChunkTimeout
		}
	}
	return cfg
}

func parsePositiveEnvFloat(key string) (float64, bool) {
	raw := strings.TrimSpace(os.Getenv(key))
	if raw == "" {
		return 0, false
	}
	v, err := strconv.ParseFloat(raw, 64)
	if err != nil || v <= 0 || math.IsNaN(v) || math.IsInf(v, 0) {
		return 0, false
	}
	return v, true
}

// EvaluateSMBHealth evaluates sampled probe latencies, failures, and measured
// throughput against cfg, returning structured metrics and a rejection reason
// (empty when healthy).
func EvaluateSMBHealth(rttsMs []float64, failedSamples int, throughputMBps float64, cfg SMBHealthConfig) (model.PreflightSMBHealth, string) {
	total := len(rttsMs) + failedSamples
	health := model.PreflightSMBHealth{
		Samples:        total,
		FailedSamples:  failedSamples,
		ThroughputMBps: round2(throughputMBps),
	}
	if len(rttsMs) > 0 {
		sorted := slices.Clone(rttsMs)
		slices.Sort(sorted)
		var sum float64
		for _, v := range sorted {
			sum += v
		}
		avg := sum / float64(len(sorted))
		p95Idx := int(math.Ceil(0.95*float64(len(sorted)))) - 1
		if p95Idx < 0 {
			p95Idx = 0
		}
		if p95Idx >= len(sorted) {
			p95Idx = len(sorted) - 1
		}
		// Compute RFC-style inter-sample jitter (mean absolute difference between
		// consecutive samples) so a single cold-seek outlier does not distort a
		// steady LAN link, while oscillating/unstable links report high jitter.
		var jitter float64
		if len(rttsMs) > 1 {
			var diffSum float64
			for i := 1; i < len(rttsMs); i++ {
				diffSum += math.Abs(rttsMs[i] - rttsMs[i-1])
			}
			jitter = diffSum / float64(len(rttsMs)-1)
		}
		health.AvgRTTMs = round2(avg)
		health.P95RTTMs = round2(sorted[p95Idx])
		health.JitterMs = round2(jitter)
	}

	var failures []string
	if failedSamples > 0 {
		failures = append(failures, fmt.Sprintf("%d/%d probe read(s) timed out or failed (packet loss/disconnect)", failedSamples, total))
	}
	if len(rttsMs) == 0 {
		failures = append(failures, "no successful SMB probe reads completed")
	} else {
		if cfg.MaxP95RTTMs > 0 && health.P95RTTMs > cfg.MaxP95RTTMs {
			failures = append(failures, fmt.Sprintf("p95 RTT %.1fms exceeds limit %.1fms", health.P95RTTMs, cfg.MaxP95RTTMs))
		}
		if cfg.MaxJitterMs > 0 && health.JitterMs > cfg.MaxJitterMs {
			failures = append(failures, fmt.Sprintf("jitter %.1fms exceeds limit %.1fms", health.JitterMs, cfg.MaxJitterMs))
		}
	}
	if cfg.MinThroughputMBps > 0 && throughputMBps < cfg.MinThroughputMBps {
		failures = append(failures, fmt.Sprintf("throughput %.2f MiB/s is below minimum %.2f MiB/s", throughputMBps, cfg.MinThroughputMBps))
	}

	if len(failures) > 0 {
		health.Healthy = false
		return health, strings.Join(failures, "; ")
	}
	health.Healthy = true
	return health, ""
}

// checkSMBNetworkHealth probes an SMB file's active connection before staging:
// it runs N bounded ReadAt latency/jitter samples (detecting drops/stalls) plus
// a small sequential read to measure effective throughput. Poor network links
// are rejected with OMF-E1004 before any large transfer begins.
func checkSMBNetworkHealth(ctx context.Context, path string, totalSize int64, cfg SMBHealthConfig) (model.PreflightSMBHealth, error) {
	f, err := os.Open(path)
	if err != nil {
		return model.PreflightSMBHealth{}, apperrors.New(apperrors.E1004, "SMB network health check could not open input file").
			WithCause(err.Error()).
			WithDetails(map[string]any{"input": path})
	}
	defer func() { _ = f.Close() }()

	sampleCount := max(cfg.SampleCount, 3)
	sampleLen := min(int64(defaultSMBSampleBytes), totalSize)
	if sampleLen < 1 {
		sampleLen = 1
	}

	rtts := make([]float64, 0, sampleCount)
	failed := 0

	// 1 tiny warm-up read (4 KiB) to wake sleeping NAS disks / negotiate SMB
	// credits without skewing latency/jitter metrics; still fails immediately on
	// disconnect or timeout.
	warmLen := int(min(int64(4<<10), totalSize))
	if warmLen < 1 {
		warmLen = 1
	}
	if _, wErr := readAtWithTimeout(ctx, f, warmLen, 0, max(cfg.SampleTimeout, 2*time.Second)); wErr != nil {
		failed++
	}

	// Spread sample offsets across the file to reduce OS page-cache bias.
	for i := range sampleCount {
		if failed > 0 {
			break
		}
		var offset int64
		if totalSize > sampleLen && sampleCount > 1 {
			maxOff := totalSize - sampleLen
			offset = (maxOff * int64(i)) / int64(sampleCount-1)
		}
		start := time.Now()
		_, rErr := readAtWithTimeout(ctx, f, int(sampleLen), offset, cfg.SampleTimeout)
		elapsedMs := float64(time.Since(start).Microseconds()) / 1000.0
		if rErr != nil {
			failed++
			continue
		}
		rtts = append(rtts, elapsedMs)
	}

	// Measure sustained read throughput on up to 2 MiB (or file size if smaller).
	var throughputMBps float64
	if failed == 0 && totalSize > 0 {
		tpLen := min(int64(defaultSMBThroughputSize), totalSize)
		tpOffset := int64(0)
		if totalSize > tpLen*2 {
			tpOffset = totalSize / 3
		}
		tpStart := time.Now()
		n, tpErr := readAtWithTimeout(ctx, f, int(tpLen), tpOffset, max(cfg.SampleTimeout*2, 3*time.Second))
		tpElapsed := time.Since(tpStart).Seconds()
		if tpErr != nil {
			failed++
		} else if n > 0 {
			if tpElapsed <= 0 {
				tpElapsed = 0.0001
			}
			throughputMBps = (float64(n) / (1024 * 1024)) / tpElapsed
		}
	}

	health, reason := EvaluateSMBHealth(rtts, failed, throughputMBps, cfg)
	logging.LogProbe(ctx, "preflight smb network health check",
		"tool", "preflight", "phase", "smb_health",
		"healthy", health.Healthy,
		"samples", health.Samples,
		"failed_samples", health.FailedSamples,
		"avg_rtt_ms", health.AvgRTTMs,
		"p95_rtt_ms", health.P95RTTMs,
		"jitter_ms", health.JitterMs,
		"throughput_mbps", health.ThroughputMBps)

	if !health.Healthy {
		return health, apperrors.New(apperrors.E1004,
			"SMB network condition is too poor or unstable for safe preflight reads ("+reason+"); copy the file locally or improve network quality").
			WithDetails(map[string]any{
				"input":               path,
				"samples":             health.Samples,
				"failed_samples":      health.FailedSamples,
				"avg_rtt_ms":          health.AvgRTTMs,
				"p95_rtt_ms":          health.P95RTTMs,
				"jitter_ms":           health.JitterMs,
				"throughput_mbps":     health.ThroughputMBps,
				"max_p95_rtt_ms":      cfg.MaxP95RTTMs,
				"max_jitter_ms":       cfg.MaxJitterMs,
				"min_throughput_mbps": cfg.MinThroughputMBps,
			})
	}
	return health, nil
}

func readAtWithTimeout(ctx context.Context, f *os.File, length int, offset int64, timeout time.Duration) (int, error) {
	if timeout <= 0 {
		timeout = defaultSMBSampleTimeout
	}
	type res struct {
		n   int
		err error
	}
	ch := make(chan res, 1)
	go func() {
		buf := make([]byte, length)
		n, err := readFullAt(f, buf, offset)
		ch <- res{n: n, err: err}
	}()
	timer := time.NewTimer(timeout)
	defer timer.Stop()
	select {
	case r := <-ch:
		return r.n, r.err
	case <-ctx.Done():
		return 0, ctx.Err()
	case <-timer.C:
		return 0, fmt.Errorf("SMB read timed out after %s at offset %d", timeout, offset)
	}
}

func round2(v float64) float64 {
	return math.Round(v*100) / 100
}
