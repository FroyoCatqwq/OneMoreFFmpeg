package preflight

import (
	"context"
	"fmt"
	"slices"
	"strings"

	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/core/model"
	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/infra/ffexec"
)

type formatProbeRequest struct {
	FFmpeg   string
	FFprobe  string
	FFplay   string
	TmpDir   string
	Index    int
	Task     formatProbeTask
	Spec     resolvedFormat
	Declared declaredCatalog
	Opts     Options
	HW       *model.HardwareData
	Staged   *stagedInput
}

type streamAttempt struct {
	encoders    []string
	mediaTypes  []string
	profiles    []encoderProbeProfile
	subFormat   string
	companion   bool
	attachedPic bool
}

type formatAttemptOutcome struct {
	lastRes        ffexec.Result
	lastArgs       []string
	lastRunErr     error
	lastVerify     verifyResult
	ffprobeMissing bool
	ffplayMissing  bool
}

func (r *Runner) probeOneFormat(ctx context.Context, req formatProbeRequest) (model.PreflightFormatProbe, bool, bool) {
	probe, mediaTypes, done := initFormatProbeAndPreflightChecks(req)
	if done {
		return probe, false, false
	}

	profiles := make([]encoderProbeProfile, len(req.Task.Encoders))
	for i, enc := range req.Task.Encoders {
		profiles[i] = knownEncoderProfile(enc, mediaTypes[i])
	}

	out := &formatAttemptOutcome{}
	if ok, skipHint := r.tryFormatProfiles(ctx, req, &probe, mediaTypes, profiles, "m", "encode", out); ok {
		return probe, out.ffprobeMissing, out.ffplayMissing
	} else if skipHint != "" {
		probe.Status = model.PreflightStatusSkipped
		probe.Hint = skipHint
		return probe, out.ffprobeMissing, out.ffplayMissing
	}

	probe.CommandLine = ffexec.FormatCommand(req.FFmpeg, out.lastArgs)
	probe.ExitCode = out.lastRes.ExitCode

	if len(req.Task.Encoders) == 1 && mediaTypes[0] == "audio" && isNativeFormatOnlyAudioFailure(out.lastRes.Stderr) {
		probe.Status = model.PreflightStatusSkipped
		probe.StderrSummary = stderrSummary(out.lastRes.Stderr)
		probe.RawStderr = out.lastRes.Stderr
		probe.Hint = "Encoder requires native DSD input stream (cannot convert synthetic PCM)."
		return probe, out.ffprobeMissing, out.ffplayMissing
	}

	if len(req.Task.Encoders) == 1 && (out.lastRunErr != nil || out.lastRes.ExitCode != 0) {
		if retryProf, ok := r.deriveRetryProfileFromFailure(ctx, req.Opts, req.Task.Encoders[0], mediaTypes[0], out.lastRes.Stderr, profiles[0]); ok {
			if retryOK, _ := r.tryFormatProfiles(ctx, req, &probe, mediaTypes, []encoderProbeProfile{retryProf}, "r", "retry", out); retryOK {
				return probe, out.ffprobeMissing, out.ffplayMissing
			}
		}
	}

	finalizeFailedFormatProbe(req, &probe, out)
	return probe, out.ffprobeMissing, out.ffplayMissing
}

