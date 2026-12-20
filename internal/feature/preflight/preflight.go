// Package preflight verifies whether FFmpeg-declared encoders (video, audio,
// image, subtitle), decoders, hwaccels, filters, and output format x encoder
// combinations are genuinely runnable on the active host using fast 1-2 frame
// short-chain FFmpeg probes.
package preflight

import (
	"context"
	"io"
	"os"
	"regexp"
	"runtime"
	"slices"
	"strings"
	"time"

	apperrors "github.com/FroyoCatqwq/OneMoreFFmpeg/internal/core/errors"
	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/core/model"
	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/feature/capabilities"
	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/feature/hardware"
	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/infra/ffexec"
	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/infra/logging"
)

const (
	defaultProbeTimeout = 8 * time.Second
	defaultWaitDelay    = 500 * time.Millisecond
	defaultMaxOutput    = 512 << 10
	preflightCacheTTL   = 10 * time.Minute
	preflightCacheVer   = "preflight-v9"
)

var (
	safeIdentifierPattern = regexp.MustCompile(`^[A-Za-z0-9_.-]+$`)
	validMediaTypes       = []string{"video", "audio", "image", "subtitle"}
)

// Options configures a preflight run.
type Options struct {
	Installation     model.Installation
	All              bool     // --all: probe all declared non-experimental encoders (+ hwaccels, or all matching encoders for --format)
	Scope            string   // optional preset scope: hardware | all
	MediaTypes       []string // --media-type: video | audio | image | subtitle (comma-separated or repeatable)
	Codec            string   // single real FFmpeg encoder (--codec)
	Codecs           []string // multiple real FFmpeg encoders / '+' combos / 'all' (--codecs or alias --encoder)
	Decoders         []string // targeted decoders (--decoder)
	HWAccels         []string // targeted hwaccels (--hwaccel)
	Filters          []string // targeted filters (--filter)
	Format           string   // output container/format or image extension for compatibility probes (--format)
	SubtitleMode     string   // --subtitle-mode: soft (default) | burn | both | none
	SubtitleFormat   string   // --subtitle-format: auto (default) | srt | ass | vtt | pgs | dvdsub | dvbsub
	Input            string   // --input: optional local or authenticated SMB2/SMB3 media file (mapped drive or UNC)
	ChunkSizeBytes   int64    // optional chunk size for SMB/large input staging (default 4 MiB)
	StatusFilters    []string // --status: filter output by supported|verified|declared_but_failed|not_declared|skipped
	TagFilters       []string // --tag: filter output by hwaccel|video|audio|image|subtitle|decoder|filter|encoder|format
	SMBHealthConfig  *SMBHealthConfig
	VerifyPlay       bool // --verify-play: additionally verify muxed outputs with headless ffplay playback
	Timeout          time.Duration
	MaxParallel      int
	Refresh          bool
	NoCache          bool
	CacheDir         string
	DataRoot         string
	SkipHardware     bool
	HardwareOverride *model.HardwareData
	ProgressWriter   io.Writer // optional stderr writer for >2s wait/progress notices (nil disables)
	Now              func() time.Time
}

// Runner executes preflight probes against an FFmpeg installation.
type Runner struct {
	Exec      ffexec.Runner
	Collector *capabilities.Collector
}

func New() *Runner {
	return &Runner{
		Exec: ffexec.Runner{
			Timeout:        defaultProbeTimeout,
			WaitDelay:      defaultWaitDelay,
			MaxOutputBytes: defaultMaxOutput,
		},
		Collector: capabilities.New(),
	}
}

