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
	rawFormat := strings.TrimSpace(opts.Format)
	if rawFormat == "" {
		return nil, nil
	}

	spec := r.resolveOutputFormat(ctx, opts, rawFormat, declared)
	tasks := buildFormatProbeTasks(spec, opts, declared)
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
		limit = defaultParallelism()
	}
	group.SetLimit(limit)

	for i, task := range tasks {
		group.Go(func() error {
			probe := r.probeOneFormat(ctx, ffmpeg, tmpDir, i, task, spec, declared, opts, hw)
			mu.Lock()
			results[i] = probe
			mu.Unlock()
			return nil
		})
	}
	_ = group.Wait()
	return results, nil
}

func buildFormatProbeTasks(spec resolvedFormat, opts Options, declared declaredCatalog) []formatProbeTask {
	requested := requestedEncoders(opts)
	allowedMedia := effectiveFormatMediaTypes(opts, spec)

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
			Format:   spec.InputName,
			Encoders: encs,
			CodecKey: strings.Join(families, "+"),
		})
	}

	addAllMatching := func() {
		for _, enc := range allNonExperimentalEncoders(declared, allowedMedia) {
			addTask([]string{enc})
		}
	}

	if opts.All || strings.EqualFold(strings.TrimSpace(opts.Scope), "all") {
		addAllMatching()
	}

	for _, tok := range requested {
		if strings.EqualFold(tok, "all") {
			addAllMatching()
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

func (r *Runner) probeOneFormat(
	ctx context.Context,
	ffmpeg, tmpDir string,
	idx int,
	task formatProbeTask,
	spec resolvedFormat,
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
		Declared:   spec.Declared && len(missing) == 0,
	}

	if !probe.Declared {
		probe.Status = model.PreflightStatusNotDeclared
		if !spec.Declared {
			probe.Hint = fmt.Sprintf("Output format %q is not declared by this FFmpeg build.", task.Format)
		} else {
			probe.Hint = fmt.Sprintf("Encoder(s) %s not declared by this FFmpeg build.", strings.Join(missing, ", "))
		}
		return probe
	}

	// Single-codec image extensions routed through image2 (e.g. jpg -> mjpeg,
	// png -> png) must verify codec-family compatibility because FFmpeg's image2
	// muxer writes raw packets to any filename without rejecting mismatched codecs.
	if spec.IsImageExtension && spec.RequiredCodecFam != "" {
		for i, enc := range task.Encoders {
			fam := declared.encoderCodecFamily(enc)
			if mediaTypes[i] != "image" || fam != spec.RequiredCodecFam {
				probe.Status = model.PreflightStatusDeclaredButFailed
				probe.FailureReason = ReasonFormatIncompatible
				probe.Hint = fmt.Sprintf(
					"Image format %q (%s) expects codec family %q, not %q (%s); use a matching format or --format image2.",
					task.Format, spec.FileExt, spec.RequiredCodecFam, enc, fam,
				)
				return probe
			}
		}
	}

	profiles := make([]encoderProbeProfile, len(task.Encoders))
	for i, enc := range task.Encoders {
		profiles[i] = knownEncoderProfile(enc, mediaTypes[i])
	}

	res, args, skipHint, runErr := r.execFormatProbe(ctx, ffmpeg, tmpDir, idx, task, spec, mediaTypes, profiles, opts)
	if skipHint != "" {
		probe.Status = model.PreflightStatusSkipped
		probe.Hint = skipHint
		return probe
	}

	probe.CommandLine = ffexec.FormatCommand(ffmpeg, args)
	probe.DurationMs = res.DurationMs
	probe.ExitCode = res.ExitCode

	if runErr == nil && res.ExitCode == 0 {
		probe.Status = model.PreflightStatusSupported
		probe.Hint = combineFormatNotes(spec.ResolutionHint, profiles)
		return probe
	}

	if len(task.Encoders) == 1 && mediaTypes[0] == "audio" && isNativeFormatOnlyAudioFailure(res.Stderr) {
		probe.Status = model.PreflightStatusSkipped
		probe.StderrSummary = stderrSummary(res.Stderr)
		probe.RawStderr = res.Stderr
		probe.Hint = "Encoder requires native DSD input stream (cannot convert synthetic PCM)."
		return probe
	}

	// Adaptive retry for single-encoder format probes when failure stems from
	// encoder parameter constraints rather than container incompatibility.
	if len(task.Encoders) == 1 {
		if retryProf, ok := r.deriveRetryProfileFromFailure(ctx, opts, task.Encoders[0], mediaTypes[0], res.Stderr, profiles[0]); ok {
			retryProfiles := []encoderProbeProfile{retryProf}
			retryRes, retryArgs, retrySkip, retryErr := r.execFormatProbe(ctx, ffmpeg, tmpDir, idx, task, spec, mediaTypes, retryProfiles, opts)
			if retrySkip == "" && retryErr == nil && retryRes.ExitCode == 0 {
				probe.Status = model.PreflightStatusSupported
				probe.CommandLine = ffexec.FormatCommand(ffmpeg, retryArgs)
				probe.DurationMs += retryRes.DurationMs
				probe.ExitCode = retryRes.ExitCode
				probe.Hint = combineFormatNotes(spec.ResolutionHint, retryProfiles)
				return probe
			}
		}
	}

	primaryBackend := "cpu"
	for _, enc := range task.Encoders {
		if isHardwareEncoder(enc) {
			primaryBackend = inferBackend(enc)
			break
		}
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

func (r *Runner) execFormatProbe(
	ctx context.Context,
	ffmpeg, tmpDir string,
	idx int,
	task formatProbeTask,
	spec resolvedFormat,
	mediaTypes []string,
	profiles []encoderProbeProfile,
	opts Options,
) (ffexec.Result, []string, string, error) {
	ext := spec.FileExt
	if ext == "" {
		ext = ".out"
	}
	outPath := filepath.Join(tmpDir, fmt.Sprintf("probe-%03d-%s%s", idx, strings.ReplaceAll(task.CodecKey, "+", "_"), ext))
	args := []string{"-hide_banner", "-loglevel", "error", "-y"}

	var outputOpts []string
	hasVideoInput := false
	hasAudioInput := false
	hasSubInput := false

	for i, enc := range task.Encoders {
		mtype := "video"
		if i < len(mediaTypes) {
			mtype = mediaTypes[i]
		}
		var prof encoderProbeProfile
		if i < len(profiles) {
			prof = profiles[i]
		}
		switch mtype {
		case "audio":
			if !hasAudioInput {
				args = append(args, "-f", "lavfi", "-i", prof.audioLavfiSource())
				hasAudioInput = true
			}
			outputOpts = append(outputOpts, "-t", "0.05")
			outputOpts = append(outputOpts, prof.ExtraOutputArgs...)
			outputOpts = append(outputOpts, "-c:a", enc)
		case "subtitle":
			if !hasSubInput {
				var subPath string
				var wErr error
				if prof.BitmapSubtitle {
					subPath = filepath.Join(tmpDir, fmt.Sprintf("sub-%03d.sup", idx))
					wErr = writeSampleBitmapSubtitle(subPath)
				} else {
					subPath = filepath.Join(tmpDir, fmt.Sprintf("sub-%03d.srt", idx))
					wErr = writeSampleSubtitle(subPath)
				}
				if wErr != nil {
					return ffexec.Result{}, nil, "Unable to write sample subtitle file for format probe.", nil
				}
				args = append(args, "-i", subPath)
				hasSubInput = true
			}
			outputOpts = append(outputOpts, "-c:s", enc)
		default: // video or image
			if !hasVideoInput {
				args = append(args, "-f", "lavfi", "-i", prof.videoLavfiSource())
				hasVideoInput = true
			}
			frames := "1"
			if mtype == "video" {
				frames = "2"
			}
			outputOpts = append(outputOpts, "-frames:v", frames)
			if prof.PixelFormat != "" {
				outputOpts = append(outputOpts, "-pix_fmt", prof.PixelFormat)
			} else if isHardwareEncoder(enc) {
				outputOpts = append(outputOpts, "-pix_fmt", "nv12")
			}
			outputOpts = append(outputOpts, prof.ExtraOutputArgs...)
			outputOpts = append(outputOpts, "-c:v", enc)
		}
	}

	args = append(args, outputOpts...)
	if strings.EqualFold(spec.MuxerName, "image2") {
		args = append(args, "-update", "1")
	}
	args = append(args, "-f", spec.MuxerName, outPath)

	runner := r.execRunner(opts.Timeout)
	res, runErr := runner.Run(ctx, ffmpeg, args...)
	return res, args, "", runErr
}

func combineFormatNotes(resolutionHint string, profiles []encoderProbeProfile) string {
	var parts []string
	if resolutionHint != "" {
		parts = append(parts, resolutionHint)
	}
	for _, p := range profiles {
		if p.Note != "" && !slices.Contains(parts, p.Note) {
			parts = append(parts, p.Note)
		}
	}
	return strings.Join(parts, "; ")
}
