// Package preflight verifies whether FFmpeg-declared encoders, decoders,
// hwaccels, filters, and muxer x codec combinations are genuinely runnable on
// the active host using fast 1-2 frame lavfi short-chain probes, and produces
// declarative hardware acceleration recommendations via expr-lang/expr.
package preflight

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"slices"
	"strings"
	"sync"
	"time"

	"golang.org/x/sync/errgroup"

	apperrors "github.com/FroyoCatqwq/OneMoreFFmpeg/internal/core/errors"
	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/core/model"
	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/feature/capabilities"
	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/feature/hardware"
	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/infra/cache"
	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/infra/checksum"
	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/infra/ffexec"
	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/infra/paths"
)

const (
	defaultProbeTimeout = 3 * time.Second
	defaultWaitDelay    = 500 * time.Millisecond
	defaultMaxOutput    = 512 << 10
	defaultMaxParallel  = 4
	preflightCacheTTL   = 10 * time.Minute
	preflightCacheVer   = "preflight-v1"
)

var safeIdentifierPattern = regexp.MustCompile(`^[A-Za-z0-9_.-]+$`)

// Options configures a preflight run.
type Options struct {
	Installation     model.Installation
	Scope            string   // auto | hardware | all (or derived targeted | muxer)
	Encoders         []string // targeted encoders (or video encoders for --muxer)
	Decoders         []string // targeted decoders
	HWAccels         []string // targeted hwaccels
	Filters          []string // targeted filters
	Muxer            string   // container muxer for muxer x codec probe
	AudioEncoder     string   // optional audio encoder for --muxer
	Codecs           []string // codec families for recommendations (h264,hevc,av1) or --muxer --codecs common
	Prefer           string   // speed | balanced | quality (default: balanced)
	Timeout          time.Duration
	MaxParallel      int
	Refresh          bool
	NoCache          bool
	CacheDir         string
	DataRoot         string
	SkipHardware     bool
	HardwareOverride *model.HardwareData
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

type declaredCatalog struct {
	encoders map[string]model.CapabilityEntry
	decoders map[string]model.CapabilityEntry
	hwaccels map[string]model.CapabilityEntry
	filters  map[string]model.CapabilityEntry
	muxers   map[string]model.CapabilityEntry
}

func (d declaredCatalog) hasEncoder(name string) bool { _, ok := d.encoders[name]; return ok }
func (d declaredCatalog) hasDecoder(name string) bool { _, ok := d.decoders[name]; return ok }
func (d declaredCatalog) hasHWAccel(name string) bool { _, ok := d.hwaccels[name]; return ok }
func (d declaredCatalog) hasFilter(name string) bool  { _, ok := d.filters[name]; return ok }
func (d declaredCatalog) hasMuxer(name string) bool   { _, ok := d.muxers[name]; return ok }

func (d declaredCatalog) isAudioEncoder(name string) bool {
	if entry, ok := d.encoders[name]; ok && strings.HasPrefix(entry.Flags, "A") {
		return true
	}
	switch strings.ToLower(name) {
	case "aac", "libfdk_aac", "libmp3lame", "libopus", "opus", "flac", "libvorbis", "vorbis", "ac3", "eac3", "pcm_s16le", "alac", "libopencore_amrnb":
		return true
	}
	return false
}

func (d declaredCatalog) isAudioFilter(name string) bool {
	if entry, ok := d.filters[name]; ok {
		return strings.Contains(entry.Description, "A->A") || strings.Contains(entry.Flags, "A")
	}
	switch strings.ToLower(name) {
	case "anull", "volume", "aresample", "loudnorm", "atempo":
		return true
	}
	return false
}

type probeTask struct {
	Kind        string // hwaccel | encoder | decoder | filter
	Name        string
	MediaType   string
	CodecFamily string
	Backend     string
}

// ValidateOptions validates user-supplied scope, prefer, and target identifiers.
func ValidateOptions(opts Options) error {
	scope := strings.ToLower(strings.TrimSpace(opts.Scope))
	if scope != "" {
		switch scope {
		case "auto", "hardware", "all":
		default:
			return apperrors.New(apperrors.E7005, "invalid preflight scope (expected auto, hardware, or all)").
				WithDetails(map[string]any{"scope": opts.Scope, "allowed": []string{"auto", "hardware", "all"}})
		}
	}
	prefer := strings.ToLower(strings.TrimSpace(opts.Prefer))
	if prefer != "" {
		switch prefer {
		case "speed", "balanced", "quality":
		default:
			return apperrors.New(apperrors.E7005, "invalid preflight prefer mode (expected speed, balanced, or quality)").
				WithDetails(map[string]any{"prefer": opts.Prefer, "allowed": []string{"speed", "balanced", "quality"}})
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
	if err := checkList("--encoder", opts.Encoders); err != nil {
		return err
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
	if err := checkList("--codecs", opts.Codecs); err != nil {
		return err
	}
	if opts.Muxer != "" && !safeIdentifierPattern.MatchString(strings.TrimSpace(opts.Muxer)) {
		return apperrors.New(apperrors.E7005, "invalid identifier for --muxer").
			WithDetails(map[string]any{"flag": "--muxer", "value": opts.Muxer})
	}
	if opts.AudioEncoder != "" && !safeIdentifierPattern.MatchString(strings.TrimSpace(opts.AudioEncoder)) {
		return apperrors.New(apperrors.E7005, "invalid identifier for --audio-encoder").
			WithDetails(map[string]any{"flag": "--audio-encoder", "value": opts.AudioEncoder})
	}
	if opts.AudioEncoder != "" && strings.TrimSpace(opts.Muxer) == "" {
		return apperrors.New(apperrors.E7001, "--audio-encoder requires --muxer")
	}
	return nil
}

// Run executes the requested preflight probes and builds recommendations.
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
	if opts.Timeout <= 0 {
		opts.Timeout = defaultProbeTimeout
	}
	if opts.MaxParallel <= 0 {
		opts.MaxParallel = defaultMaxParallel
	}
	prefer := strings.ToLower(strings.TrimSpace(opts.Prefer))
	if prefer == "" {
		prefer = "balanced"
	}
	opts.Prefer = prefer

	effectiveScope := resolveEffectiveScope(opts)

	// Collect host hardware profile first so we know active GPU vendors, render
	// node permissions, and available dynamic runtimes.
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
				return cached.Normalize(), nil
			}
		}
	}

	// Collect declared capabilities lazily (only the needed lists; uses capability list cache).
	declared, declWarnings, err := r.collectDeclaredCatalog(ctx, opts, effectiveScope)
	if err != nil {
		return model.PreflightData{}, err
	}
	warnings = append(warnings, declWarnings...)

	var checks []model.PreflightCheck
	var muxerProbes []model.PreflightMuxerProbe

	if opts.Muxer != "" {
		muxerProbes, err = r.runMuxerProbes(ctx, opts.Installation.FFmpeg, opts, declared, hw)
		if err != nil {
			return model.PreflightData{}, err
		}
	}

	if effectiveScope != "muxer" {
		tasks := planProbeTasks(effectiveScope, opts, declared, hw)
		checks = r.runCheckTasks(ctx, opts.Installation.FFmpeg, tasks, declared, opts, hw)
	}

	var recs []model.PreflightCodecRecommendation
	if effectiveScope != "muxer" && effectiveScope != "targeted" {
		recs, err = evaluateRecommendations(hw, checks, prefer, recommendationCodecs(opts.Codecs))
		if err != nil {
			return model.PreflightData{}, apperrors.New(apperrors.E9001, "failed to evaluate preflight recommendation rules").WithCause(err.Error())
		}
	}

	summary := buildPreflightSummary(checks, muxerProbes)
	data := model.PreflightData{
		Schema:          model.PreflightSchema,
		Experimental:    true,
		InstallationID:  opts.Installation.ID,
		Fingerprint:     fingerprint,
		Scope:           effectiveScope,
		Prefer:          prefer,
		CollectedAt:     nowFn().UTC().Format(time.RFC3339),
		HardwareSummary: summarizeHardware(hw),
		Summary:         summary,
		Checks:          checks,
		MuxerProbes:     muxerProbes,
		Recommendations: recs,
		Warnings:        warnings,
	}.Normalize()

	if cacheDir != "" {
		if w := writePreflightCache(cacheDir, fingerprint, data); w != nil {
			data.Warnings = append(data.Warnings, *w)
		}
	}
	return data, nil
}