// Run executes the requested preflight probes and returns structured results.
func (r *Runner) Run(ctx context.Context, opts Options) (model.PreflightData, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	if err := ValidateOptions(opts); err != nil {
		return model.PreflightData{}, err
	}
	if opts.Installation.FFmpeg == "" {
		return model.PreflightData{}, apperrors.New(apperrors.E1002, "ffmpeg executable is required")
	}
	info, err := os.Stat(opts.Installation.FFmpeg)
	if err != nil || info.IsDir() {
		return model.PreflightData{}, apperrors.New(apperrors.E1002, "ffmpeg executable not found")
	}
	if runtime.GOOS != "windows" && info.Mode().Perm()&0o111 == 0 {
		return model.PreflightData{}, apperrors.New(apperrors.E1005, "ffmpeg is not executable")
	}

	nowFn := opts.Now
	if nowFn == nil {
		nowFn = time.Now
	}
	sweepStaleProbeTempDirs(ctx, opts, nowFn())
	if opts.Timeout <= 0 {
		opts.Timeout = defaultProbeTimeout
	}
	if opts.MaxParallel <= 0 {
		opts.MaxParallel = defaultParallelism()
	}

	effectiveScope := resolveEffectiveScope(opts)
	hw, warnings := collectPreflightHardware(ctx, opts, nowFn)

	fingerprint, fingerprintStrength := computePreflightFingerprintWithStrength(opts, effectiveScope, hw)

	validatedInput, err := validatePreflightInput(ctx, opts)
	if err != nil {
		return model.PreflightData{}, err
	}

	statusFilters, err := NormalizeStatusFilters(opts.StatusFilters)
	if err != nil {
		return model.PreflightData{}, err
	}
	tagFilters, err := NormalizeTagFilters(opts.TagFilters)
	if err != nil {
		return model.PreflightData{}, err
	}

	cacheDir, cached, cacheHit, err := tryLoadPreflightCache(ctx, opts, effectiveScope, fingerprint, validatedInput)
	if err != nil {
		return model.PreflightData{}, err
	}
	if cacheHit {
		return ApplyOutputFilters(cached.Normalize(), statusFilters, tagFilters), nil
	}

	ffprobe := resolveSiblingTool(opts.Installation.FFprobe, opts.Installation.FFmpeg, "ffprobe")
	staged, err := r.stageValidatedInput(ctx, opts.Installation.FFmpeg, ffprobe, opts, validatedInput)
	if err != nil {
		return model.PreflightData{}, err
	}
	if staged != nil {
		defer staged.Close()
	}

	logging.LogProbe(ctx, "preflight started",
		"tool", "preflight", "phase", "start",
		"scope", effectiveScope, "format", opts.Format,
		"verify_play", opts.VerifyPlay, "parallel", opts.MaxParallel, "timeout", opts.Timeout.String())

	declared, declWarnings, err := r.collectDeclaredCatalog(ctx, opts, effectiveScope)
	if err != nil {
		return model.PreflightData{}, err
	}
	warnings = append(warnings, declWarnings...)

	var checks []model.PreflightCheck
	var formatProbes []model.PreflightFormatProbe
	if strings.TrimSpace(opts.Format) != "" {
		var fmtWarnings []model.Warning
		formatProbes, fmtWarnings, err = r.runFormatProbes(ctx, opts.Installation.FFmpeg, opts, declared, hw, staged)
		if err != nil {
			return model.PreflightData{}, err
		}
		warnings = append(warnings, fmtWarnings...)
	}
	if effectiveScope != "format" {
		tasks := planProbeTasks(effectiveScope, opts, declared, hw)
		checks = r.runCheckTasks(ctx, opts.Installation.FFmpeg, tasks, declared, opts, hw, staged)
	}

	inputInfo, inputWarnings := extractStagedInputInfoAndWarnings(staged)
	warnings = append(warnings, inputWarnings...)

	annotateVerificationStages(checks, formatProbes, staged)
	data := model.PreflightData{
		Schema:              model.PreflightSchema,
		InstallationID:      opts.Installation.ID,
		Fingerprint:         fingerprint,
		FingerprintStrength: fingerprintStrength,
		Scope:               effectiveScope,
		SubtitleMode:        normalizeSubtitleMode(opts.SubtitleMode),
		SubtitleFormat:      normalizeSubtitleFormat(opts.SubtitleFormat),
		InputSource:         inputInfo,
		CollectedAt:         nowFn().UTC().Format(time.RFC3339),
		HardwareSummary:     summarizeHardware(hw),
		Summary:             buildPreflightSummary(checks, formatProbes),
		Checks:              checks,
		FormatProbes:        formatProbes,
		Warnings:            warnings,
	}.Normalize()

	if cacheDir != "" {
		if w := writePreflightCache(cacheDir, fingerprint, data); w != nil {
			data.Warnings = append(data.Warnings, *w)
		}
	}
	return ApplyOutputFilters(data, statusFilters, tagFilters), nil
}

