package preflight

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"

	"golang.org/x/sync/errgroup"

	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/core/model"
	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/infra/ffexec"
)

type formatProbeTask struct {
	Format   string
	Encoders []string
	CodecKey string
}

func (r *Runner) runFormatProbes(
	ctx context.Context,
	ffmpeg string,
	opts Options,
	declared declaredCatalog,
	hw *model.HardwareData,
) ([]model.PreflightFormatProbe, error) {
	format := strings.TrimSpace(opts.Format)
	if format == "" {
		return nil, nil
	}

	var defaults muxerDefaults
	if len(requestedEncoders(opts)) == 0 && declared.hasFormat(format) {
		defaults = r.collectMuxerDefaults(ctx, opts, format)
	}

	tasks := buildFormatProbeTasks(format, opts, declared, defaults)
	if len(tasks) == 0 {
		return nil, nil
	}

	tmpDir, err := createProbeTempDir(opts, "omf-preflight-fmt-*")
	if err != nil {
		return nil, err
	}
	defer func() { _ = os.RemoveAll(tmpDir) }()

	results := make([]model.PreflightFormatProbe, len(tasks))
	var mu sync.Mutex
	var group errgroup.Group
	limit := opts.MaxParallel
	if limit <= 0 {
		limit = defaultMaxParallel
	}
	group.SetLimit(limit)

	formatDeclared := declared.hasFormat(format)

	for i, task := range tasks {
		group.Go(func() error {
			probe := r.probeOneFormat(ctx, ffmpeg, tmpDir, i, task, formatDeclared, declared, opts, hw)
			mu.Lock()
			results[i] = probe
			mu.Unlock()
			return nil
		})
	}
	_ = group.Wait()
	return results, nil
}

func buildFormatProbeTasks(format string, opts Options, declared declaredCatalog, defaults muxerDefaults) []formatProbeTask {
	requested := requestedEncoders(opts)

	// Case 1: explicit --codec / --codecs / --encoder (supports '+' combos and 'all').
	if len(requested) > 0 {
		var tasks []formatProbeTask
		seen := map[string]bool{}
		addTask := func(encs []string) {
			if len(encs) == 0 {
				return
			}
			key := strings.Join(encs, "+")
			if seen[key] {
				return
			}
			seen[key] = true
			families := make([]string, len(encs))
			for i, e := range encs {
				families[i] = declared.encoderCodecFamily(e)
			}
			tasks = append(tasks, formatProbeTask{
				Format:   format,
				Encoders: encs,
				CodecKey: strings.Join(families, "+"),
			})
		}

		for _, tok := range requested {
			if strings.EqualFold(tok, "all") {
				for _, enc := range sortedKeys(declared.encoders) {
					if !declared.isExperimentalEncoder(enc) {
						addTask([]string{enc})
					}
				}
				continue
			}
			if strings.Contains(tok, "+") {
				var combo []string
				for part := range strings.SplitSeq(tok, "+") {
					if p := strings.TrimSpace(part); p != "" {
						combo = append(combo, p)
					}
				}
				addTask(combo)
				continue
			}
			addTask([]string{tok})
		}
		return tasks
	}

	// Case 2: --format <fmt> with no encoders -> dynamically sample from this
	// FFmpeg build's declared encoders + muxer defaults (never a hardcoded list).
	sampled := dynamicFormatSampleEncoders(format, declared, defaults)
	tasks := make([]formatProbeTask, 0, len(sampled))
	for _, enc := range sampled {
		tasks = append(tasks, formatProbeTask{
			Format:   format,
			Encoders: []string{enc},
			CodecKey: declared.encoderCodecFamily(enc),
		})
	}
	return tasks
}

func dynamicFormatSampleEncoders(format string, declared declaredCatalog, defaults muxerDefaults) []string {
	var picked []string
	seenFamily := map[string]bool{}
	addEnc := func(enc string) {
		if enc == "" || !declared.hasEncoder(enc) {
			return
		}
		fam := declared.encoderCodecFamily(enc)
		if seenFamily[fam] {
			return
		}
		seenFamily[fam] = true
		picked = append(picked, enc)
	}

	// 1. Always include FFmpeg's own declared default codec(s) for this muxer.
	for _, codecID := range defaults.Codecs {
		if enc := declared.findPreferredEncoderForCodec(codecID); enc != "" {
			addEnc(enc)
		}
	}

	// 2. Detect image-oriented muxers dynamically from muxer defaults / extensions.
	isImageFmt := isImageFormat(format, defaults, declared)
	if isImageFmt {
		for _, enc := range sortedKeys(declared.encoders) {
			if isHardwareEncoder(enc) || declared.isExperimentalEncoder(enc) {
				continue
			}
			if declared.encoderMediaType(enc) == "image" {
				addEnc(enc)
				if len(picked) >= 8 {
					break
				}
			}
		}
		return picked
	}

	// 3. Dynamically sample representative declared video, audio, and image encoders.
	for _, enc := range dynamicBaselineSWEncoders(declared, 6, 4) {
		addEnc(enc)
	}
	for _, enc := range sortedKeys(declared.encoders) {
		if isHardwareEncoder(enc) || declared.isExperimentalEncoder(enc) {
			continue
		}
		if declared.encoderMediaType(enc) == "image" {
			addEnc(enc)
			break
		}
	}
	return picked
}