func resolveEffectiveScope(opts Options) string {
	explicit := strings.ToLower(strings.TrimSpace(opts.Scope))
	if explicit != "" {
		return explicit
	}
	if strings.TrimSpace(opts.Muxer) != "" && len(opts.Decoders) == 0 && len(opts.HWAccels) == 0 && len(opts.Filters) == 0 {
		return "muxer"
	}
	if len(opts.Encoders) > 0 || len(opts.Decoders) > 0 || len(opts.HWAccels) > 0 || len(opts.Filters) > 0 {
		return "targeted"
	}
	return "auto"
}

func (r *Runner) collectDeclaredCatalog(ctx context.Context, opts Options, scope string) (declaredCatalog, []model.Warning, error) {
	cat := declaredCatalog{
		encoders: map[string]model.CapabilityEntry{},
		decoders: map[string]model.CapabilityEntry{},
		hwaccels: map[string]model.CapabilityEntry{},
		filters:  map[string]model.CapabilityEntry{},
		muxers:   map[string]model.CapabilityEntry{},
	}
	collector := r.Collector
	if collector == nil {
		collector = capabilities.New()
	}
	capOpts := capabilities.Options{
		Installation: opts.Installation,
		NoCache:      opts.NoCache,
		Refresh:      opts.Refresh,
		CacheDir:     opts.CacheDir,
	}

	kinds := []string{"encoders"}
	switch scope {
	case "muxer":
		kinds = []string{"encoders", "muxers"}
	case "targeted":
		kinds = nil
		if len(opts.Encoders) > 0 || opts.AudioEncoder != "" {
			kinds = append(kinds, "encoders")
		}
		if len(opts.Decoders) > 0 {
			kinds = append(kinds, "decoders", "encoders")
		}
		if len(opts.HWAccels) > 0 {
			kinds = append(kinds, "hwaccels")
		}
		if len(opts.Filters) > 0 {
			kinds = append(kinds, "filters")
		}
		if opts.Muxer != "" {
			kinds = append(kinds, "muxers")
		}
	case "auto", "hardware":
		kinds = []string{"encoders", "hwaccels"}
		if opts.Muxer != "" {
			kinds = append(kinds, "muxers")
		}
	case "all":
		kinds = []string{"encoders", "hwaccels", "filters"}
		if opts.Muxer != "" {
			kinds = append(kinds, "muxers")
		}
	}

	seen := map[string]bool{}
	var warnings []model.Warning
	for _, kind := range kinds {
		if seen[kind] {
			continue
		}
		seen[kind] = true
		list, err := collector.CollectList(ctx, capOpts, kind)
		if err != nil {
			return cat, warnings, err
		}
		for _, w := range list.Warnings {
			if w.Code != string(apperrors.W1001) {
				warnings = append(warnings, w)
			}
		}
		target := map[string]model.CapabilityEntry{}
		for _, entry := range list.Entries {
			target[entry.Name] = entry
		}
		switch kind {
		case "encoders":
			cat.encoders = target
		case "decoders":
			cat.decoders = target
		case "hwaccels":
			cat.hwaccels = target
		case "filters":
			cat.filters = target
		case "muxers":
			cat.muxers = target
		}
	}
	return cat, warnings, nil
}