func initFormatProbeAndPreflightChecks(req formatProbeRequest) (model.PreflightFormatProbe, []string, bool) {
	mediaTypes := make([]string, len(req.Task.Encoders))
	encoderDetails := make([]model.PreflightEncoderDetail, len(req.Task.Encoders))
	var missing []string
	for i, enc := range req.Task.Encoders {
		mt := req.Declared.encoderMediaType(enc)
		mediaTypes[i] = mt
		encoderDetails[i] = model.PreflightEncoderDetail{
			Name:        enc,
			MediaType:   mt,
			CodecFamily: req.Declared.encoderCodecFamily(enc),
		}
		if !req.Declared.hasEncoder(enc) {
			missing = append(missing, enc)
		}
	}

	probe := model.PreflightFormatProbe{
		Format:         req.Task.Format,
		Encoders:       slices.Clone(req.Task.Encoders),
		MediaTypes:     mediaTypes,
		EncoderDetails: encoderDetails,
		CodecKey:       req.Task.CodecKey,
		Declared:       req.Spec.Declared && len(missing) == 0,
	}
	if !probe.Declared {
		probe.Status = model.PreflightStatusNotDeclared
		if !req.Spec.Declared {
			probe.Hint = fmt.Sprintf("Output format %q is not declared by this FFmpeg build.", req.Task.Format)
		} else {
			probe.Hint = fmt.Sprintf("Encoder(s) %s not declared by this FFmpeg build.", strings.Join(missing, ", "))
		}
		return probe, mediaTypes, true
	}

	if req.Staged != nil {
		needsVideo := slices.Contains(mediaTypes, "video") || (slices.Contains(mediaTypes, "image") && !req.Staged.HasAttachedPic)
		if needsVideo && req.Staged.HasVideo && !req.Staged.VideoDecodeOK {
			probe.Status = model.PreflightStatusDeclaredButFailed
			probe.FailureReason = ReasonInputDecodeFailed
			probe.StderrSummary = req.Staged.VideoDecodeError
			probe.Hint = formatInputDecodeFailureHint("video", req.Staged.VideoDecodeReason, req.Staged.VideoDecodeHint)
			return probe, mediaTypes, true
		}
		if slices.Contains(mediaTypes, "audio") && req.Staged.HasAudio && !req.Staged.AudioDecodeOK {
			probe.Status = model.PreflightStatusDeclaredButFailed
			probe.FailureReason = ReasonInputDecodeFailed
			probe.StderrSummary = req.Staged.AudioDecodeError
			probe.Hint = formatInputDecodeFailureHint("audio", req.Staged.AudioDecodeReason, req.Staged.AudioDecodeHint)
			return probe, mediaTypes, true
		}
	}

	if req.Spec.IsImageExtension && req.Spec.RequiredCodecFam != "" {
		for i, enc := range req.Task.Encoders {
			fam := req.Declared.encoderCodecFamily(enc)
			if mediaTypes[i] != "image" || fam != req.Spec.RequiredCodecFam {
				probe.Status = model.PreflightStatusDeclaredButFailed
				probe.FailureReason = ReasonFormatIncompatible
				probe.Hint = fmt.Sprintf(
					"Image format %q (%s) expects codec family %q, not %q (%s); use a matching format or --format image2.",
					req.Task.Format, req.Spec.FileExt, req.Spec.RequiredCodecFam, enc, fam,
				)
				return probe, mediaTypes, true
			}
		}
	}
	return probe, mediaTypes, false
}

func buildFormatStreamAttempts(req formatProbeRequest, mediaTypes []string, primaryProfiles []encoderProbeProfile) []streamAttempt {
	subMode := normalizeSubtitleMode(req.Opts.SubtitleMode)
	subFmt := normalizeSubtitleFormat(req.Opts.SubtitleFormat)
	wantSoftSub := subMode == SubtitleModeSoft || subMode == SubtitleModeBoth
	hasVideo := slices.Contains(mediaTypes, "video")
	hasAudio := slices.Contains(mediaTypes, "audio")
	hasImage := slices.Contains(mediaTypes, "image")
	hasSub := slices.Contains(mediaTypes, "subtitle")

	base := streamAttempt{
		encoders:    req.Task.Encoders,
		mediaTypes:  mediaTypes,
		profiles:    primaryProfiles,
		attachedPic: hasAudio && hasImage && !hasVideo,
	}

	if req.Spec.SupportsAttachedPic && len(req.Task.Encoders) == 1 && mediaTypes[0] == "image" {
		compAudio, _ := companionFormatStreams(req.Spec, req.Declared)
		if compAudio != "" {
			return []streamAttempt{{
				encoders:    []string{compAudio, req.Task.Encoders[0]},
				mediaTypes:  []string{"audio", "image"},
				profiles:    []encoderProbeProfile{knownEncoderProfile(compAudio, "audio"), primaryProfiles[0]},
				attachedPic: true,
			}}
		}
		base.attachedPic = true
		return []streamAttempt{base}
	}
	if !hasVideo || req.Spec.IsImageExtension {
		return []streamAttempt{base}
	}
	if wantSoftSub && subFmt != "auto" && !hasSub {
		if subEnc := softSubtitleEncoderForFormat(subFmt, req.Declared); subEnc != "" {
			return []streamAttempt{{
				encoders:   append(slices.Clone(req.Task.Encoders), subEnc),
				mediaTypes: append(slices.Clone(mediaTypes), "subtitle"),
				profiles:   append(slices.Clone(primaryProfiles), knownEncoderProfile(subEnc, "subtitle")),
				subFormat:  subFmt,
			}}
		}
	}
	if len(req.Task.Encoders) != 1 || mediaTypes[0] != "video" {
		return []streamAttempt{base}
	}
	compAudio, compSub := companionFormatStreams(req.Spec, req.Declared)
	var attempts []streamAttempt
	if wantSoftSub && compAudio != "" && compSub != "" {
		attempts = append(attempts, streamAttempt{
			encoders:   []string{req.Task.Encoders[0], compAudio, compSub},
			mediaTypes: []string{"video", "audio", "subtitle"},
			profiles:   []encoderProbeProfile{primaryProfiles[0], knownEncoderProfile(compAudio, "audio"), knownEncoderProfile(compSub, "subtitle")},
			companion:  true,
		})
	}
	if compAudio != "" {
		attempts = append(attempts, streamAttempt{
			encoders:   []string{req.Task.Encoders[0], compAudio},
			mediaTypes: []string{"video", "audio"},
			profiles:   []encoderProbeProfile{primaryProfiles[0], knownEncoderProfile(compAudio, "audio")},
			companion:  true,
		})
	}
	return append(attempts, base)
}

