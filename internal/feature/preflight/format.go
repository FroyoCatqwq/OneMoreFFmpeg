package preflight

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"sync/atomic"

	"golang.org/x/sync/errgroup"

	apperrors "github.com/FroyoCatqwq/OneMoreFFmpeg/internal/core/errors"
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
) ([]model.PreflightFormatProbe, []model.Warning, error) {
	rawFormat := strings.TrimSpace(opts.Format)
	if rawFormat == "" {
		return nil, nil, nil
	}

	spec := r.resolveOutputFormat(ctx, opts, rawFormat, declared)
	tasks := buildFormatProbeTasks(spec, opts, declared)
	if len(tasks) == 0 {
		return nil, nil, nil
	}

	tmpDir, err := createProbeTempDir(opts, "omf-preflight-fmt-*")
	if err != nil {
		return nil, nil, err
	}
	defer func() { _ = os.RemoveAll(tmpDir) }()

	ffprobe := resolveSiblingTool(opts.Installation.FFprobe, ffmpeg, "ffprobe")
	ffplay := resolveSiblingTool(opts.Installation.FFplay, ffmpeg, "ffplay")

	tracker := newProbeProgressTracker(opts.ProgressWriter, "format "+rawFormat, len(tasks), opts.Now)
	defer tracker.Close()

	results := make([]model.PreflightFormatProbe, len(tasks))
	var ffplayMissing atomic.Bool
	var mu sync.Mutex
	var group errgroup.Group
	limit := opts.MaxParallel
	if limit <= 0 {
		limit = defaultParallelism()
	}
	group.SetLimit(limit)

	for i, task := range tasks {
		group.Go(func() error {
			label := strings.Join(task.Encoders, "+")
			tracker.Start(label)
			defer tracker.Done(label)
			probe, missingPlay := r.probeOneFormat(ctx, ffmpeg, ffprobe, ffplay, tmpDir, i, task, spec, declared, opts, hw)
			if missingPlay {
				ffplayMissing.Store(true)
			}
			mu.Lock()
			results[i] = probe
			mu.Unlock()
			return nil
		})
	}
	_ = group.Wait()

	var warnings []model.Warning
	if opts.VerifyPlay && ffplayMissing.Load() {
		warnings = append(warnings, model.Warning{
			Code:    string(apperrors.W1002),
			Message: "ffplay binary not found alongside ffmpeg; skipped ffplay playback check (ffprobe + ffmpeg decode verification still ran)",
		})
	}
	return results, warnings, nil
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
	ffmpeg, ffprobe, ffplay, tmpDir string,
	idx int,
	task formatProbeTask,
	spec resolvedFormat,
	declared declaredCatalog,
	opts Options,
	hw *model.HardwareData,
) (model.PreflightFormatProbe, bool) {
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
		return probe, false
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
				return probe, false
			}
		}
	}

	profiles := make([]encoderProbeProfile, len(task.Encoders))
	for i, enc := range task.Encoders {
		profiles[i] = knownEncoderProfile(enc, mediaTypes[i])
	}

	// For single video encoder probes in multi-stream containers, automatically
	// attach a compatible companion audio stream (and companion subtitle stream
	// when the container supports subtitles). Fall back cleanly to video+audio
	// or video-only if companion streams cause container issues so a valid video
	// encoder is never falsely rejected.
	type streamAttempt struct {
		encoders   []string
		mediaTypes []string
		profiles   []encoderProbeProfile
		companion  bool
	}
	buildAttempts := func(primaryProfiles []encoderProbeProfile) []streamAttempt {
		base := streamAttempt{
			encoders:   task.Encoders,
			mediaTypes: mediaTypes,
			profiles:   primaryProfiles,
		}
		if len(task.Encoders) != 1 || mediaTypes[0] != "video" || spec.IsImageExtension {
			return []streamAttempt{base}
		}
		compAudio, compSub := companionFormatStreams(spec, declared)
		var attempts []streamAttempt
		if compAudio != "" && compSub != "" {
			attempts = append(attempts, streamAttempt{
				encoders:   []string{task.Encoders[0], compAudio, compSub},
				mediaTypes: []string{"video", "audio", "subtitle"},
				profiles:   []encoderProbeProfile{primaryProfiles[0], knownEncoderProfile(compAudio, "audio"), knownEncoderProfile(compSub, "subtitle")},
				companion:  true,
			})
		}
		if compAudio != "" {
			attempts = append(attempts, streamAttempt{
				encoders:   []string{task.Encoders[0], compAudio},
				mediaTypes: []string{"video", "audio"},
				profiles:   []encoderProbeProfile{primaryProfiles[0], knownEncoderProfile(compAudio, "audio")},
				companion:  true,
			})
		}
		attempts = append(attempts, base)
		return attempts
	}

	runAttempt := func(att streamAttempt, suffix, phase string) (ffexec.Result, []string, string, string, verifyResult, error) {
		res, args, outPath, skipHint, runErr := r.execFormatProbe(ctx, ffmpeg, tmpDir, idx, suffix, phase, task.CodecKey, att.encoders, spec, att.mediaTypes, att.profiles, opts)
		if skipHint != "" || runErr != nil || res.ExitCode != 0 {
			return res, args, outPath, skipHint, verifyResult{}, runErr
		}
		vr := r.verifyFormatOutput(ctx, ffmpeg, ffprobe, ffplay, outPath, task.Encoders, mediaTypes, att.mediaTypes, declared, opts)
		return res, args, outPath, "", vr, nil
	}

	var (
		lastRes       ffexec.Result
		lastArgs      []string
		lastRunErr    error
		lastVerify    verifyResult
		ffplayMissing bool
	)

	tryWithProfiles := func(curProfiles []encoderProbeProfile, tag, phase string) (bool, string) {
		attempts := buildAttempts(curProfiles)
		for ai, att := range attempts {
			suffix := fmt.Sprintf("%s-%d", tag, ai)
			res, args, _, skipHint, vr, runErr := runAttempt(att, suffix, phase)
			if skipHint != "" {
				if att.companion {
					continue
				}
				return false, skipHint
			}
			if vr.FFplayMissing {
				ffplayMissing = true
			}
			lastRes = res
			lastArgs = args
			lastRunErr = runErr
			lastVerify = vr
			if runErr == nil && res.ExitCode == 0 && vr.OK {
				probe.CommandLine = ffexec.FormatCommand(ffmpeg, args)
				probe.DurationMs += res.DurationMs + vr.DurationMs
				probe.ExitCode = res.ExitCode
				probe.Status = model.PreflightStatusSupported
				probe.Hint = combineFormatNotes(spec.ResolutionHint, curProfiles)
				return true, ""
			}
			// If a companion multi-stream attempt failed, fall through to the
			// next simpler attempt (video+audio -> video-only) before giving up.
			if att.companion {
				continue
			}
			probe.DurationMs += res.DurationMs + vr.DurationMs
		}
		return false, ""
	}

	if ok, skipHint := tryWithProfiles(profiles, "m", "encode"); ok {
		return probe, ffplayMissing
	} else if skipHint != "" {
		probe.Status = model.PreflightStatusSkipped
		probe.Hint = skipHint
		return probe, ffplayMissing
	}

	probe.CommandLine = ffexec.FormatCommand(ffmpeg, lastArgs)
	probe.ExitCode = lastRes.ExitCode

	if len(task.Encoders) == 1 && mediaTypes[0] == "audio" && isNativeFormatOnlyAudioFailure(lastRes.Stderr) {
		probe.Status = model.PreflightStatusSkipped
		probe.StderrSummary = stderrSummary(lastRes.Stderr)
		probe.RawStderr = lastRes.Stderr
		probe.Hint = "Encoder requires native DSD input stream (cannot convert synthetic PCM)."
		return probe, ffplayMissing
	}

	// Adaptive retry for single-encoder format probes when encode failure stems
	// from encoder parameter constraints rather than container incompatibility.
	if len(task.Encoders) == 1 && (lastRunErr != nil || lastRes.ExitCode != 0) {
		if retryProf, ok := r.deriveRetryProfileFromFailure(ctx, opts, task.Encoders[0], mediaTypes[0], lastRes.Stderr, profiles[0]); ok {
			if retryOK, _ := tryWithProfiles([]encoderProbeProfile{retryProf}, "r", "retry"); retryOK {
				return probe, ffplayMissing
			}
		}
	}

	// If FFmpeg encode exited 0 but round-trip verification (ffprobe / decode / ffplay) failed,
	// report the verification failure directly.
	if lastRunErr == nil && lastRes.ExitCode == 0 && !lastVerify.OK && lastVerify.Stage != "" {
		probe.Status = model.PreflightStatusDeclaredButFailed
		probe.FailureReason = lastVerify.Reason
		probe.Hint = lastVerify.Hint
		probe.StderrSummary = stderrSummary(lastVerify.Stderr)
		probe.RawStderr = lastVerify.Stderr
		if lastVerify.CommandLine != "" {
			probe.CommandLine = lastVerify.CommandLine
		}
		return probe, ffplayMissing
	}

	primaryBackend := "cpu"
	for _, enc := range task.Encoders {
		if isHardwareEncoder(enc) {
			primaryBackend = inferBackend(enc)
			break
		}
	}

	probe.Status = model.PreflightStatusDeclaredButFailed
	probe.StderrSummary = stderrSummary(lastRes.Stderr)
	probe.RawStderr = lastRes.Stderr
	probe.FailureReason, probe.Hint = ClassifyFailure("format_codec", task.Format+":"+task.CodecKey, primaryBackend, lastRes.Stderr, lastRunErr, hw)
	if probe.FailureReason == ReasonUnknownError && isDriverCrashExit(lastRes.ExitCode) {
		if primaryBackend != "cpu" {
			probe.FailureReason = ReasonHardwareFeatureUnsupported
			probe.Hint = "FFmpeg crashed inside the hardware driver/runtime during format probe; avoid this encoder/backend."
		} else {
			probe.Hint = "FFmpeg process crashed unexpectedly during format probe (access violation or SIGSEGV); rerun with --raw or choose another encoder."
		}
	}
	return probe, ffplayMissing
}