func planProbeTasks(scope string, opts Options, declared declaredCatalog, hw *model.HardwareData) []probeTask {
	var tasks []probeTask
	seen := map[string]bool{}
	add := func(t probeTask) {
		key := t.Kind + ":" + t.Name
		if t.Name == "" || seen[key] {
			return
		}
		seen[key] = true
		tasks = append(tasks, t)
	}

	if scope == "targeted" {
		for _, hwName := range opts.HWAccels {
			add(probeTask{Kind: "hwaccel", Name: hwName, MediaType: "hardware", Backend: hwName})
		}
		for _, enc := range opts.Encoders {
			media := "video"
			if declared.isAudioEncoder(enc) {
				media = "audio"
			}
			add(probeTask{Kind: "encoder", Name: enc, MediaType: media, CodecFamily: canonicalCodecID(enc), Backend: inferBackend(enc)})
		}
		for _, dec := range opts.Decoders {
			add(probeTask{Kind: "decoder", Name: dec, MediaType: "video", CodecFamily: canonicalCodecID(dec), Backend: inferBackend(dec)})
		}
		for _, flt := range opts.Filters {
			media := "video"
			if declared.isAudioFilter(flt) {
				media = "audio"
			}
			add(probeTask{Kind: "filter", Name: flt, MediaType: media, Backend: inferBackend(flt)})
		}
		return tasks
	}

	targetCodecs := recommendationCodecs(opts.Codecs)

	// 1. HWAccels
	switch scope {
	case "auto":
		for _, hwName := range autoCandidateHWAccels(hw, declared) {
			add(probeTask{Kind: "hwaccel", Name: hwName, MediaType: "hardware", Backend: hwName})
		}
	case "hardware", "all":
		for _, hwName := range sortedKeys(declared.hwaccels) {
			add(probeTask{Kind: "hwaccel", Name: hwName, MediaType: "hardware", Backend: hwName})
		}
	}

	// 2. Hardware encoders
	switch scope {
	case "auto":
		for _, enc := range autoCandidateHWEncoders(hw, declared, targetCodecs) {
			add(probeTask{Kind: "encoder", Name: enc, MediaType: "video", CodecFamily: canonicalCodecID(enc), Backend: inferBackend(enc)})
		}
	case "hardware", "all":
		for _, enc := range allDeclaredHWEncoders(declared) {
			add(probeTask{Kind: "encoder", Name: enc, MediaType: "video", CodecFamily: canonicalCodecID(enc), Backend: inferBackend(enc)})
		}
	}

	// 3. Baseline software encoders (for auto and all scopes, so recommendations
	// always verify real CPU fallback encoders).
	if scope == "auto" || scope == "all" {
		for _, codec := range targetCodecs {
			for _, sw := range baselineSWEncodersForCodec(codec) {
				if declared.hasEncoder(sw) {
					add(probeTask{Kind: "encoder", Name: sw, MediaType: "video", CodecFamily: codec, Backend: "cpu"})
					break
				}
			}
		}
		if scope == "all" {
			for _, extra := range []string{"libopenh264", "libvpx-vp9", "mpeg4", "aac", "libopus", "libmp3lame"} {
				if declared.hasEncoder(extra) {
					media := "video"
					if declared.isAudioEncoder(extra) {
						media = "audio"
					}
					add(probeTask{Kind: "encoder", Name: extra, MediaType: media, CodecFamily: canonicalCodecID(extra), Backend: "cpu"})
				}
			}
			for _, flt := range []string{"yadif", "bwdif", "scale_cuda", "yadif_cuda", "bwdif_cuda", "scale_vaapi", "scale_qsv", "scale_vulkan"} {
				if declared.hasFilter(flt) {
					add(probeTask{Kind: "filter", Name: flt, MediaType: "video", Backend: inferBackend(flt)})
				}
			}
		}
	}

	return tasks
}