func (r *Runner) tryFormatProfiles(
	ctx context.Context,
	req formatProbeRequest,
	probe *model.PreflightFormatProbe,
	mediaTypes []string,
	curProfiles []encoderProbeProfile,
	tag, phase string,
	out *formatAttemptOutcome,
) (bool, string) {
	subMode := normalizeSubtitleMode(req.Opts.SubtitleMode)
	subFmt := normalizeSubtitleFormat(req.Opts.SubtitleFormat)
	wantBurnSub := subMode == SubtitleModeBurn || subMode == SubtitleModeBoth
	useNoise := req.Declared.hasFilter("noise")

	for ai, att := range buildFormatStreamAttempts(req, mediaTypes, curProfiles) {
		suffix := fmt.Sprintf("%s-%d", tag, ai)
		res, args, skipHint, vr, runErr := r.runSingleFormatAttempt(ctx, req, mediaTypes, att, suffix, phase, useNoise)
		if skipHint != "" {
			if att.companion {
				continue
			}
			return false, skipHint
		}
		if vr.FFprobeMissing {
			out.ffprobeMissing = true
		}
		if vr.FFplayMissing {
			out.ffplayMissing = true
		}
		out.lastRes, out.lastArgs, out.lastRunErr, out.lastVerify = res, args, runErr, vr
		if runErr == nil && res.ExitCode == 0 && vr.OK {
			verifyStages := slices.Clone(vr.Stages)
			verifyCmds := slices.Clone(vr.Commands)
			if wantBurnSub && !req.Spec.IsImageExtension {
				burnVR, ok := r.runBurnInVerificationIfNeeded(ctx, req, mediaTypes, curProfiles, suffix, subFmt, probe)
				if !ok {
					out.lastVerify = burnVR
					return false, ""
				}
				verifyStages = append(verifyStages, burnVR.Stages...)
				verifyCmds = append(verifyCmds, burnVR.Commands...)
			}
			probe.CommandLine = ffexec.FormatCommand(req.FFmpeg, args)
			probe.DurationMs += res.DurationMs + vr.DurationMs
			probe.ExitCode = res.ExitCode
			probe.Status = model.PreflightStatusSupported
			subOnly := slices.Contains(mediaTypes, "subtitle") && !slices.Contains(mediaTypes, "video") && !slices.Contains(mediaTypes, "image") && !slices.Contains(mediaTypes, "audio")
			probe.Verified = !vr.FFprobeMissing && (!req.Opts.VerifyPlay || vr.VerifiedWithFFplay || subOnly)
			probe.VerifyStages = verifyStages
			probe.VerifyCommands = verifyCmds
			probe.Hint = combineFormatNotes(req.Spec.ResolutionHint, curProfiles)
			return true, ""
		}
		if !att.companion {
			probe.DurationMs += res.DurationMs + vr.DurationMs
		}
	}
	return false, ""
}

