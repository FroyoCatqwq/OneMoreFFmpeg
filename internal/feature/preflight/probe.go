package preflight

import (
	"context"
	"fmt"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/core/model"
	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/infra/ffexec"
	"golang.org/x/sync/errgroup"
)

func (r *Runner) runCheckTasks(
	ctx context.Context,
	ffmpeg string,
	tasks []probeTask,
	declared declaredCatalog,
	opts Options,
	hw *model.HardwareData,
	staged *stagedInput,
) []model.PreflightCheck {
	results := make([]model.PreflightCheck, len(tasks))
	tracker := newProbeProgressTracker(opts.ProgressWriter, "checks", len(tasks), opts.Now)
	defer tracker.Close()

	var mu sync.Mutex
	var group errgroup.Group
	group.SetLimit(opts.MaxParallel)

	for i, task := range tasks {
		group.Go(func() error {
			tracker.Start(task.Name)
			defer tracker.Done(task.Name)
			check := r.runOneCheck(ctx, ffmpeg, task, declared, opts, hw, staged)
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
	staged *stagedInput,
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
	if task.Kind == "encoder" && task.MediaType == "subtitle" {
		return r.probeSubtitleEncoder(ctx, ffmpeg, check, opts, hw)
	}

	// If a real --input file was supplied and its video/audio stream failed the
	// 1-frame decode health check (e.g. 10-bit AVS2 on an 8-bit libdavs2 build),
	// fail input-dependent encoder probes honestly and attribute the root cause
	// to input_decode_failed rather than misblaming the encoder.
	if task.Kind == "encoder" && staged != nil {
		if (task.MediaType == "video" || (task.MediaType == "image" && !staged.HasAttachedPic)) &&
			staged.HasVideo && !staged.VideoDecodeOK {
			check.Status = model.PreflightStatusDeclaredButFailed
			check.FailureReason = ReasonInputDecodeFailed
			check.StderrSummary = staged.VideoDecodeError
			check.Hint = formatInputDecodeFailureHint("video", staged.VideoDecodeReason, staged.VideoDecodeHint)
			return check
		}
		if task.MediaType == "audio" && staged.HasAudio && !staged.AudioDecodeOK {
			check.Status = model.PreflightStatusDeclaredButFailed
			check.FailureReason = ReasonInputDecodeFailed
			check.StderrSummary = staged.AudioDecodeError
			check.Hint = formatInputDecodeFailureHint("audio", staged.AudioDecodeReason, staged.AudioDecodeHint)
			return check
		}
	}

	profile := encoderProbeProfile{}
	if task.Kind == "encoder" {
		profile = knownEncoderProfile(task.Name, task.MediaType)
	}
	useNoise := declared.hasFilter("noise")

	args := buildProbeArgs(task, hw, profile, useNoise, staged)
	runner := r.execRunner(opts.Timeout)
	res, runErr := runner.Run(ffexec.WithCommandPhase(ctx, "probe"), ffmpeg, args...)
	check.CommandLine = ffexec.FormatCommand(ffmpeg, args)
	check.DurationMs = res.DurationMs
	check.ExitCode = res.ExitCode

	if runErr == nil && res.ExitCode == 0 && !hasSevereDecodeError(res.Stderr) {
		check.Status = model.PreflightStatusSupported
		check.Verified = r.verifyCheckPlayback(ctx, ffmpeg, task, profile, hw, declared, opts, &check)
		if profile.Note != "" {
			check.Hint = profile.Note
		}
		return check
	}

	// Native-format-only audio encoders (e.g. DSD) cannot be fed from PCM.
	if task.Kind == "encoder" && task.MediaType == "audio" && isNativeFormatOnlyAudioFailure(res.Stderr) {
		check.Status = model.PreflightStatusSkipped
		check.StderrSummary = stderrSummary(res.Stderr)
		check.RawStderr = res.Stderr
		check.Hint = "Encoder requires native DSD input stream (libswresample cannot convert synthetic PCM to DSD)."
		return check
	}

	// Adaptive retry: parse FFmpeg stderr / `-h encoder=<name>` for size, frame
	// rate, pixel format, bitrate, sample rate, or channel constraints and retry once.
	if task.Kind == "encoder" {
		if retryProf, ok := r.deriveRetryProfileFromFailure(ctx, opts, task.Name, task.MediaType, res.Stderr, profile); ok {
			retryArgs := buildProbeArgs(task, hw, retryProf, useNoise, staged)
			retryRes, retryErr := runner.Run(ffexec.WithCommandPhase(ctx, "retry"), ffmpeg, retryArgs...)
			if retryErr == nil && retryRes.ExitCode == 0 && !hasSevereDecodeError(retryRes.Stderr) {
				check.Status = model.PreflightStatusSupported
				check.Verified = r.verifyCheckPlayback(ctx, ffmpeg, task, retryProf, hw, declared, opts, &check)
				check.CommandLine = ffexec.FormatCommand(ffmpeg, retryArgs)
				check.DurationMs += retryRes.DurationMs
				check.ExitCode = retryRes.ExitCode
				check.Hint = retryProf.Note
				return check
			}
		}
	}

	check.Status = model.PreflightStatusDeclaredButFailed
	check.StderrSummary = stderrSummary(res.Stderr)
	check.RawStderr = res.Stderr
	check.FailureReason, check.Hint = ClassifyFailure(task.Kind, task.Name, task.Backend, res.Stderr, runErr, hw)
	if check.FailureReason == ReasonUnknownError && isDriverCrashExit(res.ExitCode) {
		if task.Backend != "" && task.Backend != "cpu" {
			check.FailureReason = ReasonHardwareFeatureUnsupported
			check.Hint = "FFmpeg crashed inside the hardware driver/runtime (access violation or SIGSEGV); avoid this encoder/backend and use a verified alternative."
		} else {
			check.Hint = "FFmpeg encoder process crashed unexpectedly (access violation or SIGSEGV); rerun with --raw or choose another encoder."
		}
	}
	return check
}

func isDriverCrashExit(exitCode int) bool {
	return exitCode == 3221225477 || exitCode == -1073741819 || exitCode == 139 || exitCode == 134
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

// verifyCheckPlayback determines whether a supported standalone check counts as
// deeply verified ("verified"): hwaccel/filter/decoder checks are verified on
// direct execution; when --verify-play is requested for video/audio/image
// encoders, verified requires a full round-trip mux + ffprobe + ffmpeg decode
// + headless ffplay check using the actual succeeded encoder profile.
func (r *Runner) verifyCheckPlayback(
	ctx context.Context,
	ffmpeg string,
	task probeTask,
	profile encoderProbeProfile,
	hw *model.HardwareData,
	declared declaredCatalog,
	opts Options,
	check *model.PreflightCheck,
) bool {
	if !opts.VerifyPlay {
		check.VerifyStages = []string{"probe"}
		return true
	}
	if task.Kind != "encoder" || (task.MediaType != "video" && task.MediaType != "audio" && task.MediaType != "image") {
		check.VerifyStages = []string{"probe"}
		return true
	}
	ffprobe := resolveSiblingTool(opts.Installation.FFprobe, ffmpeg, "ffprobe")
	ffplay := resolveSiblingTool(opts.Installation.FFplay, ffmpeg, "ffplay")
	if ffplay == "" {
		return false
	}
	tmpDir, err := createProbeTempDir(opts, "omf-preflight-play-*")
	if err != nil {
		return false
	}
	defer cleanupProbeDir(tmpDir)

	outPath := filepath.Join(tmpDir, "verify.mkv")
	args := buildStandaloneVerifyEncodeArgs(task, profile, hw, outPath)
	runner := r.execRunner(opts.Timeout)
	encRes, encErr := runner.Run(ffexec.WithCommandPhase(ctx, "verify_encode"), ffmpeg, args...)
	check.DurationMs += encRes.DurationMs
	if encErr != nil || encRes.ExitCode != 0 {
		return false
	}
	encStep := model.PreflightVerifyStep{
		Tool:        "ffmpeg",
		Phase:       "verify_encode",
		CommandLine: ffexec.FormatCommand(ffmpeg, args),
	}
	encs := []string{task.Name}
	mts := []string{task.MediaType}
	vr := r.verifyFormatOutput(ctx, verifyOutputRequest{
		FFmpeg:            ffmpeg,
		FFprobe:           ffprobe,
		FFplay:            ffplay,
		OutPath:           outPath,
		PrimaryEncoders:   encs,
		PrimaryMediaTypes: mts,
		AllEncoders:       encs,
		AllMediaTypes:     mts,
		Declared:          declared,
		Opts:              opts,
	})
	check.DurationMs += vr.DurationMs
	if !vr.OK || vr.FFprobeMissing || !vr.VerifiedWithFFplay {
		return false
	}
	check.VerifyStages = append([]string{"verify_encode"}, vr.Stages...)
	check.VerifyCommands = append([]model.PreflightVerifyStep{encStep}, vr.Commands...)
	return true
}

func buildStandaloneVerifyEncodeArgs(task probeTask, profile encoderProbeProfile, hw *model.HardwareData, outPath string) []string {
	if task.MediaType == "audio" {
		args := []string{"-hide_banner", "-loglevel", "error", "-y", "-f", "lavfi", "-i", profile.audioLavfiSource(), "-t", defaultProbeAudioDuration}
		args = append(args, profile.audioChannelArgs()...)
		args = append(args, profile.audioBitrateArgs()...)
		args = append(args, profile.ExtraOutputArgs...)
		return append(args, "-c:a", task.Name, "-f", "matroska", outPath)
	}
	frames := "5"
	if task.MediaType == "image" {
		frames = defaultProbeImageFrames
	}
	videoSrc := profile.videoLavfiSource(false)
	switch task.Backend {
	case "vaapi":
		node := firstRenderNode(hw)
		if node == "" {
			node = "/dev/dri/renderD128"
		}
		return []string{
			"-hide_banner", "-loglevel", "error", "-y",
			"-vaapi_device", node,
			"-f", "lavfi", "-i", videoSrc,
			"-frames:v", frames, "-vf", "format=nv12,hwupload",
			"-c:v", task.Name, "-f", "matroska", outPath,
		}
	case "vulkan":
		return []string{
			"-hide_banner", "-loglevel", "error", "-y",
			"-init_hw_device", "vulkan=vk:0", "-filter_hw_device", "vk",
			"-f", "lavfi", "-i", videoSrc,
			"-frames:v", frames, "-vf", "format=nv12,hwupload",
			"-c:v", task.Name, "-f", "matroska", outPath,
		}
	case "d3d12va":
		return []string{
			"-hide_banner", "-loglevel", "error", "-y",
			"-init_hw_device", "d3d12va=d12", "-filter_hw_device", "d12",
			"-f", "lavfi", "-i", videoSrc,
			"-frames:v", frames, "-vf", "format=nv12,hwupload",
			"-c:v", task.Name, "-f", "matroska", outPath,
		}
	default:
		args := []string{"-hide_banner", "-loglevel", "error", "-y", "-f", "lavfi", "-i", videoSrc, "-frames:v", frames}
		if profile.PixelFormat != "" {
			args = append(args, "-pix_fmt", profile.PixelFormat)
		} else if isHardwareEncoder(task.Name) {
			args = append(args, "-pix_fmt", "nv12")
		}
		args = append(args, profile.colorOutputArgs()...)
		args = append(args, profile.videoBitrateArgs()...)
		args = append(args, profile.ExtraOutputArgs...)
		return append(args, "-c:v", task.Name, "-f", "matroska", outPath)
	}
}

func formatInputDecodeFailureHint(streamKind, reason, detail string) string {
	base := fmt.Sprintf("Input %s stream failed decode health check in this FFmpeg build", streamKind)
	if reason != "" {
		base += " (" + reason + ")"
	}
	if detail != "" {
		base += ": " + detail
	}
	return base
}
