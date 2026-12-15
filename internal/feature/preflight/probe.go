package preflight

import (
	"context"
	"fmt"
	"os"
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
	if task.Kind == "encoder" && task.MediaType == "subtitle" {
		return r.probeSubtitleEncoder(ctx, ffmpeg, check, opts, hw)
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
	defer func() { _ = os.RemoveAll(tmpDir) }()

	srtPath := filepath.Join(tmpDir, "sample.srt")
	if err := writeSampleSubtitle(srtPath); err != nil {
		check.Status = model.PreflightStatusSkipped
		check.Hint = "Unable to write sample subtitle file for preflight probe."
		return check
	}

	args := []string{"-hide_banner", "-loglevel", "error", "-y", "-i", srtPath, "-c:s", check.Name, "-f", "null", "-"}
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
	defer func() { _ = os.RemoveAll(tmpDir) }()

	sampleMedia := declared.encoderMediaType(sampleEnc)
	samplePath := filepath.Join(tmpDir, "sample.mkv")
	runner := r.execRunner(opts.Timeout)

	var genArgs, decArgs []string
	switch sampleMedia {
	case "audio":
		genArgs = []string{"-hide_banner", "-loglevel", "error", "-y", "-f", "lavfi", "-i", audioLavfiSource(sampleEnc), "-t", "0.05", "-c:a", sampleEnc, samplePath}
		decArgs = []string{"-hide_banner", "-loglevel", "error", "-c:a", check.Name, "-i", samplePath, "-f", "null", "-"}
	case "subtitle":
		srtPath := filepath.Join(tmpDir, "in.srt")
		if err := writeSampleSubtitle(srtPath); err != nil {
			check.Status = model.PreflightStatusSkipped
			check.Hint = "Unable to write sample subtitle for decoder preflight."
			return check
		}
		genArgs = []string{"-hide_banner", "-loglevel", "error", "-y", "-i", srtPath, "-c:s", sampleEnc, samplePath}
		decArgs = []string{"-hide_banner", "-loglevel", "error", "-c:s", check.Name, "-i", samplePath, "-f", "null", "-"}
	default:
		genArgs = []string{"-hide_banner", "-loglevel", "error", "-y", "-f", "lavfi", "-i", "testsrc2=size=256x256:rate=30", "-frames:v", "2", "-c:v", sampleEnc, samplePath}
		decArgs = []string{"-hide_banner", "-loglevel", "error", "-c:v", check.Name, "-i", samplePath, "-frames:v", "2", "-f", "null", "-"}
	}

	genRes, genErr := runner.Run(ctx, ffmpeg, genArgs...)
	if genErr != nil || genRes.ExitCode != 0 {
		check.Status = model.PreflightStatusSkipped
		check.Hint = fmt.Sprintf("Could not synthesize %s test sample using %s.", check.CodecFamily, sampleEnc)
		return check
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

func buildProbeArgs(task probeTask, hw *model.HardwareData) []string {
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
		if task.MediaType == "image" {
			return []string{
				"-hide_banner", "-loglevel", "error",
				"-f", "lavfi", "-i", "testsrc2=size=256x256:rate=30",
				"-frames:v", "1",
				"-c:v", task.Name,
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
				"-frames:v", "2", "-vf", "format=nv12,hwupload",
				"-c:v", task.Name, "-f", "null", "-",
			}
		case "vulkan":
			return []string{
				"-hide_banner", "-loglevel", "error",
				"-init_hw_device", "vulkan=vk:0", "-filter_hw_device", "vk",
				"-f", "lavfi", "-i", "testsrc2=size=256x256:rate=30",
				"-frames:v", "2", "-vf", "format=nv12,hwupload",
				"-c:v", task.Name, "-f", "null", "-",
			}
		case "d3d12va":
			return []string{
				"-hide_banner", "-loglevel", "error",
				"-init_hw_device", "d3d12va=d12", "-filter_hw_device", "d12",
				"-f", "lavfi", "-i", "testsrc2=size=256x256:rate=30",
				"-frames:v", "2", "-vf", "format=nv12,hwupload",
				"-c:v", task.Name, "-f", "null", "-",
			}
		default:
			args := []string{
				"-hide_banner", "-loglevel", "error",
				"-f", "lavfi", "-i", "testsrc2=size=256x256:rate=30",
				"-frames:v", "2",
			}
			if isHardwareEncoder(task.Name) {
				args = append(args, "-pix_fmt", "nv12")
			}
			return append(args, "-c:v", task.Name, "-f", "null", "-")
		}

	case "filter":
		if task.MediaType == "audio" {
			return []string{
				"-hide_banner", "-loglevel", "error",
				"-f", "lavfi", "-i", "anullsrc=r=48000:cl=stereo",
				"-t", "0.05", "-af", task.Name, "-f", "null", "-",
			}
		}
		switch task.Backend {
		case "cuda":
			return []string{
				"-hide_banner", "-loglevel", "error",
				"-init_hw_device", "cuda=cu:0", "-filter_hw_device", "cu",
				"-f", "lavfi", "-i", "testsrc2=size=256x256:rate=30",
				"-frames:v", "2", "-vf", "format=nv12,hwupload_cuda," + task.Name + ",hwdownload,format=nv12",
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
				"-frames:v", "2", "-vf", "format=nv12,hwupload," + task.Name + ",hwdownload,format=nv12",
				"-f", "null", "-",
			}
		case "qsv":
			return []string{
				"-hide_banner", "-loglevel", "error",
				"-init_hw_device", "qsv=qs", "-filter_hw_device", "qs",
				"-f", "lavfi", "-i", "testsrc2=size=256x256:rate=30",
				"-frames:v", "2", "-vf", "format=nv12,hwupload=extra_hw_frames=16," + task.Name + ",hwdownload,format=nv12",
				"-f", "null", "-",
			}
		case "vulkan":
			return []string{
				"-hide_banner", "-loglevel", "error",
				"-init_hw_device", "vulkan=vk:0", "-filter_hw_device", "vk",
				"-f", "lavfi", "-i", "testsrc2=size=256x256:rate=30",
				"-frames:v", "2", "-vf", "format=nv12,hwupload," + task.Name + ",hwdownload,format=nv12",
				"-f", "null", "-",
			}
		default:
			return []string{
				"-hide_banner", "-loglevel", "error",
				"-f", "lavfi", "-i", "testsrc2=size=256x256:rate=30",
				"-frames:v", "2", "-vf", task.Name, "-f", "null", "-",
			}
		}
	}
	return []string{"-hide_banner", "-version"}
}

func writeSampleSubtitle(path string) error {
	return os.WriteFile(path, []byte("1\n00:00:00,000 --> 00:00:01,000\npreflight\n"), 0o600)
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