func autoCandidateHWAccels(hw *model.HardwareData, declared declaredCatalog) []string {
	var candidates []string
	if hw != nil && len(hw.CandidateBackends) > 0 {
		for _, b := range hw.CandidateBackends {
			if b == "nvenc" {
				b = "cuda"
			}
			if declared.hasHWAccel(b) && !slices.Contains(candidates, b) {
				candidates = append(candidates, b)
			}
		}
	}
	if len(candidates) == 0 {
		for _, fallback := range []string{"cuda", "d3d11va", "vaapi", "qsv", "vulkan"} {
			if declared.hasHWAccel(fallback) {
				candidates = append(candidates, fallback)
			}
		}
	}
	return candidates
}

func autoCandidateHWEncoders(hw *model.HardwareData, declared declaredCatalog, codecs []string) []string {
	var suffixes []string
	if hw != nil {
		for _, b := range hw.CandidateBackends {
			switch b {
			case "nvenc", "cuda":
				suffixes = appendUnique(suffixes, "_nvenc")
			case "amf":
				suffixes = appendUnique(suffixes, "_amf")
			case "qsv":
				suffixes = appendUnique(suffixes, "_qsv")
			case "vaapi":
				suffixes = appendUnique(suffixes, "_vaapi")
			case "vulkan":
				suffixes = appendUnique(suffixes, "_vulkan")
			}
		}
		if hw.Host.OS == "windows" && len(suffixes) == 0 {
			suffixes = appendUnique(suffixes, "_mf")
		}
	}
	var out []string
	for _, suf := range suffixes {
		for _, codec := range codecs {
			name := codec + suf
			if declared.hasEncoder(name) {
				out = appendUnique(out, name)
			}
		}
	}
	return out
}

func allDeclaredHWEncoders(declared declaredCatalog) []string {
	var out []string
	for _, name := range sortedKeys(declared.encoders) {
		if isHardwareEncoder(name) {
			out = append(out, name)
		}
	}
	return out
}

func baselineSWEncodersForCodec(codec string) []string {
	switch codec {
	case "h264":
		return []string{"libx264", "libopenh264"}
	case "hevc":
		return []string{"libx265"}
	case "av1":
		return []string{"libsvtav1", "libaom-av1"}
	case "vp9":
		return []string{"libvpx-vp9"}
	default:
		return nil
	}
}

func (r *Runner) runCheckTasks(
	ctx context.Context,
	ffmpeg string,
	tasks []probeTask,
	declared declaredCatalog,
	opts Options,
	hw *model.HardwareData,
) []model.PreflightCheck {
	results := make([]model.PreflightCheck, len(tasks))
	var mu sync.Mutex
	var group errgroup.Group
	group.SetLimit(opts.MaxParallel)

	for i, task := range tasks {
		group.Go(func() error {
			check := r.runOneCheck(ctx, ffmpeg, task, declared, opts, hw)
			mu.Lock()
			results[i] = check
			mu.Unlock()
			return nil
		})
	}
	_ = group.Wait()
	return results
}

func (r *Runner) runOneCheck(
	ctx context.Context,
	ffmpeg string,
	task probeTask,
	declared declaredCatalog,
	opts Options,
	hw *model.HardwareData,
) model.PreflightCheck {
	check := model.PreflightCheck{
		Kind:        task.Kind,
		Name:        task.Name,
		MediaType:   task.MediaType,
		CodecFamily: task.CodecFamily,
		Backend:     task.Backend,
	}

	switch task.Kind {
	case "hwaccel":
		check.Declared = declared.hasHWAccel(task.Name)
	case "encoder":
		check.Declared = declared.hasEncoder(task.Name)
	case "decoder":
		check.Declared = declared.hasDecoder(task.Name)
	case "filter":
		check.Declared = declared.hasFilter(task.Name)
	}

	if !check.Declared {
		check.Status = model.PreflightStatusNotDeclared
		check.Hint = fmt.Sprintf("%s %q is not declared by this FFmpeg build.", task.Kind, task.Name)
		return check
	}

	if task.Kind == "decoder" {
		return r.probeDecoder(ctx, ffmpeg, check, declared, opts, hw)
	}

	args := buildProbeArgs(task, hw)
	runner := r.execRunner(opts.Timeout)
	res, runErr := runner.Run(ctx, ffmpeg, args...)
	check.CommandLine = ffexec.FormatCommand(ffmpeg, args)
	check.DurationMs = res.DurationMs
	check.ExitCode = res.ExitCode

	if runErr == nil && res.ExitCode == 0 {
		check.Status = model.PreflightStatusSupported
		return check
	}

	check.Status = model.PreflightStatusDeclaredButFailed
	check.StderrSummary = stderrSummary(res.Stderr)
	check.RawStderr = res.Stderr
	check.FailureReason, check.Hint = ClassifyFailure(task.Kind, task.Name, task.Backend, res.Stderr, runErr, hw)
	if check.FailureReason == ReasonUnknownError && isDriverCrashExit(res.ExitCode) {
		check.FailureReason = ReasonHardwareFeatureUnsupported
		check.Hint = "FFmpeg crashed inside the hardware driver/runtime (access violation or SIGSEGV); avoid this encoder/backend and use a verified alternative."
	}
	return check
}

