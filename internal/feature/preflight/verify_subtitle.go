package preflight

import (
	"context"
	"fmt"
	"path/filepath"

	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/core/model"
	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/infra/ffexec"
)

func (r *Runner) verifySoftSubtitleStream(
	ctx context.Context,
	runner ffexec.Runner,
	ffmpeg, outPath, subCodec string,
	declared declaredCatalog,
) verifyResult {
	if isBitmapSubtitleCodec(subCodec) {
		// Verify bitmap subtitle (HDMV PGS / DVD dvdsub / DVB dvbsub / XSUB)
		// actually decodes and overlays visible pixels onto a black canvas.
		if !declared.hasFilter("overlay") {
			return verifyResult{OK: true}
		}
		vf := "[0:v][1:s:0]overlay=eof_action=pass"
		if declared.hasFilter("blackdetect") {
			vf += ",blackdetect=d=0.4:pix_th=0.05"
		}
		args := []string{
			"-hide_banner", "-v", "info", "-xerror",
			"-f", "lavfi", "-i", "color=c=black:s=256x256:r=10:d=0.5",
			"-i", outPath,
			"-filter_complex", vf,
			"-frames:v", "5", "-f", "null", "-",
		}
		res, err := runner.Run(ffexec.WithCommandPhase(ctx, "subtitle_soft"), ffmpeg, args...)
		if err != nil || res.ExitCode != 0 {
			return verifyResult{
				OK:          false,
				Stage:       "subtitle_soft",
				Reason:      ReasonFormatIncompatible,
				Hint:        fmt.Sprintf("Bitmap subtitle stream (%s) failed decode/overlay display verification.", subCodec),
				CommandLine: ffexec.FormatCommand(ffmpeg, args),
				Stderr:      res.Stderr,
				DurationMs:  res.DurationMs,
			}
		}
		if hasAllBlackDuration(res.Stderr, 0.4) {
			return verifyResult{
				OK:          false,
				Stage:       "subtitle_soft",
				Reason:      ReasonFormatIncompatible,
				Hint:        fmt.Sprintf("Bitmap subtitle stream (%s) decoded with no visible pixels on overlay canvas.", subCodec),
				CommandLine: ffexec.FormatCommand(ffmpeg, args),
				Stderr:      res.Stderr,
				DurationMs:  res.DurationMs,
			}
		}
		return verifyResult{
			OK:         true,
			DurationMs: res.DurationMs,
			Commands:   []model.PreflightVerifyStep{{Tool: "ffmpeg", Phase: "subtitle_soft", CommandLine: ffexec.FormatCommand(ffmpeg, args)}},
		}
	}

	// Text subtitle stream: extract as SRT and confirm via go-astisub that
	// displayable cue text survived container muxing.
	args := []string{
		"-hide_banner", "-v", "error", "-xerror",
		"-i", outPath, "-map", "0:s:0", "-f", "srt", "-",
	}
	res, err := runner.Run(ffexec.WithCommandPhase(ctx, "subtitle_soft"), ffmpeg, args...)
	if err != nil || res.ExitCode != 0 {
		return verifyResult{
			OK:          false,
			Stage:       "subtitle_soft",
			Reason:      ReasonFormatIncompatible,
			Hint:        "Soft subtitle stream was muxed, but FFmpeg failed to decode/extract displayable cues from it.",
			CommandLine: ffexec.FormatCommand(ffmpeg, args),
			Stderr:      res.Stderr,
			DurationMs:  res.DurationMs,
		}
	}
	if _, parseErr := validateExtractedTextSubtitle(res.Stdout); parseErr != nil {
		return verifyResult{
			OK:          false,
			Stage:       "subtitle_soft",
			Reason:      ReasonFormatIncompatible,
			Hint:        "Soft subtitle stream decoded without displayable cues: " + parseErr.Error(),
			CommandLine: ffexec.FormatCommand(ffmpeg, args),
			Stderr:      res.Stderr,
			DurationMs:  res.DurationMs,
		}
	}
	return verifyResult{
		OK:         true,
		DurationMs: res.DurationMs,
		Commands:   []model.PreflightVerifyStep{{Tool: "ffmpeg", Phase: "subtitle_soft", CommandLine: ffexec.FormatCommand(ffmpeg, args)}},
	}
}