func (r *Runner) runSingleFormatAttempt(
	ctx context.Context,
	req formatProbeRequest,
	mediaTypes []string,
	att streamAttempt,
	suffix, phase string,
	useNoise bool,
) (ffexec.Result, []string, string, verifyResult, error) {
	res, args, outPath, tmpFiles, skipHint, runErr := r.execFormatProbe(ctx, formatExecRequest{
		FFmpeg:      req.FFmpeg,
		TmpDir:      req.TmpDir,
		Index:       req.Index,
		Suffix:      suffix,
		Phase:       phase,
		CodecKey:    req.Task.CodecKey,
		Encoders:    att.encoders,
		Spec:        req.Spec,
		MediaTypes:  att.mediaTypes,
		Profiles:    att.profiles,
		SubFormat:   att.subFormat,
		AttachedPic: att.attachedPic,
		UseNoise:    useNoise,
		Opts:        req.Opts,
		Staged:      req.Staged,
	})
	defer func() {
		removeProbeFile(outPath)
		for _, f := range tmpFiles {
			removeProbeFile(f)
		}
	}()
	if skipHint != "" || runErr != nil || res.ExitCode != 0 {
		return res, args, skipHint, verifyResult{}, runErr
	}
	vr := r.verifyFormatOutput(ctx, verifyOutputRequest{
		FFmpeg:            req.FFmpeg,
		FFprobe:           req.FFprobe,
		FFplay:            req.FFplay,
		OutPath:           outPath,
		PrimaryEncoders:   req.Task.Encoders,
		PrimaryMediaTypes: mediaTypes,
		AllEncoders:       att.encoders,
		AllMediaTypes:     att.mediaTypes,
		AttachedPic:       att.attachedPic,
		HasCustomInput:    req.Staged != nil,
		Declared:          req.Declared,
		Opts:              req.Opts,
	})
	return res, args, "", vr, nil
}

func (r *Runner) runBurnInVerificationIfNeeded(
	ctx context.Context,
	req formatProbeRequest,
	mediaTypes []string,
	curProfiles []encoderProbeProfile,
	suffix, subFmt string,
	probe *model.PreflightFormatProbe,
) (verifyResult, bool) {
	videoIdx := slices.Index(mediaTypes, "video")
	if videoIdx < 0 {
		return verifyResult{OK: true}, true
	}
	burnFmt := subFmt
	if burnFmt == "auto" {
		burnFmt = "ass"
	}
	subFixture, subErr := r.prepareSyntheticSubtitle(ctx, req.FFmpeg, req.TmpDir, fmt.Sprintf("%03d-%s-burn", req.Index, suffix), burnFmt, req.Opts)
	if subErr != nil {
		return verifyResult{
			OK:     false,
			Stage:  "subtitle_burn",
			Reason: ReasonFormatIncompatible,
			Hint:   "Unable to synthesize subtitle fixture for burn-in verification: " + subErr.Error(),
		}, false
	}
	defer removeProbeFile(subFixture.Path)
	burnVR := r.verifySubtitleBurnIn(ctx, subtitleBurnInRequest{
		FFmpeg:   req.FFmpeg,
		TmpDir:   req.TmpDir,
		Tag:      fmt.Sprintf("%03d-%s", req.Index, suffix),
		VideoEnc: req.Task.Encoders[videoIdx],
		Spec:     req.Spec,
		Profile:  curProfiles[videoIdx],
		Sub:      subFixture,
		Declared: req.Declared,
		Opts:     req.Opts,
	})
	probe.DurationMs += burnVR.DurationMs
	return burnVR, burnVR.OK
}

func finalizeFailedFormatProbe(req formatProbeRequest, probe *model.PreflightFormatProbe, out *formatAttemptOutcome) {
	if out.lastRunErr == nil && out.lastRes.ExitCode == 0 && !out.lastVerify.OK && out.lastVerify.Stage != "" {
		probe.Status = model.PreflightStatusDeclaredButFailed
		probe.FailureReason = out.lastVerify.Reason
		probe.Hint = out.lastVerify.Hint
		probe.StderrSummary = stderrSummary(out.lastVerify.Stderr)
		probe.RawStderr = out.lastVerify.Stderr
		if out.lastVerify.CommandLine != "" {
			probe.CommandLine = out.lastVerify.CommandLine
		}
		return
	}

	primaryBackend := "cpu"
	for _, enc := range req.Task.Encoders {
		if isHardwareEncoder(enc) {
			primaryBackend = inferBackend(enc)
			break
		}
	}
	probe.Status = model.PreflightStatusDeclaredButFailed
	probe.StderrSummary = stderrSummary(out.lastRes.Stderr)
	probe.RawStderr = out.lastRes.Stderr
	probe.FailureReason, probe.Hint = ClassifyFailure("format_codec", req.Task.Format+":"+req.Task.CodecKey, primaryBackend, out.lastRes.Stderr, out.lastRunErr, req.HW)
	if probe.FailureReason == ReasonUnknownError && isDriverCrashExit(out.lastRes.ExitCode) {
		if primaryBackend != "cpu" {
			probe.FailureReason = ReasonHardwareFeatureUnsupported
			probe.Hint = "FFmpeg crashed inside the hardware driver/runtime during format probe; avoid this encoder/backend."
		} else {
			probe.Hint = "FFmpeg process crashed unexpectedly during format probe (access violation or SIGSEGV); rerun with --raw or choose another encoder."
		}
	}
}