func isDriverCrashExit(exitCode int) bool {
	return exitCode == 3221225477 || exitCode == -1073741819 || exitCode == 139 || exitCode == 134
}

func (r *Runner) probeDecoder(
	ctx context.Context,
	ffmpeg string,
	check model.PreflightCheck,
	declared declaredCatalog,
	opts Options,
	hw *model.HardwareData,
) model.PreflightCheck {
	// Generate a tiny 2-frame elementary/container sample using a matching
	// software encoder, then decode it with the requested decoder.
	sampleEnc, sampleFmt := sampleGeneratorForCodec(check.CodecFamily, declared)
	if sampleEnc == "" {
		check.Status = model.PreflightStatusSkipped
		check.Hint = fmt.Sprintf("No matching sample encoder available to synthesize test bitstream for decoder %q.", check.Name)
		return check
	}
	tmpDir, err := createProbeTempDir(opts, "omf-preflight-dec-*")
	if err != nil {
		check.Status = model.PreflightStatusSkipped
		check.Hint = "Unable to create temporary directory for decoder preflight sample."
		return check
	}
	defer func() { _ = os.RemoveAll(tmpDir) }()

	samplePath := filepath.Join(tmpDir, "sample."+sampleFmt)
	runner := r.execRunner(opts.Timeout)
	genArgs := []string{"-hide_banner", "-loglevel", "error", "-y"}
	if declared.isAudioEncoder(sampleEnc) {
		genArgs = append(genArgs, "-f", "lavfi", "-i", "anullsrc=r=48000:cl=stereo", "-t", "0.05", "-c:a", sampleEnc, samplePath)
	} else {
		genArgs = append(genArgs, "-f", "lavfi", "-i", "testsrc2=size=256x256:rate=30", "-frames:v", "2", "-pix_fmt", "yuv420p", "-c:v", sampleEnc, samplePath)
	}
	genRes, genErr := runner.Run(ctx, ffmpeg, genArgs...)
	if genErr != nil || genRes.ExitCode != 0 {
		check.Status = model.PreflightStatusSkipped
		check.Hint = fmt.Sprintf("Could not synthesize %s test sample using %s.", check.CodecFamily, sampleEnc)
		return check
	}

	var decArgs []string
	if declared.isAudioEncoder(sampleEnc) {
		decArgs = []string{"-hide_banner", "-loglevel", "error", "-c:a", check.Name, "-i", samplePath, "-f", "null", "-"}
	} else {
		decArgs = []string{"-hide_banner", "-loglevel", "error", "-c:v", check.Name, "-i", samplePath, "-frames:v", "2", "-f", "null", "-"}
	}
	res, runErr := runner.Run(ctx, ffmpeg, decArgs...)
	check.CommandLine = ffexec.FormatCommand(ffmpeg, decArgs)
	check.DurationMs = res.DurationMs
	check.ExitCode = res.ExitCode
	if runErr == nil && res.ExitCode == 0 {
		check.Status = model.PreflightStatusSupported
		return check
	}
	check.Status = model.PreflightStatusDeclaredButFailed
	check.StderrSummary = stderrSummary(res.Stderr)
	check.RawStderr = res.Stderr
	check.FailureReason, check.Hint = ClassifyFailure("decoder", check.Name, check.Backend, res.Stderr, runErr, hw)
	return check
}

