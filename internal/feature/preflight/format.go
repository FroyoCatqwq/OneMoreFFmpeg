package preflight

import (
	"context"
	"fmt"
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
	staged *stagedInput,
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
	defer cleanupProbeDir(tmpDir)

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
			probe, missingPlay := r.probeOneFormat(ctx, ffmpeg, ffprobe, ffplay, tmpDir, i, task, spec, declared, opts, hw, staged)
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
	staged *stagedInput,
) (model.PreflightFormatProbe, bool) {
	mediaTypes := make([]string, len(task.Encoders))
	encoderDetails := make([]model.PreflightEncoderDetail, len(task.Encoders))
	var missing []string
	for i, enc := range task.Encoders {
		mt := declared.encoderMediaType(enc)
		mediaTypes[i] = mt
		encoderDetails[i] = model.PreflightEncoderDetail{
			Name:        enc,
			MediaType:   mt,
			CodecFamily: declared.encoderCodecFamily(enc),
		}
		if !declared.hasEncoder(enc) {
			missing = append(missing, enc)
		}
	}

	probe := model.PreflightFormatProbe{
		Format:         task.Format,
		Encoders:       slices.Clone(task.Encoders),
		MediaTypes:     mediaTypes,
		EncoderDetails: encoderDetails,
		CodecKey:       task.CodecKey,
		Declared:       spec.Declared && len(missing) == 0,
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

	// If a real --input file was supplied and its video/audio stream cannot be
	// decoded by this FFmpeg build (e.g. 10-bit AVS2 on 8-bit libdavs2), fail
	// input-dependent format probes honestly with input_decode_failed.
	if staged != nil {
		needsVideo := slices.Contains(mediaTypes, "video") || (slices.Contains(mediaTypes, "image") && !staged.HasAttachedPic)
		if needsVideo && staged.HasVideo && !staged.VideoDecodeOK {
			probe.Status = model.PreflightStatusDeclaredButFailed
			probe.FailureReason = ReasonInputDecodeFailed
			probe.StderrSummary = staged.VideoDecodeError
			probe.Hint = formatInputDecodeFailureHint("video", staged.VideoDecodeReason, staged.VideoDecodeHint)
			return probe, false
		}
		if slices.Contains(mediaTypes, "audio") && staged.HasAudio && !staged.AudioDecodeOK {
			probe.Status = model.PreflightStatusDeclaredButFailed
			probe.FailureReason = ReasonInputDecodeFailed
			probe.StderrSummary = staged.AudioDecodeError
			probe.Hint = formatInputDecodeFailureHint("audio", staged.AudioDecodeReason, staged.AudioDecodeHint)
			return probe, false
		}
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

	subMode := normalizeSubtitleMode(opts.SubtitleMode)
	subFmt := normalizeSubtitleFormat(opts.SubtitleFormat)
	explicitSubFmt := subFmt != "auto"
	wantSoftSub := subMode == SubtitleModeSoft || subMode == SubtitleModeBoth
	wantBurnSub := subMode == SubtitleModeBurn || subMode == SubtitleModeBoth
	useNoise := declared.hasFilter("noise")

	type streamAttempt struct {
		encoders    []string
		mediaTypes  []string
		profiles    []encoderProbeProfile
		subFormat   string // explicit subtitle format override for companion/soft subtitle
		companion   bool
		attachedPic bool
	}
	buildAttempts := func(primaryProfiles []encoderProbeProfile) []streamAttempt {
		hasVideo := slices.Contains(mediaTypes, "video")
		hasAudio := slices.Contains(mediaTypes, "audio")
		hasImage := slices.Contains(mediaTypes, "image")
		hasSub := slices.Contains(mediaTypes, "subtitle")

		base := streamAttempt{
			encoders:    task.Encoders,
			mediaTypes:  mediaTypes,
			profiles:    primaryProfiles,
			attachedPic: hasAudio && hasImage && !hasVideo,
		}

		// Audio containers supporting embedded cover art (e.g. flac, mp3, m4a, mka, wma):
		// a standalone image encoder probe pairs with the format's default audio encoder
		// using `-disposition:v:0 attached_pic` so cover-art compatibility is tested realistically.
		if spec.SupportsAttachedPic && len(task.Encoders) == 1 && mediaTypes[0] == "image" {
			compAudio, _ := companionFormatStreams(spec, declared)
			if compAudio != "" {
				return []streamAttempt{
					{
						encoders:    []string{compAudio, task.Encoders[0]},
						mediaTypes:  []string{"audio", "image"},
						profiles:    []encoderProbeProfile{knownEncoderProfile(compAudio, "audio"), primaryProfiles[0]},
						attachedPic: true,
					},
				}
			}
			base.attachedPic = true
			return []streamAttempt{base}
		}

		if !hasVideo || spec.IsImageExtension {
			return []streamAttempt{base}
		}

		// Explicit --subtitle-format with soft/both mode attaches that exact
		// subtitle format without silently dropping it on failure.
		if wantSoftSub && explicitSubFmt && !hasSub {
			subEnc := softSubtitleEncoderForFormat(subFmt, declared)
			if subEnc != "" {
				encs := append(slices.Clone(task.Encoders), subEnc)
				mts := append(slices.Clone(mediaTypes), "subtitle")
				profs := append(slices.Clone(primaryProfiles), knownEncoderProfile(subEnc, "subtitle"))
				return []streamAttempt{{
					encoders:   encs,
					mediaTypes: mts,
					profiles:   profs,
					subFormat:  subFmt,
					companion:  false,
				}}
			}
		}

		if len(task.Encoders) != 1 || mediaTypes[0] != "video" {
			return []streamAttempt{base}
		}
		compAudio, compSub := companionFormatStreams(spec, declared)
		var attempts []streamAttempt
		if wantSoftSub && compAudio != "" && compSub != "" {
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

	runAttempt := func(att streamAttempt, suffix, phase string) (ffexec.Result, []string, string, verifyResult, error) {
		res, args, outPath, tmpFiles, skipHint, runErr := r.execFormatProbe(
			ctx, ffmpeg, tmpDir, idx, suffix, phase, task.CodecKey,
			att.encoders, spec, att.mediaTypes, att.profiles, att.subFormat, att.attachedPic, useNoise, opts, staged,
		)
		defer func() {
			removeProbeFile(outPath)
			for _, f := range tmpFiles {
				removeProbeFile(f)
			}
		}()
		if skipHint != "" || runErr != nil || res.ExitCode != 0 {
			return res, args, skipHint, verifyResult{}, runErr
		}
		vr := r.verifyFormatOutput(ctx, ffmpeg, ffprobe, ffplay, outPath, task.Encoders, mediaTypes, att.encoders, att.mediaTypes, att.attachedPic, staged != nil, declared, opts)
		return res, args, "", vr, nil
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
			res, args, skipHint, vr, runErr := runAttempt(att, suffix, phase)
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
				// Run burn-in hardsub verification when requested for video outputs.
				if wantBurnSub && !spec.IsImageExtension {
					videoIdx := slices.Index(mediaTypes, "video")
					if videoIdx >= 0 {
						burnFmt := subFmt
						if burnFmt == "auto" {
							burnFmt = "ass"
						}
						subFixture, subErr := r.prepareSyntheticSubtitle(ctx, ffmpeg, tmpDir, fmt.Sprintf("%03d-%s-burn", idx, suffix), burnFmt, opts)
						if subErr != nil {
							lastVerify = verifyResult{
								OK:     false,
								Stage:  "subtitle_burn",
								Reason: ReasonFormatIncompatible,
								Hint:   "Unable to synthesize subtitle fixture for burn-in verification: " + subErr.Error(),
							}
							return false, ""
						}
						defer removeProbeFile(subFixture.Path)
						burnVR := r.verifySubtitleBurnIn(ctx, ffmpeg, tmpDir, fmt.Sprintf("%03d-%s", idx, suffix), task.Encoders[videoIdx], spec, curProfiles[videoIdx], subFixture, declared, opts)
						probe.DurationMs += burnVR.DurationMs
						if !burnVR.OK {
							lastVerify = burnVR
							return false, ""
						}
					}
				}
				probe.CommandLine = ffexec.FormatCommand(ffmpeg, args)
				probe.DurationMs += res.DurationMs + vr.DurationMs
				probe.ExitCode = res.ExitCode
				probe.Status = model.PreflightStatusSupported
				subOnly := slices.Contains(mediaTypes, "subtitle") && !slices.Contains(mediaTypes, "video") && !slices.Contains(mediaTypes, "image") && !slices.Contains(mediaTypes, "audio")
				probe.Verified = !opts.VerifyPlay || vr.VerifiedWithFFplay || subOnly
				probe.Hint = combineFormatNotes(spec.ResolutionHint, curProfiles)
				return true, ""
			}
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

	// If FFmpeg encode exited 0 but round-trip verification (ffprobe / decode /
	// subtitle / burn-in / ffplay) failed, report the verification failure directly.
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

func softSubtitleEncoderForFormat(subFmt string, declared declaredCatalog) string {
	switch strings.ToLower(strings.TrimSpace(subFmt)) {
	case "pgs":
		// FFmpeg demuxes/muxes HDMV PGS via stream copy (no PGS encoder exists).
		return "copy"
	case "dvdsub":
		if declared.hasEncoder("dvdsub") {
			return "dvdsub"
		}
		return "copy"
	case "dvbsub":
		if declared.hasEncoder("dvbsub") {
			return "dvbsub"
		}
		return "copy"
	case "ass":
		if declared.hasEncoder("ass") {
			return "ass"
		}
	case "vtt":
		if declared.hasEncoder("webvtt") {
			return "webvtt"
		}
	case "srt":
		if declared.hasEncoder("srt") {
			return "srt"
		}
		if declared.hasEncoder("subrip") {
			return "subrip"
		}
	}
	return ""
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
	subFormat string,
	attachedPic bool,
	useNoise bool,
	opts Options,
	staged *stagedInput,
) (ffexec.Result, []string, string, []string, string, error) {
	ext := spec.FileExt
	if ext == "" {
		ext = ".out"
	}
	outPath := filepath.Join(tmpDir, fmt.Sprintf("probe-%03d-%s-%s%s", idx, suffix, strings.ReplaceAll(codecKey, "+", "_"), ext))
	args := []string{"-hide_banner", "-loglevel", "error", "-y"}

	var outputOpts []string
	var mapOpts []string
	var tmpFiles []string
	inputCount := 0
	stagedInputIdx := -1
	videoInputIdx := -1
	audioInputIdx := -1
	subInputIdx := -1

	ensureStagedInput := func() int {
		if stagedInputIdx >= 0 {
			return stagedInputIdx
		}
		stagedInputIdx = inputCount
		args = append(args, "-i", staged.StagedPath)
		inputCount++
		return stagedInputIdx
	}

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
			if staged != nil && staged.HasAudio {
				inIdx := ensureStagedInput()
				mapOpts = append(mapOpts, "-map", fmt.Sprintf("%d:a:0", inIdx))
			} else {
				if audioInputIdx < 0 {
					audioInputIdx = inputCount
					args = append(args, "-f", "lavfi", "-i", prof.audioLavfiSource())
					inputCount++
				}
				mapOpts = append(mapOpts, "-map", fmt.Sprintf("%d:a:0", audioInputIdx))
			}
			outputOpts = append(outputOpts, "-t", defaultProbeAudioDuration)
			outputOpts = append(outputOpts, prof.audioChannelArgs()...)
			outputOpts = append(outputOpts, prof.audioBitrateArgs()...)
			outputOpts = append(outputOpts, prof.ExtraOutputArgs...)
			outputOpts = append(outputOpts, "-c:a", enc)
		case "subtitle":
			if staged != nil && staged.HasSubtitle && subFormat == "" {
				inIdx := ensureStagedInput()
				mapOpts = append(mapOpts, "-map", fmt.Sprintf("%d:s:0", inIdx))
			} else {
				if subInputIdx < 0 {
					chosenFmt := subFormat
					if chosenFmt == "" {
						if prof.BitmapSubtitle {
							chosenFmt = "pgs"
							if strings.EqualFold(enc, "xsub") {
								chosenFmt = "dvdsub"
							}
						} else {
							chosenFmt = "srt"
						}
					}
					if (strings.EqualFold(enc, "dvdsub") || strings.EqualFold(enc, "dvbsub")) &&
						(chosenFmt == "dvdsub" || chosenFmt == "dvbsub") {
						chosenFmt = "pgs"
					}
					subFixture, wErr := r.prepareSyntheticSubtitle(ctx, ffmpeg, tmpDir, fmt.Sprintf("%03d-%s", idx, suffix), chosenFmt, opts)
					if wErr != nil {
						return ffexec.Result{}, nil, outPath, tmpFiles, "Unable to write sample subtitle file for format probe: " + wErr.Error(), nil
					}
					tmpFiles = append(tmpFiles, subFixture.Path)
					if subFixture.Format == "pgs" {
						args = append(args, "-fix_sub_duration")
					}
					subInputIdx = inputCount
					args = append(args, "-i", subFixture.Path)
					inputCount++
				}
				mapOpts = append(mapOpts, "-map", fmt.Sprintf("%d:s:0", subInputIdx))
			}
			outputOpts = append(outputOpts, "-c:s", enc)
		default: // video or image
			usedStagedPic := false
			if mtype == "image" && staged != nil && staged.HasAttachedPic && staged.PicStreamIdx >= 0 {
				inIdx := ensureStagedInput()
				mapOpts = append(mapOpts, "-map", fmt.Sprintf("%d:%d", inIdx, staged.PicStreamIdx))
				usedStagedPic = true
			} else if staged != nil && staged.HasVideo {
				inIdx := ensureStagedInput()
				mapOpts = append(mapOpts, "-map", fmt.Sprintf("%d:v:0", inIdx))
			} else {
				if videoInputIdx < 0 {
					videoInputIdx = inputCount
					args = append(args, "-f", "lavfi", "-i", prof.videoLavfiSource(useNoise))
					inputCount++
				}
				mapOpts = append(mapOpts, "-map", fmt.Sprintf("%d:v:0", videoInputIdx))
			}
			frames := defaultProbeImageFrames
			if mtype == "video" {
				frames = defaultProbeVideoFrames
			}
			if !usedStagedPic {
				outputOpts = append(outputOpts, "-frames:v", frames)
			}
			if prof.PixelFormat != "" {
				outputOpts = append(outputOpts, "-pix_fmt", prof.PixelFormat)
			} else if isHardwareEncoder(enc) {
				outputOpts = append(outputOpts, "-pix_fmt", "nv12")
			}
			outputOpts = append(outputOpts, prof.colorOutputArgs()...)
			outputOpts = append(outputOpts, prof.videoBitrateArgs()...)
			outputOpts = append(outputOpts, prof.ExtraOutputArgs...)
			outputOpts = append(outputOpts, "-c:v", enc)
			if attachedPic {
				outputOpts = append(outputOpts, "-disposition:v:0", "attached_pic")
			}
		}
	}

	if stagedInputIdx >= 0 || attachedPic {
		args = append(args, mapOpts...)
	}
	args = append(args, outputOpts...)
	if strings.EqualFold(spec.MuxerName, "image2") {
		args = append(args, "-update", "1")
	}
	args = append(args, "-f", spec.MuxerName, outPath)

	runner := r.execRunner(opts.Timeout)
	res, runErr := runner.Run(ffexec.WithCommandPhase(ctx, phase), ffmpeg, args...)
	return res, args, outPath, tmpFiles, "", runErr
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