func collectPreflightHardware(ctx context.Context, opts Options, nowFn func() time.Time) (*model.HardwareData, []model.Warning) {
	if opts.HardwareOverride != nil {
		cp := opts.HardwareOverride.Normalize()
		return &cp, nil
	}
	if opts.SkipHardware {
		return nil, nil
	}
	collected, hwErr := hardware.Collect(ctx, hardware.Options{
		DataRoot: opts.DataRoot,
		Now:      nowFn,
	})
	if hwErr != nil {
		return nil, []model.Warning{{
			Code:    string(apperrors.W1002),
			Message: "hardware probe failed; continuing preflight without host hardware metadata",
			Details: map[string]any{"cause": hwErr.Error()},
		}}
	}
	return &collected, collected.Warnings
}

func tryLoadPreflightCache(
	ctx context.Context,
	opts Options,
	effectiveScope, fingerprint string,
	validatedInput *validatedInput,
) (string, model.PreflightData, bool, error) {
	if opts.NoCache {
		return "", model.PreflightData{}, false, nil
	}
	cacheDir, err := resolvePreflightCacheDir(opts.CacheDir)
	if err != nil {
		return "", model.PreflightData{}, false, err
	}
	if opts.Refresh {
		return cacheDir, model.PreflightData{}, false, nil
	}
	cached, ok := readPreflightCache(cacheDir, fingerprint, opts.Installation.ID)
	if !ok {
		return cacheDir, model.PreflightData{}, false, nil
	}
	cached.CacheHit = true
	if validatedInput != nil && cached.InputSource != nil && validatedInput.SMBHealth != nil {
		cp := *validatedInput.SMBHealth
		cached.InputSource.SMBHealth = &cp
	}
	logging.LogProbe(ctx, "preflight cache hit (skipping input clip staging)",
		"tool", "preflight", "phase", "cache",
		"scope", effectiveScope, "cache_hit", true,
		"verify_play", opts.VerifyPlay,
		"checks", len(cached.Checks), "format_probes", len(cached.FormatProbes))
	return cacheDir, cached, true, nil
}

func extractStagedInputInfoAndWarnings(staged *stagedInput) (*model.PreflightInputInfo, []model.Warning) {
	if staged == nil {
		return nil, nil
	}
	cp := staged.Info
	var warnings []model.Warning
	if staged.HasVideo && !staged.VideoDecodeOK {
		warnings = append(warnings, model.Warning{
			Code:    string(apperrors.W1002),
			Message: "input video stream failed 1-frame decode check: " + staged.VideoDecodeHint,
			Details: map[string]any{
				"stream":        "video",
				"decode_reason": staged.VideoDecodeReason,
				"decode_error":  staged.VideoDecodeError,
			},
		})
	}
	if staged.HasAudio && !staged.AudioDecodeOK {
		warnings = append(warnings, model.Warning{
			Code:    string(apperrors.W1002),
			Message: "input audio stream failed decode check: " + staged.AudioDecodeHint,
			Details: map[string]any{
				"stream":        "audio",
				"decode_reason": staged.AudioDecodeReason,
				"decode_error":  staged.AudioDecodeError,
			},
		})
	}
	return &cp, warnings
}