func sampleGeneratorForCodec(codec string, declared declaredCatalog) (enc, ext string) {
	switch codec {
	case "h264":
		for _, c := range []string{"libx264", "libopenh264", "h264_nvenc", "h264_amf"} {
			if declared.hasEncoder(c) {
				return c, "mp4"
			}
		}
	case "hevc":
		for _, c := range []string{"libx265", "hevc_nvenc", "hevc_amf"} {
			if declared.hasEncoder(c) {
				return c, "mp4"
			}
		}
	case "av1":
		for _, c := range []string{"libsvtav1", "av1_nvenc", "libaom-av1"} {
			if declared.hasEncoder(c) {
				return c, "mkv"
			}
		}
	case "vp9":
		if declared.hasEncoder("libvpx-vp9") {
			return "libvpx-vp9", "webm"
		}
	case "mpeg2video", "mpeg2":
		if declared.hasEncoder("mpeg2video") {
			return "mpeg2video", "ts"
		}
	case "mpeg4":
		if declared.hasEncoder("mpeg4") {
			return "mpeg4", "mp4"
		}
	case "aac":
		if declared.hasEncoder("aac") {
			return "aac", "m4a"
		}
	case "mp3":
		if declared.hasEncoder("libmp3lame") {
			return "libmp3lame", "mp3"
		}
	case "opus":
		if declared.hasEncoder("libopus") {
			return "libopus", "ogg"
		}
	}
	return "", ""
}

func buildProbeArgs(task probeTask, hw *model.HardwareData) []string {
	switch task.Kind {
	case "hwaccel":
		// -init_hw_device directly executes av_hwdevice_ctx_create() for the
		// acceleration backend, catching missing devices/drivers/permissions
		// instead of silently no-oping on uncompressed lavfi frames.
		devSpec := task.Name
		if task.Name == "vaapi" {
			if node := firstRenderNode(hw); node != "" {
				devSpec = "vaapi=va:" + node
			}
		}
		return []string{
			"-hide_banner", "-loglevel", "error",
			"-init_hw_device", devSpec,
			"-f", "lavfi", "-i", "testsrc2=size=256x256:rate=30",
			"-frames:v", "1", "-f", "null", "-",
		}

	case "encoder":
		if task.MediaType == "audio" {
			return []string{
				"-hide_banner", "-loglevel", "error",
				"-f", "lavfi", "-i", audioLavfiSource(task.Name),
				"-t", "0.05",
				"-c:a", task.Name,
				"-f", "null", "-",
			}
		}
		switch task.Backend {
		case "vaapi":
			node := firstRenderNode(hw)
			if node == "" {
				node = "/dev/dri/renderD128"
			}
			return []string{
				"-hide_banner", "-loglevel", "error",
				"-vaapi_device", node,
				"-f", "lavfi", "-i", "testsrc2=size=256x256:rate=30",
				"-frames:v", "2",
				"-vf", "format=nv12,hwupload",
				"-c:v", task.Name,
				"-f", "null", "-",
			}
		case "vulkan":
			return []string{
				"-hide_banner", "-loglevel", "error",
				"-init_hw_device", "vulkan=vk:0", "-filter_hw_device", "vk",
				"-f", "lavfi", "-i", "testsrc2=size=256x256:rate=30",
				"-frames:v", "2",
				"-vf", "format=nv12,hwupload",
				"-c:v", task.Name,
				"-f", "null", "-",
			}
		case "d3d12va":
			return []string{
				"-hide_banner", "-loglevel", "error",
				"-init_hw_device", "d3d12va=d12", "-filter_hw_device", "d12",
				"-f", "lavfi", "-i", "testsrc2=size=256x256:rate=30",
				"-frames:v", "2",
				"-vf", "format=nv12,hwupload",
				"-c:v", task.Name,
				"-f", "null", "-",
			}
		default:
			pixFmt := "yuv420p"
			if isHardwareEncoder(task.Name) {
				pixFmt = "nv12"
			}
			return []string{
				"-hide_banner", "-loglevel", "error",
				"-f", "lavfi", "-i", "testsrc2=size=256x256:rate=30",
				"-frames:v", "2",
				"-pix_fmt", pixFmt,
				"-c:v", task.Name,
				"-f", "null", "-",
			}
		}

	case "filter":
		if task.MediaType == "audio" {
			return []string{
				"-hide_banner", "-loglevel", "error",
				"-f", "lavfi", "-i", "anullsrc=r=48000:cl=stereo",
				"-t", "0.05",
				"-af", task.Name,
				"-f", "null", "-",
			}
		}
		switch task.Backend {
		case "cuda":
			return []string{
				"-hide_banner", "-loglevel", "error",
				"-init_hw_device", "cuda=cu:0", "-filter_hw_device", "cu",
				"-f", "lavfi", "-i", "testsrc2=size=256x256:rate=30",
				"-frames:v", "2",
				"-vf", "format=nv12,hwupload_cuda," + task.Name + ",hwdownload,format=nv12",
				"-f", "null", "-",
			}
		case "vaapi":
			node := firstRenderNode(hw)
			if node == "" {
				node = "/dev/dri/renderD128"
			}
			return []string{
				"-hide_banner", "-loglevel", "error",
				"-vaapi_device", node,
				"-f", "lavfi", "-i", "testsrc2=size=256x256:rate=30",
				"-frames:v", "2",
				"-vf", "format=nv12,hwupload," + task.Name + ",hwdownload,format=nv12",
				"-f", "null", "-",
			}
		case "qsv":
			return []string{
				"-hide_banner", "-loglevel", "error",
				"-init_hw_device", "qsv=qs", "-filter_hw_device", "qs",
				"-f", "lavfi", "-i", "testsrc2=size=256x256:rate=30",
				"-frames:v", "2",
				"-vf", "format=nv12,hwupload=extra_hw_frames=16," + task.Name + ",hwdownload,format=nv12",
				"-f", "null", "-",
			}
		case "vulkan":
			return []string{
				"-hide_banner", "-loglevel", "error",
				"-init_hw_device", "vulkan=vk:0", "-filter_hw_device", "vk",
				"-f", "lavfi", "-i", "testsrc2=size=256x256:rate=30",
				"-frames:v", "2",
				"-vf", "format=nv12,hwupload," + task.Name + ",hwdownload,format=nv12",
				"-f", "null", "-",
			}
		default:
			return []string{
				"-hide_banner", "-loglevel", "error",
				"-f", "lavfi", "-i", "testsrc2=size=256x256:rate=30",
				"-frames:v", "2",
				"-vf", task.Name,
				"-f", "null", "-",
			}
		}
	}
	return []string{"-hide_banner", "-version"}
}