func isImageFormat(format string, defaults muxerDefaults, declared declaredCatalog) bool {
	lower := strings.ToLower(format)
	if strings.HasPrefix(lower, "image2") || lower == "apng" || lower == "gif" || lower == "webp" || lower == "mjpeg" {
		return true
	}
	if len(defaults.Codecs) == 1 {
		if enc := declared.findPreferredEncoderForCodec(defaults.Codecs[0]); enc != "" && declared.encoderMediaType(enc) == "image" {
			return true
		}
	}
	for _, ext := range defaults.Extensions {
		if slices.Contains([]string{"png", "jpg", "jpeg", "bmp", "webp", "tiff", "qoi"}, ext) {
			return true
		}
	}
	return false
}

func (r *Runner) probeOneFormat(
	ctx context.Context,
	ffmpeg, tmpDir string,
	idx int,
	task formatProbeTask,
	formatDeclared bool,
	declared declaredCatalog,
	opts Options,
	hw *model.HardwareData,
) model.PreflightFormatProbe {
	mediaTypes := make([]string, len(task.Encoders))
	var missing []string
	for i, enc := range task.Encoders {
		mediaTypes[i] = declared.encoderMediaType(enc)
		if !declared.hasEncoder(enc) {
			missing = append(missing, enc)
		}
	}

	probe := model.PreflightFormatProbe{
		Format:     task.Format,
		Encoders:   slices.Clone(task.Encoders),
		MediaTypes: mediaTypes,
		CodecKey:   task.CodecKey,
		Declared:   formatDeclared && len(missing) == 0,
	}

	if !probe.Declared {
		probe.Status = model.PreflightStatusNotDeclared
		if !formatDeclared {
			probe.Hint = fmt.Sprintf("Output format %q is not declared by this FFmpeg build.", task.Format)
		} else {
			probe.Hint = fmt.Sprintf("Encoder(s) %s not declared by this FFmpeg build.", strings.Join(missing, ", "))
		}
		return probe
	}

	outPath := filepath.Join(tmpDir, fmt.Sprintf("probe-%03d-%s.out", idx, strings.ReplaceAll(task.CodecKey, "+", "_")))
	args := []string{"-hide_banner", "-loglevel", "error", "-y"}

	// Build inputs matching every encoder in the probe (video/image, audio, subtitle).
	var outputOpts []string
	var primaryBackend string
	hasVideoInput := false
	hasAudioInput := false
	hasSubInput := false

	for i, enc := range task.Encoders {
		mtype := mediaTypes[i]
		if primaryBackend == "" && isHardwareEncoder(enc) {
			primaryBackend = inferBackend(enc)
		}
		switch mtype {
		case "audio":
			if !hasAudioInput {
				args = append(args, "-f", "lavfi", "-i", audioLavfiSource(enc))
				hasAudioInput = true
			}
			outputOpts = append(outputOpts, "-t", "0.05", "-c:a", enc)
		case "subtitle":
			if !hasSubInput {
				srtPath := filepath.Join(tmpDir, fmt.Sprintf("sub-%03d.srt", idx))
				if err := writeSampleSubtitle(srtPath); err != nil {
					probe.Status = model.PreflightStatusSkipped
					probe.Hint = "Unable to write sample subtitle file for format probe."
					return probe
				}
				args = append(args, "-i", srtPath)
				hasSubInput = true
			}
			outputOpts = append(outputOpts, "-c:s", enc)
		default: // video or image
			if !hasVideoInput {
				args = append(args, "-f", "lavfi", "-i", "testsrc2=size=256x256:rate=30")
				hasVideoInput = true
			}
			outputOpts = append(outputOpts, "-frames:v", "1")
			if isHardwareEncoder(enc) {
				outputOpts = append(outputOpts, "-pix_fmt", "nv12")
			}
			outputOpts = append(outputOpts, "-c:v", enc)
		}
	}

	args = append(args, outputOpts...)
	if strings.EqualFold(task.Format, "image2") {
		args = append(args, "-update", "1")
	}
	args = append(args, "-f", task.Format, outPath)

	runner := r.execRunner(opts.Timeout)
	res, runErr := runner.Run(ctx, ffmpeg, args...)
	probe.CommandLine = ffexec.FormatCommand(ffmpeg, args)
	probe.DurationMs = res.DurationMs
	probe.ExitCode = res.ExitCode

	if runErr == nil && res.ExitCode == 0 {
		probe.Status = model.PreflightStatusSupported
		return probe
	}

	if primaryBackend == "" {
		primaryBackend = "cpu"
	}
	probe.Status = model.PreflightStatusDeclaredButFailed
	probe.StderrSummary = stderrSummary(res.Stderr)
	probe.RawStderr = res.Stderr
	probe.FailureReason, probe.Hint = ClassifyFailure("format_codec", task.Format+":"+task.CodecKey, primaryBackend, res.Stderr, runErr, hw)
	if probe.FailureReason == ReasonUnknownError && isDriverCrashExit(res.ExitCode) {
		if primaryBackend != "cpu" {
			probe.FailureReason = ReasonHardwareFeatureUnsupported
			probe.Hint = "FFmpeg crashed inside the hardware driver/runtime during format probe; avoid this encoder/backend."
		} else {
			probe.Hint = "FFmpeg process crashed unexpectedly during format probe (access violation or SIGSEGV); rerun with --raw or choose another encoder."
		}
	}
	return probe
}
