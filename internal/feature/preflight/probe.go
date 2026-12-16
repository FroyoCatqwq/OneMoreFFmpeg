package preflight

import (
	"context"
	"fmt"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"golang.org/x/sync/errgroup"

	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/core/model"
	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/infra/ffexec"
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
		check.Verified = r.verifyCheckPlayback(ctx, ffmpeg, task, opts, &check)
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
				check.Verified = r.verifyCheckPlayback(ctx, ffmpeg, task, opts, &check)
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

func (r *Runner) probeSubtitleEncoder(
	ctx context.Context,
	ffmpeg string,
	check model.PreflightCheck,
	opts Options,
	hw *model.HardwareData,
) model.PreflightCheck {
	tmpDir, err := createProbeTempDir(opts, "omf-preflight-sub-*")
	if err != nil {
		check.Status = model.PreflightStatusSkipped
		check.Hint = "Unable to create temporary directory for subtitle encoder probe."
		return check
	}
	defer cleanupProbeDir(tmpDir)

	profile := knownEncoderProfile(check.Name, "subtitle")
	runner := r.execRunner(opts.Timeout)

	runSub := func(bitmap bool) (ffexec.Result, []string, error) {
		var inPath string
		if bitmap {
			inPath = filepath.Join(tmpDir, "sample.sup")
			if wErr := writeSampleBitmapSubtitle(inPath); wErr != nil {
				return ffexec.Result{}, nil, wErr
			}
		} else {
			inPath = filepath.Join(tmpDir, "sample.srt")
			if wErr := writeSampleSubtitle(inPath); wErr != nil {
				return ffexec.Result{}, nil, wErr
			}
		}
		args := []string{"-hide_banner", "-loglevel", "error", "-y", "-i", inPath, "-c:s", check.Name, "-f", "null", "-"}
		res, runErr := runner.Run(ffexec.WithCommandPhase(ctx, "probe"), ffmpeg, args...)
		return res, args, runErr
	}

	res, args, runErr := runSub(profile.BitmapSubtitle)
	if args == nil {
		check.Status = model.PreflightStatusSkipped
		check.Hint = "Unable to write sample subtitle file for preflight probe."
		return check
	}
	check.CommandLine = ffexec.FormatCommand(ffmpeg, args)
	check.DurationMs = res.DurationMs
	check.ExitCode = res.ExitCode
	if runErr == nil && res.ExitCode == 0 {
		check.Status = model.PreflightStatusSupported
		check.Verified = true
		if profile.Note != "" {
			check.Hint = profile.Note
		}
		return check
	}

	// xsub strictly requires a <=4-color bitmap subtitle stream (e.g. dvdsub),
	// whereas PGS (.sup) exposes a 256-color palette. Convert sample.sup ->
	// dvdsub .mkv and re-probe when needed.
	if profile.BitmapSubtitle && strings.EqualFold(check.Name, "xsub") {
		supPath := filepath.Join(tmpDir, "sample.sup")
		mkvPath := filepath.Join(tmpDir, "sample-dvdsub.mkv")
		if genRes, genErr := runner.Run(ffexec.WithCommandPhase(ctx, "synthesize"), ffmpeg, "-hide_banner", "-loglevel", "error", "-y", "-fix_sub_duration", "-i", supPath, "-c:s", "dvdsub", mkvPath); genErr == nil && genRes.ExitCode == 0 {
			xArgs := []string{"-hide_banner", "-loglevel", "error", "-y", "-i", mkvPath, "-c:s", check.Name, "-f", "null", "-"}
			if xRes, xErr := runner.Run(ffexec.WithCommandPhase(ctx, "retry"), ffmpeg, xArgs...); xErr == nil && xRes.ExitCode == 0 {
				check.Status = model.PreflightStatusSupported
				check.Verified = true
				check.CommandLine = ffexec.FormatCommand(ffmpeg, xArgs)
				check.DurationMs += xRes.DurationMs
				check.ExitCode = xRes.ExitCode
				check.Hint = "requires <=4-color bitmap subtitle input stream (e.g. dvdsub)"
				return check
			}
		}
	}

	// Dynamic retry with bitmap PGS .sup sample if a text-subtitle probe fails
	// because this subtitle encoder expects bitmap input.
	if !profile.BitmapSubtitle && strings.Contains(strings.ToLower(res.Stderr), "bitmap to bitmap") {
		retryRes, retryArgs, retryErr := runSub(true)
		if retryArgs != nil && retryErr == nil && retryRes.ExitCode == 0 {
			check.Status = model.PreflightStatusSupported
			check.Verified = true
			check.CommandLine = ffexec.FormatCommand(ffmpeg, retryArgs)
			check.DurationMs += retryRes.DurationMs
			check.ExitCode = retryRes.ExitCode
			check.Hint = "requires bitmap subtitle input stream (cannot encode directly from text subtitles)"
			return check
		}
	}

	check.Status = model.PreflightStatusDeclaredButFailed
	check.StderrSummary = stderrSummary(res.Stderr)
	check.RawStderr = res.Stderr
	check.FailureReason, check.Hint = ClassifyFailure("encoder", check.Name, check.Backend, res.Stderr, runErr, hw)
	return check
}

func (r *Runner) probeDecoder(
	ctx context.Context,
	ffmpeg string,
	check model.PreflightCheck,
	declared declaredCatalog,
	opts Options,
	hw *model.HardwareData,
) model.PreflightCheck {
	sampleEnc := declared.findPreferredEncoderForCodec(check.CodecFamily)
	if sampleEnc == "" {
		check.Status = model.PreflightStatusSkipped
		check.Hint = fmt.Sprintf("No matching declared encoder available to synthesize test bitstream for decoder %q.", check.Name)
		return check
	}
	tmpDir, err := createProbeTempDir(opts, "omf-preflight-dec-*")
	if err != nil {
		check.Status = model.PreflightStatusSkipped
		check.Hint = "Unable to create temporary directory for decoder preflight sample."
		return check
	}
	defer cleanupProbeDir(tmpDir)

	sampleMedia := declared.encoderMediaType(sampleEnc)
	sampleProf := knownEncoderProfile(sampleEnc, sampleMedia)
	samplePath := filepath.Join(tmpDir, "sample.mkv")
	runner := r.execRunner(opts.Timeout)
	useNoise := declared.hasFilter("noise")

	var genArgs, decArgs []string
	switch sampleMedia {
	case "audio":
		genArgs = []string{"-hide_banner", "-loglevel", "error", "-y", "-f", "lavfi", "-i", sampleProf.audioLavfiSource(), "-t", defaultProbeAudioDuration}
		genArgs = append(genArgs, sampleProf.audioChannelArgs()...)
		genArgs = append(genArgs, sampleProf.audioBitrateArgs()...)
		genArgs = append(genArgs, sampleProf.ExtraOutputArgs...)
		genArgs = append(genArgs, "-c:a", sampleEnc, samplePath)
		decArgs = []string{"-hide_banner", "-loglevel", "error", "-c:a", check.Name, "-i", samplePath, "-f", "null", "-"}
	case "subtitle":
		subPath := filepath.Join(tmpDir, "in.srt")
		var wErr error
		if sampleProf.BitmapSubtitle {
			subPath = filepath.Join(tmpDir, "in.sup")
			wErr = writeSampleBitmapSubtitle(subPath)
		} else {
			wErr = writeSampleSubtitle(subPath)
		}
		if wErr != nil {
			check.Status = model.PreflightStatusSkipped
			check.Hint = "Unable to write sample subtitle for decoder preflight."
			return check
		}
		genArgs = []string{"-hide_banner", "-loglevel", "error", "-y", "-i", subPath, "-c:s", sampleEnc, samplePath}
		decArgs = []string{"-hide_banner", "-loglevel", "error", "-c:s", check.Name, "-i", samplePath, "-f", "null", "-"}
	default:
		genArgs = []string{"-hide_banner", "-loglevel", "error", "-y", "-f", "lavfi", "-i", sampleProf.videoLavfiSource(useNoise), "-frames:v", defaultProbeVideoFrames}
		if sampleProf.PixelFormat != "" {
			genArgs = append(genArgs, "-pix_fmt", sampleProf.PixelFormat)
		}
		genArgs = append(genArgs, sampleProf.colorOutputArgs()...)
		genArgs = append(genArgs, sampleProf.videoBitrateArgs()...)
		genArgs = append(genArgs, sampleProf.ExtraOutputArgs...)
		genArgs = append(genArgs, "-c:v", sampleEnc, samplePath)
		decArgs = []string{"-hide_banner", "-loglevel", "error", "-c:v", check.Name, "-i", samplePath, "-frames:v", defaultProbeVideoFrames, "-f", "null", "-"}
	}

	genRes, genErr := runner.Run(ffexec.WithCommandPhase(ctx, "synthesize"), ffmpeg, genArgs...)
	if genErr != nil || genRes.ExitCode != 0 {
		check.Status = model.PreflightStatusSkipped
		check.Hint = fmt.Sprintf("Could not synthesize %s test sample using %s.", check.CodecFamily, sampleEnc)
		return check
	}

	res, runErr := runner.Run(ffexec.WithCommandPhase(ctx, "decode"), ffmpeg, decArgs...)
	check.CommandLine = ffexec.FormatCommand(ffmpeg, decArgs)
	check.DurationMs = res.DurationMs
	check.ExitCode = res.ExitCode
	if runErr == nil && res.ExitCode == 0 && !hasSevereDecodeError(res.Stderr) {
		check.Status = model.PreflightStatusSupported
		check.Verified = true
		return check
	}
	check.Status = model.PreflightStatusDeclaredButFailed
	check.StderrSummary = stderrSummary(res.Stderr)
	check.RawStderr = res.Stderr
	check.FailureReason, check.Hint = ClassifyFailure("decoder", check.Name, check.Backend, res.Stderr, runErr, hw)
	return check
}

func buildProbeArgs(task probeTask, hw *model.HardwareData, profile encoderProbeProfile, useNoise bool, staged *stagedInput) []string {
	switch task.Kind {
	case "hwaccel":
		devSpec := task.Name
		if task.Name == "vaapi" {
			if node := firstRenderNode(hw); node != "" {
				devSpec = "vaapi=va:" + node
			}
		}
		return []string{
			"-hide_banner", "-loglevel", "error",
			"-init_hw_device", devSpec,
			"-f", "lavfi", "-i", profile.videoLavfiSource(useNoise),
			"-frames:v", "1", "-f", "null", "-",
		}

	case "encoder":
		if task.MediaType == "audio" {
			var args []string
			if staged != nil && staged.HasAudio {
				args = []string{
					"-hide_banner", "-loglevel", "error",
					"-i", staged.StagedPath,
					"-map", "0:a:0",
					"-t", defaultProbeAudioDuration,
				}
			} else {
				args = []string{
					"-hide_banner", "-loglevel", "error",
					"-f", "lavfi", "-i", profile.audioLavfiSource(),
					"-t", defaultProbeAudioDuration,
				}
			}
			args = append(args, profile.audioChannelArgs()...)
			args = append(args, profile.audioBitrateArgs()...)
			args = append(args, profile.ExtraOutputArgs...)
			return append(args, "-c:a", task.Name, "-f", "null", "-")
		}
		if task.MediaType == "image" {
			var args []string
			if staged != nil && staged.HasAttachedPic && staged.PicStreamIdx >= 0 {
				args = []string{
					"-hide_banner", "-loglevel", "error",
					"-i", staged.StagedPath,
					"-map", fmt.Sprintf("0:%d", staged.PicStreamIdx),
				}
			} else if staged != nil && staged.HasVideo {
				args = []string{
					"-hide_banner", "-loglevel", "error",
					"-i", staged.StagedPath,
					"-map", "0:v:0",
					"-frames:v", defaultProbeImageFrames,
				}
			} else {
				args = []string{
					"-hide_banner", "-loglevel", "error",
					"-f", "lavfi", "-i", profile.videoLavfiSource(useNoise),
					"-frames:v", defaultProbeImageFrames,
				}
			}
			if profile.PixelFormat != "" {
				args = append(args, "-pix_fmt", profile.PixelFormat)
			}
			args = append(args, profile.colorOutputArgs()...)
			args = append(args, profile.videoBitrateArgs()...)
			args = append(args, profile.ExtraOutputArgs...)
			return append(args, "-c:v", task.Name, "-f", "null", "-")
		}
		videoSrc := profile.videoLavfiSource(useNoise)
		switch task.Backend {
		case "vaapi":
			node := firstRenderNode(hw)
			if node == "" {
				node = "/dev/dri/renderD128"
			}
			return []string{
				"-hide_banner", "-loglevel", "error",
				"-vaapi_device", node,
				"-f", "lavfi", "-i", videoSrc,
				"-frames:v", defaultProbeVideoFrames, "-vf", "format=nv12,hwupload",
				"-c:v", task.Name, "-f", "null", "-",
			}
		case "vulkan":
			return []string{
				"-hide_banner", "-loglevel", "error",
				"-init_hw_device", "vulkan=vk:0", "-filter_hw_device", "vk",
				"-f", "lavfi", "-i", videoSrc,
				"-frames:v", defaultProbeVideoFrames, "-vf", "format=nv12,hwupload",
				"-c:v", task.Name, "-f", "null", "-",
			}
		case "d3d12va":
			return []string{
				"-hide_banner", "-loglevel", "error",
				"-init_hw_device", "d3d12va=d12", "-filter_hw_device", "d12",
				"-f", "lavfi", "-i", videoSrc,
				"-frames:v", defaultProbeVideoFrames, "-vf", "format=nv12,hwupload",
				"-c:v", task.Name, "-f", "null", "-",
			}
		default:
			var args []string
			if staged != nil && staged.HasVideo && profile.VideoSize == "" && profile.VideoRate == "" {
				args = []string{
					"-hide_banner", "-loglevel", "error",
					"-i", staged.StagedPath,
					"-map", "0:v:0",
					"-frames:v", defaultProbeVideoFrames,
				}
			} else {
				args = []string{
					"-hide_banner", "-loglevel", "error",
					"-f", "lavfi", "-i", videoSrc,
					"-frames:v", defaultProbeVideoFrames,
				}
			}
			if profile.PixelFormat != "" {
				args = append(args, "-pix_fmt", profile.PixelFormat)
			} else if isHardwareEncoder(task.Name) {
				args = append(args, "-pix_fmt", "nv12")
			}
			args = append(args, profile.colorOutputArgs()...)
			args = append(args, profile.videoBitrateArgs()...)
			args = append(args, profile.ExtraOutputArgs...)
			return append(args, "-c:v", task.Name, "-f", "null", "-")
		}

	case "filter":
		if task.MediaType == "audio" {
			return []string{
				"-hide_banner", "-loglevel", "error",
				"-f", "lavfi", "-i", profile.audioLavfiSource(),
				"-t", defaultProbeAudioDuration, "-ac", "2", "-af", task.Name, "-f", "null", "-",
			}
		}
		videoSrc := profile.videoLavfiSource(useNoise)
		switch task.Backend {
		case "cuda":
			return []string{
				"-hide_banner", "-loglevel", "error",
				"-init_hw_device", "cuda=cu:0", "-filter_hw_device", "cu",
				"-f", "lavfi", "-i", videoSrc,
				"-frames:v", defaultProbeVideoFrames, "-vf", "format=nv12,hwupload_cuda," + task.Name + ",hwdownload,format=nv12",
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
				"-f", "lavfi", "-i", videoSrc,
				"-frames:v", defaultProbeVideoFrames, "-vf", "format=nv12,hwupload," + task.Name + ",hwdownload,format=nv12",
				"-f", "null", "-",
			}
		case "qsv":
			return []string{
				"-hide_banner", "-loglevel", "error",
				"-init_hw_device", "qsv=qs", "-filter_hw_device", "qs",
				"-f", "lavfi", "-i", videoSrc,
				"-frames:v", defaultProbeVideoFrames, "-vf", "format=nv12,hwupload=extra_hw_frames=16," + task.Name + ",hwdownload,format=nv12",
				"-f", "null", "-",
			}
		case "vulkan":
			return []string{
				"-hide_banner", "-loglevel", "error",
				"-init_hw_device", "vulkan=vk:0", "-filter_hw_device", "vk",
				"-f", "lavfi", "-i", videoSrc,
				"-frames:v", defaultProbeVideoFrames, "-vf", "format=nv12,hwupload," + task.Name + ",hwdownload,format=nv12",
				"-f", "null", "-",
			}
		default:
			return []string{
				"-hide_banner", "-loglevel", "error",
				"-f", "lavfi", "-i", videoSrc,
				"-frames:v", defaultProbeVideoFrames, "-vf", task.Name, "-f", "null", "-",
			}
		}
	}
	return []string{"-hide_banner", "-version"}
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
// direct execution; when --verify-play is requested for video/audio encoders,
// verified requires ffplay to be available alongside ffmpeg.
func (r *Runner) verifyCheckPlayback(ctx context.Context, ffmpeg string, task probeTask, opts Options, check *model.PreflightCheck) bool {
	if !opts.VerifyPlay {
		return true
	}
	if task.Kind != "encoder" || (task.MediaType != "video" && task.MediaType != "audio") {
		return true
	}
	ffplay := resolveSiblingTool(opts.Installation.FFplay, ffmpeg, "ffplay")
	if ffplay == "" {
		return false
	}
	// Quick round-trip mux into matroska + headless ffplay check for standalone
	// encoder probes when --verify-play is explicitly requested.
	tmpDir, err := createProbeTempDir(opts, "omf-preflight-play-*")
	if err != nil {
		return false
	}
	defer cleanupProbeDir(tmpDir)

	outPath := filepath.Join(tmpDir, "verify.mkv")
	profile := knownEncoderProfile(task.Name, task.MediaType)
	args := []string{"-hide_banner", "-loglevel", "error", "-y"}
	if task.MediaType == "audio" {
		args = append(args, "-f", "lavfi", "-i", profile.audioLavfiSource(), "-t", defaultProbeAudioDuration)
		args = append(args, profile.audioChannelArgs()...)
		args = append(args, profile.audioBitrateArgs()...)
		args = append(args, profile.ExtraOutputArgs...)
		args = append(args, "-c:a", task.Name, "-f", "matroska", outPath)
	} else {
		args = append(args, "-f", "lavfi", "-i", profile.videoLavfiSource(false), "-frames:v", "5")
		if profile.PixelFormat != "" {
			args = append(args, "-pix_fmt", profile.PixelFormat)
		} else if isHardwareEncoder(task.Name) {
			args = append(args, "-pix_fmt", "nv12")
		}
		args = append(args, profile.colorOutputArgs()...)
		args = append(args, profile.videoBitrateArgs()...)
		args = append(args, profile.ExtraOutputArgs...)
		args = append(args, "-c:v", task.Name, "-f", "matroska", outPath)
	}
	runner := r.execRunner(opts.Timeout)
	encRes, encErr := runner.Run(ffexec.WithCommandPhase(ctx, "verify_encode"), ffmpeg, args...)
	check.DurationMs += encRes.DurationMs
	if encErr != nil || encRes.ExitCode != 0 {
		return false
	}
	playArgs := []string{"-hide_banner", "-v", "error"}
	if task.MediaType == "audio" {
		playArgs = append(playArgs, "-nodisp")
	}
	playArgs = append(playArgs, "-autoexit", "-nostats", "-t", "0.3", outPath)
	playRunner := runner
	playRunner.Env = append(append([]string(nil), runner.Env...), "SDL_VIDEODRIVER=dummy", "SDL_AUDIODRIVER=dummy")
	playRes, playErr := playRunner.Run(ffexec.WithCommandPhase(ctx, "ffplay"), ffplay, playArgs...)
	check.DurationMs += playRes.DurationMs
	return playErr == nil && playRes.ExitCode == 0 && !hasSeverePlaybackError(playRes.Stderr)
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