type subtitleBurnInRequest struct {
	FFmpeg   string
	TmpDir   string
	Tag      string
	VideoEnc string
	Spec     resolvedFormat
	Profile  encoderProbeProfile
	Sub      syntheticSubtitle
	Declared declaredCatalog
	Opts     Options
}

// verifySubtitleBurnIn renders a synthetic text (SRT/ASS/VTT via libass) or
// bitmap (HDMV PGS / DVD dvdsub / DVB dvbsub via overlay) subtitle onto video
// frames and proves via PSNR against a clean reference that subtitle pixels
// genuinely appeared on the output picture.
func (r *Runner) verifySubtitleBurnIn(ctx context.Context, req subtitleBurnInRequest) verifyResult {
	ffmpeg, tmpDir, tag, videoEnc := req.FFmpeg, req.TmpDir, req.Tag, req.VideoEnc
	spec, profile, sub, declared, opts := req.Spec, req.Profile, req.Sub, req.Declared, req.Opts
	var totalMs int64
	runner := r.execRunner(opts.Timeout)

	ext := spec.FileExt
	if ext == "" {
		ext = ".out"
	}
	cleanPath := filepath.Join(tmpDir, fmt.Sprintf("burn-clean-%s%s", tag, ext))
	burnedPath := filepath.Join(tmpDir, fmt.Sprintf("burn-sub-%s%s", tag, ext))
	defer removeProbeFile(cleanPath)
	defer removeProbeFile(burnedPath)

	// Use deterministic YUY2 testsrc2 (no random noise) for A/B PSNR comparison
	// so any pixel difference between clean and burned is strictly from subtitles.
	detSrc := profile.videoLavfiSource(false)
	const burnFrames = "5"

	buildEncodeArgs := func(out string, withSub bool) ([]string, string) {
		args := []string{"-hide_banner", "-loglevel", "error", "-y", "-f", "lavfi", "-i", detSrc}
		if withSub {
			if sub.IsBitmap {
				if !declared.hasFilter("overlay") {
					return nil, "FFmpeg build lacks the 'overlay' filter required to burn in bitmap subtitles (PGS/DVD/DVB)."
				}
				args = append(args, "-i", sub.Path, "-filter_complex", "[0:v][1:s:0]overlay=eof_action=pass[v]", "-map", "[v]")
			} else {
				filterName := "subtitles"
				if sub.Format == "ass" && declared.hasFilter("ass") {
					filterName = "ass"
				}
				if !declared.hasFilter(filterName) {
					return nil, fmt.Sprintf("FFmpeg build lacks the %q filter (libass) required to burn in text subtitles.", filterName)
				}
				args = append(args, "-vf", fmt.Sprintf("%s='%s'", filterName, escapeFFmpegFilterPath(sub.Path)))
			}
		}
		args = append(args, "-frames:v", burnFrames)
		if profile.PixelFormat != "" {
			args = append(args, "-pix_fmt", profile.PixelFormat)
		} else if isHardwareEncoder(videoEnc) {
			args = append(args, "-pix_fmt", "nv12")
		}
		args = append(args, profile.colorOutputArgs()...)
		args = append(args, profile.videoBitrateArgs()...)
		args = append(args, profile.ExtraOutputArgs...)
		args = append(args, "-c:v", videoEnc, "-f", spec.MuxerName, out)
		return args, ""
	}

	cleanArgs, errMsg := buildEncodeArgs(cleanPath, false)
	if errMsg != "" {
		return verifyResult{OK: false, Stage: "subtitle_burn", Reason: ReasonFilterInitFailed, Hint: errMsg}
	}
	cleanRes, cleanErr := runner.Run(ffexec.WithCommandPhase(ctx, "subtitle_burn"), ffmpeg, cleanArgs...)
	totalMs += cleanRes.DurationMs
	if cleanErr != nil || cleanRes.ExitCode != 0 {
		return verifyResult{
			OK:          false,
			Stage:       "subtitle_burn",
			Reason:      ReasonFormatIncompatible,
			Hint:        "Failed to encode clean reference clip for subtitle burn-in verification.",
			CommandLine: ffexec.FormatCommand(ffmpeg, cleanArgs),
			Stderr:      cleanRes.Stderr,
			DurationMs:  totalMs,
		}
	}

	burnArgs, errMsg := buildEncodeArgs(burnedPath, true)
	if errMsg != "" {
		return verifyResult{OK: false, Stage: "subtitle_burn", Reason: ReasonFilterInitFailed, Hint: errMsg, DurationMs: totalMs}
	}
	burnRes, burnErr := runner.Run(ffexec.WithCommandPhase(ctx, "subtitle_burn"), ffmpeg, burnArgs...)
	totalMs += burnRes.DurationMs
	if burnErr != nil || burnRes.ExitCode != 0 {
		return verifyResult{
			OK:          false,
			Stage:       "subtitle_burn",
			Reason:      ReasonFormatIncompatible,
			Hint:        fmt.Sprintf("Subtitle burn-in (%s) failed during encoding (check libass/fontconfig or bitmap overlay support).", sub.Format),
			CommandLine: ffexec.FormatCommand(ffmpeg, burnArgs),
			Stderr:      burnRes.Stderr,
			DurationMs:  totalMs,
		}
	}

	burnCmds := []model.PreflightVerifyStep{
		{Tool: "ffmpeg", Phase: "subtitle_burn", CommandLine: ffexec.FormatCommand(ffmpeg, burnArgs)},
	}
	if declared.hasFilter("psnr") {
		psnrArgs := []string{"-hide_banner", "-v", "info", "-i", burnedPath, "-i", cleanPath, "-lavfi", "psnr", "-f", "null", "-"}
		psnrRes, psnrErr := runner.Run(ffexec.WithCommandPhase(ctx, "subtitle_burn"), ffmpeg, psnrArgs...)
		totalMs += psnrRes.DurationMs
		if psnrErr != nil || psnrRes.ExitCode != 0 {
			return verifyResult{
				OK:          false,
				Stage:       "subtitle_burn",
				Reason:      ReasonFormatIncompatible,
				Hint:        "Burned-in subtitle output could not be decoded for visual verification.",
				CommandLine: ffexec.FormatCommand(ffmpeg, psnrArgs),
				Stderr:      psnrRes.Stderr,
				DurationMs:  totalMs,
			}
		}
		if isPSNRIdentical(psnrRes.Stderr) {
			return verifyResult{
				OK:          false,
				Stage:       "subtitle_burn",
				Reason:      ReasonFormatIncompatible,
				Hint:        fmt.Sprintf("Subtitle burn-in (%s) produced pixel-identical frames to the clean reference (subtitle did not visibly render; check fonts/libass or overlay timing).", sub.Format),
				CommandLine: ffexec.FormatCommand(ffmpeg, psnrArgs),
				Stderr:      psnrRes.Stderr,
				DurationMs:  totalMs,
			}
		}
		burnCmds = append(burnCmds, model.PreflightVerifyStep{Tool: "ffmpeg", Phase: "subtitle_burn_psnr", CommandLine: ffexec.FormatCommand(ffmpeg, psnrArgs)})
	}

	return verifyResult{OK: true, DurationMs: totalMs, Stages: []string{"subtitle_burn"}, Commands: burnCmds}
}
