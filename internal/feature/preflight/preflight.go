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
	preflightCacheVer   = "preflight-v7"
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

// ValidateOptions validates required targets, scope, media types, format, and
// encoder/decoder/hwaccel/filter identifiers.
func ValidateOptions(opts Options) error {
	scope := strings.ToLower(strings.TrimSpace(opts.Scope))
	if scope != "" {
		switch scope {
		case "hardware", "all":
		default:
			return apperrors.New(apperrors.E7005, "invalid preflight scope (expected hardware or all; bare auto scope was removed — use --all or explicit targets)").
				WithDetails(map[string]any{"scope": opts.Scope, "allowed": []string{"hardware", "all"}})
		}
	}

	for _, rawMT := range opts.MediaTypes {
		mt := strings.ToLower(strings.TrimSpace(rawMT))
		if !slices.Contains(validMediaTypes, mt) {
			return apperrors.New(apperrors.E7005, "invalid --media-type (expected video, audio, image, or subtitle)").
				WithDetails(map[string]any{"flag": "--media-type", "value": rawMT, "allowed": validMediaTypes})
		}
	}

	if rawCodec := strings.TrimSpace(opts.Codec); rawCodec != "" {
		if strings.ContainsAny(rawCodec, ",+") {
			return apperrors.New(apperrors.E7005, "--codec accepts only a single encoder; use --codecs for multiple encoders or '+' combinations").
				WithDetails(map[string]any{"flag": "--codec", "value": opts.Codec})
		}
		if !safeIdentifierPattern.MatchString(rawCodec) {
			return apperrors.New(apperrors.E7005, "invalid identifier for --codec").
				WithDetails(map[string]any{"flag": "--codec", "value": opts.Codec})
		}
	}

	hasFormat := strings.TrimSpace(opts.Format) != ""
	for _, raw := range opts.Codecs {
		trimmed := strings.TrimSpace(raw)
		if trimmed == "" {
			return apperrors.New(apperrors.E7005, "empty identifier for --codecs").
				WithDetails(map[string]any{"flag": "--codecs", "value": raw})
		}
		if strings.Contains(trimmed, "+") {
			if !hasFormat {
				return apperrors.New(apperrors.E7005, "'+' encoder combinations require --format").
					WithDetails(map[string]any{"flag": "--codecs", "value": trimmed})
			}
			for p := range strings.SplitSeq(trimmed, "+") {
				p = strings.TrimSpace(p)
				if p == "" || !safeIdentifierPattern.MatchString(p) {
					return apperrors.New(apperrors.E7005, "invalid encoder identifier in '+' combination for --codecs").
						WithDetails(map[string]any{"flag": "--codecs", "value": trimmed})
				}
			}
			continue
		}
		if !safeIdentifierPattern.MatchString(trimmed) {
			return apperrors.New(apperrors.E7005, "invalid identifier for --codecs").
				WithDetails(map[string]any{"flag": "--codecs", "value": raw})
		}
	}

	checkList := func(flag string, values []string) error {
		for _, v := range values {
			trimmed := strings.TrimSpace(v)
			if trimmed == "" || !safeIdentifierPattern.MatchString(trimmed) {
				return apperrors.New(apperrors.E7005, "invalid identifier for "+flag).
					WithDetails(map[string]any{"flag": flag, "value": v})
			}
		}
		return nil
	}
	if err := checkList("--decoder", opts.Decoders); err != nil {
		return err
	}
	if err := checkList("--hwaccel", opts.HWAccels); err != nil {
		return err
	}
	if err := checkList("--filter", opts.Filters); err != nil {
		return err
	}
	if hasFormat && !safeIdentifierPattern.MatchString(strings.TrimPrefix(strings.TrimSpace(opts.Format), ".")) {
		return apperrors.New(apperrors.E7005, "invalid identifier for --format").
			WithDetails(map[string]any{"flag": "--format", "value": opts.Format})
	}
	if sm := strings.ToLower(strings.TrimSpace(opts.SubtitleMode)); sm != "" && !slices.Contains(validSubtitleModes, sm) {
		return apperrors.New(apperrors.E7005, "invalid --subtitle-mode (expected soft, burn, both, or none)").
			WithDetails(map[string]any{"flag": "--subtitle-mode", "value": opts.SubtitleMode, "allowed": validSubtitleModes})
	}
	if sf := strings.ToLower(strings.TrimSpace(opts.SubtitleFormat)); sf != "" && !slices.Contains(validSubtitleFormats, sf) {
		return apperrors.New(apperrors.E7005, "invalid --subtitle-format (expected auto, srt, ass, vtt, pgs, dvdsub, or dvbsub)").
			WithDetails(map[string]any{"flag": "--subtitle-format", "value": opts.SubtitleFormat, "allowed": validSubtitleFormats})
	}
	if _, err := NormalizeStatusFilters(opts.StatusFilters); err != nil {
		return err
	}
	if _, err := NormalizeTagFilters(opts.TagFilters); err != nil {
		return err
	}

	// Require explicit targets: bare `one-more-ffmpeg preflight` is rejected.
	hasTargets := opts.All ||
		scope != "" ||
		len(requestedEncoders(opts)) > 0 ||
		len(opts.Decoders) > 0 ||
		len(opts.HWAccels) > 0 ||
		len(opts.Filters) > 0 ||
		hasFormat
	if !hasTargets {
		return apperrors.New(apperrors.E7001,
			"preflight requires explicit targets (use --all, --scope hardware, --codec, --codecs, --decoder, --hwaccel, --filter, or --format with --codec/--codecs/--all)").
			WithDetails(map[string]any{
				"examples": []string{
					"one-more-ffmpeg preflight --all",
					"one-more-ffmpeg preflight --all --media-type video,audio",
					"one-more-ffmpeg preflight --codec h264_nvenc",
					"one-more-ffmpeg preflight --format mp4 --codecs libx264+aac,mpeg1video+mp2",
					"one-more-ffmpeg preflight --format mp4 --all",
				},
			})
	}

	// Require explicit encoder(s) or --all when --format is specified.
	if hasFormat && !opts.All && scope != "all" && len(requestedEncoders(opts)) == 0 {
		return apperrors.New(apperrors.E7001,
			"preflight --format requires explicit encoder(s) via --codec, --codecs, or --all").
			WithDetails(map[string]any{
				"format": opts.Format,
				"examples": []string{
					"one-more-ffmpeg preflight --format " + opts.Format + " --all",
					"one-more-ffmpeg preflight --format " + opts.Format + " --codecs libx264+aac,mpeg1video+mp2",
					"one-more-ffmpeg preflight --format " + opts.Format + " --codec libx264",
				},
			})
	}

	return nil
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

	var hw *model.HardwareData
	var warnings []model.Warning
	if opts.HardwareOverride != nil {
		cp := opts.HardwareOverride.Normalize()
		hw = &cp
	} else if !opts.SkipHardware {
		collected, hwErr := hardware.Collect(ctx, hardware.Options{
			DataRoot: opts.DataRoot,
			Now:      nowFn,
		})
		if hwErr != nil {
			warnings = append(warnings, model.Warning{
				Code:    string(apperrors.W1002),
				Message: "hardware probe failed; continuing preflight without host hardware metadata",
				Details: map[string]any{"cause": hwErr.Error()},
			})
		} else {
			hw = &collected
			warnings = append(warnings, collected.Warnings...)
		}
	}

	fingerprint := computePreflightFingerprint(opts, effectiveScope, hw)

	// Validate & stage optional --input (local or mounted authenticated SMB2/3)
	// before consulting cache so SMB1 / guest / missing-file gates always fire.
	ffprobe := resolveSiblingTool(opts.Installation.FFprobe, opts.Installation.FFmpeg, "ffprobe")
	staged, err := r.preparePreflightInput(ctx, opts.Installation.FFmpeg, ffprobe, opts)
	if err != nil {
		return model.PreflightData{}, err
	}
	if staged != nil {
		defer staged.Close()
	}

	statusFilters, err := NormalizeStatusFilters(opts.StatusFilters)
	if err != nil {
		return model.PreflightData{}, err
	}
	tagFilters, err := NormalizeTagFilters(opts.TagFilters)
	if err != nil {
		return model.PreflightData{}, err
	}

	cacheDir := ""
	if !opts.NoCache {
		var cacheErr error
		cacheDir, cacheErr = resolvePreflightCacheDir(opts.CacheDir)
		if cacheErr != nil {
			return model.PreflightData{}, cacheErr
		}
		if !opts.Refresh {
			if cached, ok := readPreflightCache(cacheDir, fingerprint, opts.Installation.ID); ok {
				cached.CacheHit = true
				logging.LogProbe(ctx, "preflight cache hit",
					"tool", "preflight", "phase", "cache",
					"scope", effectiveScope, "cache_hit", true,
					"checks", len(cached.Checks), "format_probes", len(cached.FormatProbes))
				return ApplyOutputFilters(cached.Normalize(), statusFilters, tagFilters), nil
			}
		}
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

	var inputInfo *model.PreflightInputInfo
	if staged != nil {
		cp := staged.Info
		inputInfo = &cp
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
	}

	summary := buildPreflightSummary(checks, formatProbes)
	data := model.PreflightData{
		Schema:          model.PreflightSchema,
		Experimental:    true,
		InstallationID:  opts.Installation.ID,
		Fingerprint:     fingerprint,
		Scope:           effectiveScope,
		SubtitleMode:    normalizeSubtitleMode(opts.SubtitleMode),
		SubtitleFormat:  normalizeSubtitleFormat(opts.SubtitleFormat),
		InputSource:     inputInfo,
		CollectedAt:     nowFn().UTC().Format(time.RFC3339),
		HardwareSummary: summarizeHardware(hw),
		Summary:         summary,
		Checks:          checks,
		FormatProbes:    formatProbes,
		Warnings:        warnings,
	}.Normalize()

	if cacheDir != "" {
		if w := writePreflightCache(cacheDir, fingerprint, data); w != nil {
			data.Warnings = append(data.Warnings, *w)
		}
	}
	return ApplyOutputFilters(data, statusFilters, tagFilters), nil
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

func requestedEncoders(opts Options) []string {
	var out []string
	if single := strings.TrimSpace(opts.Codec); single != "" {
		out = appendUnique(out, single)
	}
	for _, raw := range opts.Codecs {
		if trimmed := strings.TrimSpace(raw); trimmed != "" {
			out = appendUnique(out, trimmed)
		}
	}
	return out
}

func resolveEffectiveScope(opts Options) string {
	explicit := strings.ToLower(strings.TrimSpace(opts.Scope))
	hasFormat := strings.TrimSpace(opts.Format) != ""
	hasOtherTargets := len(opts.Decoders) > 0 || len(opts.HWAccels) > 0 || len(opts.Filters) > 0

	if hasFormat && !hasOtherTargets && explicit != "hardware" {
		return "format"
	}
	if opts.All || explicit == "all" {
		return "all"
	}
	if explicit == "hardware" {
		return "hardware"
	}
	return "targeted"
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