func audioLavfiSource(enc string) string {
	switch strings.ToLower(enc) {
	case "libopencore_amrnb", "amr_nb":
		return "anullsrc=r=8000:cl=mono"
	case "libvo_amrwbenc", "amr_wb", "g722":
		return "anullsrc=r=16000:cl=mono"
	default:
		return "anullsrc=r=48000:cl=stereo"
	}
}

func (r *Runner) execRunner(timeout time.Duration) ffexec.Runner {
	runner := r.Exec
	if timeout > 0 {
		runner.Timeout = timeout
	}
	if runner.Timeout <= 0 {
		runner.Timeout = defaultProbeTimeout
	}
	if runner.WaitDelay <= 0 {
		runner.WaitDelay = defaultWaitDelay
	}
	if runner.MaxOutputBytes <= 0 {
		runner.MaxOutputBytes = defaultMaxOutput
	}
	return runner
}

func isHardwareEncoder(name string) bool {
	lower := strings.ToLower(name)
	for _, suf := range []string{"_nvenc", "_amf", "_qsv", "_vaapi", "_vulkan", "_mf", "_d3d12va", "_videotoolbox", "_omx", "_v4l2m2m", "_rkmpp"} {
		if strings.HasSuffix(lower, suf) {
			return true
		}
	}
	return false
}

func inferBackend(name string) string {
	lower := strings.ToLower(name)
	switch {
	case strings.HasSuffix(lower, "_nvenc"):
		return "nvenc"
	case strings.HasSuffix(lower, "_cuvid") || strings.HasSuffix(lower, "_cuda") || strings.HasSuffix(lower, "_npp") || lower == "cuda":
		return "cuda"
	case strings.HasSuffix(lower, "_amf") || lower == "amf":
		return "amf"
	case strings.HasSuffix(lower, "_qsv") || lower == "qsv":
		return "qsv"
	case strings.HasSuffix(lower, "_vaapi") || lower == "vaapi":
		return "vaapi"
	case strings.HasSuffix(lower, "_vulkan") || lower == "vulkan" || lower == "libplacebo":
		return "vulkan"
	case strings.HasSuffix(lower, "_d3d12va") || lower == "d3d12va":
		return "d3d12va"
	case strings.HasSuffix(lower, "_mf"):
		return "mf"
	case lower == "d3d11va" || lower == "dxva2" || lower == "opencl" || lower == "vdpau":
		return lower
	default:
		return "cpu"
	}
}

func firstRenderNode(hw *model.HardwareData) string {
	if hw == nil {
		return ""
	}
	for _, g := range hw.GPUs {
		if strings.HasPrefix(g.RenderNode, "/dev/dri/") {
			return g.RenderNode
		}
	}
	return ""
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

func buildPreflightSummary(checks []model.PreflightCheck, muxers []model.PreflightMuxerProbe) model.PreflightSummary {
	var s model.PreflightSummary
	countStatus := func(status string) {
		s.Total++
		switch status {
		case model.PreflightStatusSupported:
			s.Supported++
		case model.PreflightStatusDeclaredButFailed:
			s.DeclaredButFailed++
		case model.PreflightStatusNotDeclared:
			s.NotDeclared++
		case model.PreflightStatusSkipped:
			s.Skipped++
		}
	}
	for _, c := range checks {
		countStatus(c.Status)
	}
	for _, m := range muxers {
		countStatus(m.Status)
	}
	return s
}

func recommendationCodecs(raw []string) []string {
	if len(raw) == 0 {
		return []string{"h264", "hevc", "av1"}
	}
	var out []string
	for _, r := range raw {
		c := normalizeCodecFamily(r)
		if c == "" || c == "common" {
			continue
		}
		out = appendUnique(out, c)
	}
	if len(out) == 0 {
		return []string{"h264", "hevc", "av1"}
	}
	return out
}

func appendUnique(items []string, val string) []string {
	if val == "" || slices.Contains(items, val) {
		return items
	}
	return append(items, val)
}

func sortedKeys[V any](m map[string]V) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	slices.Sort(keys)
	return keys
}