func annotateVerificationStages(checks []model.PreflightCheck, formatProbes []model.PreflightFormatProbe, staged *stagedInput) {
	inputDecoded := staged != nil && (staged.VideoDecodeOK || staged.AudioDecodeOK)
	for i := range checks {
		checks[i].VerificationStage = deriveVerificationStage(checks[i].Status, checks[i].Verified, checks[i].VerifyStages, inputDecoded)
	}
	for i := range formatProbes {
		formatProbes[i].VerificationStage = deriveVerificationStage(formatProbes[i].Status, formatProbes[i].Verified, formatProbes[i].VerifyStages, inputDecoded)
	}
}

func deriveVerificationStage(status string, verified bool, stages []string, inputDecoded bool) string {
	switch status {
	case model.PreflightStatusNotDeclared:
		return "not_declared"
	case model.PreflightStatusSkipped:
		return "skipped"
	case model.PreflightStatusDeclaredButFailed:
		return "failed"
	case model.PreflightStatusSupported:
		if slices.Contains(stages, "ffplay") {
			return "playback_verified"
		}
		if verified || len(stages) > 0 {
			return "output_verified"
		}
		if inputDecoded {
			return "input_decode_verified"
		}
		return "smoke_tested"
	default:
		return ""
	}
}

func defaultParallelism() int {
	n := runtime.NumCPU()
	if n < 4 {
		return 4
	}
	if n > 10 {
		return 10
	}
	return n
}

func summarizeHardware(hw *model.HardwareData) *model.HardwareSummary {
	if hw == nil {
		return nil
	}
	var vendors, discrete, integrated []string
	for _, g := range hw.GPUs {
		if g.Kind == "virtual" {
			continue
		}
		vendors = appendUnique(vendors, g.Vendor)
		switch g.Kind {
		case "discrete":
			discrete = append(discrete, g.Name)
		case "integrated":
			integrated = append(integrated, g.Name)
		}
	}
	s := model.HardwareSummary{
		OS:                hw.Host.OS,
		Arch:              hw.Host.Arch,
		WSL:               hw.Host.WSL,
		PhysicalCores:     hw.CPU.PhysicalCores,
		LogicalCores:      hw.CPU.LogicalCores,
		SIMD:              slices.Clone(hw.CPU.SIMD),
		GPUVendors:        vendors,
		DiscreteGPUs:      discrete,
		IntegratedGPUs:    integrated,
		CandidateBackends: slices.Clone(hw.CandidateBackends),
	}.Normalize()
	return &s
}

func buildPreflightSummary(checks []model.PreflightCheck, formats []model.PreflightFormatProbe) model.PreflightSummary {
	var s model.PreflightSummary
	countStatus := func(status string, verified bool) {
		s.Total++
		switch status {
		case model.PreflightStatusSupported:
			s.Supported++
			if verified {
				s.Verified++
			}
		case model.PreflightStatusDeclaredButFailed:
			s.DeclaredButFailed++
		case model.PreflightStatusNotDeclared:
			s.NotDeclared++
		case model.PreflightStatusSkipped:
			s.Skipped++
		}
	}
	for _, c := range checks {
		countStatus(c.Status, c.Verified)
	}
	for _, f := range formats {
		countStatus(f.Status, f.Verified)
	}
	return s
}

func appendUnique(items []string, val string) []string {
	if val == "" || slices.Contains(items, val) {
		return items
	}
	return append(items, val)
}

func normalizeSubtitleMode(raw string) string {
	m := strings.ToLower(strings.TrimSpace(raw))
	if m == "" {
		return SubtitleModeSoft
	}
	return m
}

func normalizeSubtitleFormat(raw string) string {
	f := strings.ToLower(strings.TrimSpace(raw))
	if f == "" {
		return "auto"
	}
	return f
}

func sortedKeys[V any](m map[string]V) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	slices.Sort(keys)
	return keys
}