func companionFormatStreams(spec resolvedFormat, declared declaredCatalog) (audioEnc, subEnc string) {
	if defAudio := spec.MuxerDefaults.DefaultAudio; defAudio != "" {
		if enc := declared.findPreferredEncoderForCodec(defAudio); enc != "" && !declared.isExperimentalEncoder(enc) && !isHardwareEncoder(enc) {
			audioEnc = enc
		}
	}
	defSub := spec.MuxerDefaults.DefaultSubtitle
	if defSub == "" {
		switch strings.ToLower(spec.MuxerName) {
		case "mp4", "mov", "3gp", "3g2":
			defSub = "mov_text"
		case "matroska":
			defSub = "subrip"
		case "webm":
			defSub = "webvtt"
		}
	}
	if defSub != "" {
		if enc := declared.findPreferredEncoderForCodec(defSub); enc != "" && !declared.isExperimentalEncoder(enc) && !knownEncoderProfile(enc, "subtitle").BitmapSubtitle {
			subEnc = enc
		}
	}
	return audioEnc, subEnc
}

func (r *Runner) execFormatProbe(
	ctx context.Context,
	ffmpeg, tmpDir string,
	idx int,
	suffix, phase, codecKey string,
	encoders []string,
	spec resolvedFormat,
	mediaTypes []string,
	profiles []encoderProbeProfile,
	opts Options,
) (ffexec.Result, []string, string, string, error) {
	ext := spec.FileExt
	if ext == "" {
		ext = ".out"
	}
	outPath := filepath.Join(tmpDir, fmt.Sprintf("probe-%03d-%s-%s%s", idx, suffix, strings.ReplaceAll(codecKey, "+", "_"), ext))
	args := []string{"-hide_banner", "-loglevel", "error", "-y"}

	var outputOpts []string
	hasVideoInput := false
	hasAudioInput := false
	hasSubInput := false

	for i, enc := range encoders {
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
			outputOpts = append(outputOpts, "-t", defaultProbeAudioDuration)
			outputOpts = append(outputOpts, prof.ExtraOutputArgs...)
			outputOpts = append(outputOpts, "-c:a", enc)
		case "subtitle":
			if !hasSubInput {
				var subPath string
				var wErr error
				if prof.BitmapSubtitle {
					subPath = filepath.Join(tmpDir, fmt.Sprintf("sub-%03d-%s.sup", idx, suffix))
					wErr = writeSampleBitmapSubtitle(subPath)
				} else {
					subPath = filepath.Join(tmpDir, fmt.Sprintf("sub-%03d-%s.srt", idx, suffix))
					wErr = writeSampleSubtitle(subPath)
				}
				if wErr != nil {
					return ffexec.Result{}, nil, "", "Unable to write sample subtitle file for format probe.", nil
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
			frames := defaultProbeImageFrames
			if mtype == "video" {
				frames = defaultProbeVideoFrames
			}
			outputOpts = append(outputOpts, "-frames:v", frames)
			if prof.PixelFormat != "" {
				outputOpts = append(outputOpts, "-pix_fmt", prof.PixelFormat)
			} else if isHardwareEncoder(enc) {
				outputOpts = append(outputOpts, "-pix_fmt", "nv12")
			}
			outputOpts = append(outputOpts, prof.colorOutputArgs()...)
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
	res, runErr := runner.Run(ffexec.WithCommandPhase(ctx, phase), ffmpeg, args...)
	return res, args, outPath, "", runErr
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