func computePreflightFingerprint(opts Options, scope string, hw *model.HardwareData) string {
	parts := []string{
		model.PreflightSchema,
		"ver=" + preflightCacheVer,
		"os=" + runtime.GOOS,
		"arch=" + runtime.GOARCH,
		"inst=" + opts.Installation.ID,
		"inst_fp=" + opts.Installation.Fingerprint,
		"ver_sha=" + opts.Installation.VersionStdoutSHA256,
		"scope=" + scope,
		"prefer=" + opts.Prefer,
		"timeout=" + opts.Timeout.String(),
		"muxer=" + opts.Muxer,
		"audio_enc=" + opts.AudioEncoder,
		"encoders=" + strings.Join(opts.Encoders, ","),
		"decoders=" + strings.Join(opts.Decoders, ","),
		"hwaccels=" + strings.Join(opts.HWAccels, ","),
		"filters=" + strings.Join(opts.Filters, ","),
		"codecs=" + strings.Join(opts.Codecs, ","),
	}
	if hw != nil {
		parts = append(parts, "backends="+strings.Join(hw.CandidateBackends, ","))
		for _, g := range hw.GPUs {
			parts = append(parts, fmt.Sprintf("gpu=%s|%s|%s|%s", g.Vendor, g.Kind, g.Name, g.DriverVersion))
		}
		for _, rt := range hw.Runtimes {
			parts = append(parts, fmt.Sprintf("rt=%s|%t|%s", rt.Name, rt.Available, rt.Version))
		}
	}
	return checksum.SumHex([]byte(strings.Join(parts, "\n")))
}

func createProbeTempDir(opts Options, prefix string) (string, error) {
	if dir, err := os.MkdirTemp("", prefix); err == nil {
		return dir, nil
	}
	var fallbacks []string
	if strings.TrimSpace(opts.CacheDir) != "" {
		fallbacks = append(fallbacks, opts.CacheDir)
	}
	if strings.TrimSpace(opts.DataRoot) != "" {
		fallbacks = append(fallbacks, filepath.Join(opts.DataRoot, "tmp"))
	}
	if base, err := paths.CacheDir(); err == nil && base != "" {
		fallbacks = append(fallbacks, filepath.Join(base, "tmp"))
	}
	var lastErr error
	for _, base := range fallbacks {
		if err := os.MkdirAll(base, 0o755); err != nil {
			lastErr = err
			continue
		}
		if dir, err := os.MkdirTemp(base, prefix); err == nil {
			return dir, nil
		} else {
			lastErr = err
		}
	}
	if lastErr == nil {
		lastErr = fmt.Errorf("no writable temporary directory available")
	}
	return "", apperrors.New(apperrors.E5009, "cannot create temporary directory for preflight probe").WithCause(lastErr.Error())
}

func resolvePreflightCacheDir(explicit string) (string, error) {
	if explicit = strings.TrimSpace(explicit); explicit != "" {
		if !filepath.IsAbs(explicit) {
			return "", apperrors.New(apperrors.E7001, "--cache-dir must be an absolute path").WithDetails(map[string]any{"dir": explicit})
		}
		return filepath.Join(explicit, "preflight"), nil
	}
	base, err := paths.CacheDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(base, "preflight"), nil
}

func readPreflightCache(dir, fingerprint, installationID string) (model.PreflightData, bool) {
	store, err := cache.New[string, model.PreflightData](cache.Options{
		Dir:     dir,
		MaxSize: 32,
		TTL:     preflightCacheTTL,
	})
	if err != nil {
		return model.PreflightData{}, false
	}
	val, ok, err := store.GetErr(preflightCacheVer + ":" + fingerprint)
	if err != nil || !ok {
		return model.PreflightData{}, false
	}
	if val.Schema != model.PreflightSchema || val.Fingerprint != fingerprint || val.InstallationID != installationID {
		return model.PreflightData{}, false
	}
	return val.Normalize(), true
}

func writePreflightCache(dir, fingerprint string, data model.PreflightData) *model.Warning {
	store, err := cache.New[string, model.PreflightData](cache.Options{
		Dir:     dir,
		MaxSize: 32,
		TTL:     preflightCacheTTL,
	})
	if err != nil {
		return new(model.Warning{
			Code:    string(apperrors.W1007),
			Message: "cannot open preflight cache store",
			Details: map[string]any{"dir": dir, "cause": err.Error()},
		})
	}
	if err := store.Set(preflightCacheVer+":"+fingerprint, data.Normalize()); err != nil {
		return new(model.Warning{
			Code:    string(apperrors.W1007),
			Message: "cannot write preflight cache",
			Details: map[string]any{"dir": dir, "cause": err.Error()},
		})
	}
	return nil
}
