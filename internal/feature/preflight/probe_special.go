package preflight

import (
	"context"
	"fmt"
	"path/filepath"
	"strings"

	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/core/model"
	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/infra/ffexec"
)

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
