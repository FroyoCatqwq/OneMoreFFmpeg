package preflight

import (
	"context"
	"fmt"
	"slices"
	"strings"

	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/core/model"
	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/infra/ffexec"
)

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
) (model.PreflightFormatProbe, bool, bool) {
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
		return probe, false, false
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
			return probe, false, false
		}
		if slices.Contains(mediaTypes, "audio") && staged.HasAudio && !staged.AudioDecodeOK {
			probe.Status = model.PreflightStatusDeclaredButFailed
			probe.FailureReason = ReasonInputDecodeFailed
			probe.StderrSummary = staged.AudioDecodeError
			probe.Hint = formatInputDecodeFailureHint("audio", staged.AudioDecodeReason, staged.AudioDecodeHint)
			return probe, false, false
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
				return probe, false, false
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
		lastRes        ffexec.Result
		lastArgs       []string
		lastRunErr     error
		lastVerify     verifyResult
		ffprobeMissing bool
		ffplayMissing  bool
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
			if vr.FFprobeMissing {
				ffprobeMissing = true
			}
			if vr.FFplayMissing {
				ffplayMissing = true
			}
			lastRes = res
			lastArgs = args
			lastRunErr = runErr
			lastVerify = vr
			if runErr == nil && res.ExitCode == 0 && vr.OK {
				verifyStages := slices.Clone(vr.Stages)
				verifyCmds := slices.Clone(vr.Commands)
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
						verifyStages = append(verifyStages, burnVR.Stages...)
						verifyCmds = append(verifyCmds, burnVR.Commands...)
					}
				}
				probe.CommandLine = ffexec.FormatCommand(ffmpeg, args)
				probe.DurationMs += res.DurationMs + vr.DurationMs
				probe.ExitCode = res.ExitCode
				probe.Status = model.PreflightStatusSupported
				subOnly := slices.Contains(mediaTypes, "subtitle") && !slices.Contains(mediaTypes, "video") && !slices.Contains(mediaTypes, "image") && !slices.Contains(mediaTypes, "audio")
				probe.Verified = !vr.FFprobeMissing && (!opts.VerifyPlay || vr.VerifiedWithFFplay || subOnly)
				probe.VerifyStages = verifyStages
				probe.VerifyCommands = verifyCmds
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
		return probe, ffprobeMissing, ffplayMissing
	} else if skipHint != "" {
		probe.Status = model.PreflightStatusSkipped
		probe.Hint = skipHint
		return probe, ffprobeMissing, ffplayMissing
	}

	probe.CommandLine = ffexec.FormatCommand(ffmpeg, lastArgs)
	probe.ExitCode = lastRes.ExitCode

	if len(task.Encoders) == 1 && mediaTypes[0] == "audio" && isNativeFormatOnlyAudioFailure(lastRes.Stderr) {
		probe.Status = model.PreflightStatusSkipped
		probe.StderrSummary = stderrSummary(lastRes.Stderr)
		probe.RawStderr = lastRes.Stderr
		probe.Hint = "Encoder requires native DSD input stream (cannot convert synthetic PCM)."
		return probe, ffprobeMissing, ffplayMissing
	}

	// Adaptive retry for single-encoder format probes when encode failure stems
	// from encoder parameter constraints rather than container incompatibility.
	if len(task.Encoders) == 1 && (lastRunErr != nil || lastRes.ExitCode != 0) {
		if retryProf, ok := r.deriveRetryProfileFromFailure(ctx, opts, task.Encoders[0], mediaTypes[0], lastRes.Stderr, profiles[0]); ok {
			if retryOK, _ := tryWithProfiles([]encoderProbeProfile{retryProf}, "r", "retry"); retryOK {
				return probe, ffprobeMissing, ffplayMissing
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
		return probe, ffprobeMissing, ffplayMissing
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
	return probe, ffprobeMissing, ffplayMissing
}
