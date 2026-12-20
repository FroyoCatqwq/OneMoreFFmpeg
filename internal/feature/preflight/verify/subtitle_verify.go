package verify

import (
	"context"
	"fmt"
	"os"
	"path/filepath"

	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/core/model"
	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/infra/ffexec"
)

// VerifySoftSubtitleStream confirms that a soft-muxed bitmap or text subtitle
// stream decodes and yields visible pixels or displayable cues.
func VerifySoftSubtitleStream(
	ctx context.Context,
	runner ffexec.Runner,
	ffmpeg, outPath, subCodec string,
	catalog Catalog,
) Result {
	hasFilter := func(name string) bool {
		return catalog != nil && catalog.HasFilter(name)
	}
	if IsBitmapSubtitleCodec(subCodec) {
		if !hasFilter("overlay") {
			return Result{OK: true}
		}
		vf := "[0:v][1:s:0]overlay=eof_action=pass"
		if hasFilter("blackdetect") {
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
			return Result{
				OK:          false,
				Stage:       "subtitle_soft",
				Reason:      reasonFormatIncompatible,
				Hint:        fmt.Sprintf("Bitmap subtitle stream (%s) failed decode/overlay display verification.", subCodec),
				CommandLine: ffexec.FormatCommand(ffmpeg, args),
				Stderr:      res.Stderr,
				DurationMs:  res.DurationMs,
			}
		}
		if HasAllBlackDuration(res.Stderr, 0.4) {
			return Result{
				OK:          false,
				Stage:       "subtitle_soft",
				Reason:      reasonFormatIncompatible,
				Hint:        fmt.Sprintf("Bitmap subtitle stream (%s) decoded with no visible pixels on overlay canvas.", subCodec),
				CommandLine: ffexec.FormatCommand(ffmpeg, args),
				Stderr:      res.Stderr,
				DurationMs:  res.DurationMs,
			}
		}
		return Result{
			OK:         true,
			DurationMs: res.DurationMs,
			Commands:   []model.PreflightVerifyStep{{Tool: "ffmpeg", Phase: "subtitle_soft", CommandLine: ffexec.FormatCommand(ffmpeg, args)}},
		}
	}

	args := []string{
		"-hide_banner", "-v", "error", "-xerror",
		"-i", outPath, "-map", "0:s:0", "-f", "srt", "-",
	}
	res, err := runner.Run(ffexec.WithCommandPhase(ctx, "subtitle_soft"), ffmpeg, args...)
	if err != nil || res.ExitCode != 0 {
		return Result{
			OK:          false,
			Stage:       "subtitle_soft",
			Reason:      reasonFormatIncompatible,
			Hint:        "Soft subtitle stream was muxed, but FFmpeg failed to decode/extract displayable cues from it.",
			CommandLine: ffexec.FormatCommand(ffmpeg, args),
			Stderr:      res.Stderr,
			DurationMs:  res.DurationMs,
		}
	}
	if _, parseErr := ValidateExtractedTextSubtitle(res.Stdout); parseErr != nil {
		return Result{
			OK:          false,
			Stage:       "subtitle_soft",
			Reason:      reasonFormatIncompatible,
			Hint:        "Soft subtitle stream decoded without displayable cues: " + parseErr.Error(),
			CommandLine: ffexec.FormatCommand(ffmpeg, args),
			Stderr:      res.Stderr,
			DurationMs:  res.DurationMs,
		}
	}
	return Result{
		OK:         true,
		DurationMs: res.DurationMs,
		Commands:   []model.PreflightVerifyStep{{Tool: "ffmpeg", Phase: "subtitle_soft", CommandLine: ffexec.FormatCommand(ffmpeg, args)}},
	}
}

// BurnInRequest configures synthetic subtitle burn-in PSNR verification.
type BurnInRequest struct {
	FFmpeg          string
	TmpDir          string
	Tag             string
	VideoEnc        string
	MuxerName       string
	FileExt         string
	DetVideoSource  string
	PixelFormat     string
	ExtraOutputArgs []string
	Sub             SyntheticSubtitle
	Catalog         Catalog
	Runner          ffexec.Runner
	RemoveFile      func(string)
}

// VerifySubtitleBurnIn renders a synthetic text or bitmap subtitle onto video
// frames and proves via PSNR against a clean reference that subtitle pixels
// genuinely appeared on the output picture.
func VerifySubtitleBurnIn(ctx context.Context, req BurnInRequest) Result {
	removeFile := req.RemoveFile
	if removeFile == nil {
		removeFile = func(p string) { _ = os.Remove(p) }
	}
	hasFilter := func(name string) bool {
		return req.Catalog != nil && req.Catalog.HasFilter(name)
	}

	var totalMs int64
	ext := req.FileExt
	if ext == "" {
		ext = ".out"
	}
	cleanPath := filepath.Join(req.TmpDir, fmt.Sprintf("burn-clean-%s%s", req.Tag, ext))
	burnedPath := filepath.Join(req.TmpDir, fmt.Sprintf("burn-sub-%s%s", req.Tag, ext))
	defer removeFile(cleanPath)
	defer removeFile(burnedPath)

	const burnFrames = "5"
	buildEncodeArgs := func(out string, withSub bool) ([]string, string) {
		args := []string{"-hide_banner", "-loglevel", "error", "-y", "-f", "lavfi", "-i", req.DetVideoSource}
		if withSub {
			if req.Sub.IsBitmap {
				if !hasFilter("overlay") {
					return nil, "FFmpeg build lacks the 'overlay' filter required to burn in bitmap subtitles (PGS/DVD/DVB)."
				}
				args = append(args, "-i", req.Sub.Path, "-filter_complex", "[0:v][1:s:0]overlay=eof_action=pass[v]", "-map", "[v]")
			} else {
				filterName := "subtitles"
				if req.Sub.Format == "ass" && hasFilter("ass") {
					filterName = "ass"
				}
				if !hasFilter(filterName) {
					return nil, fmt.Sprintf("FFmpeg build lacks the %q filter (libass) required to burn in text subtitles.", filterName)
				}
				args = append(args, "-vf", fmt.Sprintf("%s='%s'", filterName, EscapeFFmpegFilterPath(req.Sub.Path)))
			}
		}
		args = append(args, "-frames:v", burnFrames)
		if req.PixelFormat != "" {
			args = append(args, "-pix_fmt", req.PixelFormat)
		}
		args = append(args, req.ExtraOutputArgs...)
		args = append(args, "-c:v", req.VideoEnc, "-f", req.MuxerName, out)
		return args, ""
	}

	cleanArgs, errMsg := buildEncodeArgs(cleanPath, false)
	if errMsg != "" {
		return Result{OK: false, Stage: "subtitle_burn", Reason: reasonFilterInitFailed, Hint: errMsg}
	}
	cleanRes, cleanErr := req.Runner.Run(ffexec.WithCommandPhase(ctx, "subtitle_burn"), req.FFmpeg, cleanArgs...)
	totalMs += cleanRes.DurationMs
	if cleanErr != nil || cleanRes.ExitCode != 0 {
		return Result{
			OK:          false,
			Stage:       "subtitle_burn",
			Reason:      reasonFormatIncompatible,
			Hint:        "Failed to encode clean reference clip for subtitle burn-in verification.",
			CommandLine: ffexec.FormatCommand(req.FFmpeg, cleanArgs),
			Stderr:      cleanRes.Stderr,
			DurationMs:  totalMs,
		}
	}

	burnArgs, errMsg := buildEncodeArgs(burnedPath, true)
	if errMsg != "" {
		return Result{OK: false, Stage: "subtitle_burn", Reason: reasonFilterInitFailed, Hint: errMsg, DurationMs: totalMs}
	}
	burnRes, burnErr := req.Runner.Run(ffexec.WithCommandPhase(ctx, "subtitle_burn"), req.FFmpeg, burnArgs...)
	totalMs += burnRes.DurationMs
	if burnErr != nil || burnRes.ExitCode != 0 {
		return Result{
			OK:          false,
			Stage:       "subtitle_burn",
			Reason:      reasonFormatIncompatible,
			Hint:        fmt.Sprintf("Subtitle burn-in (%s) failed during encoding (check libass/fontconfig or bitmap overlay support).", req.Sub.Format),
			CommandLine: ffexec.FormatCommand(req.FFmpeg, burnArgs),
			Stderr:      burnRes.Stderr,
			DurationMs:  totalMs,
		}
	}

	burnCmds := []model.PreflightVerifyStep{
		{Tool: "ffmpeg", Phase: "subtitle_burn", CommandLine: ffexec.FormatCommand(req.FFmpeg, burnArgs)},
	}
	if hasFilter("psnr") {
		psnrArgs := []string{"-hide_banner", "-v", "info", "-i", burnedPath, "-i", cleanPath, "-lavfi", "psnr", "-f", "null", "-"}
		psnrRes, psnrErr := req.Runner.Run(ffexec.WithCommandPhase(ctx, "subtitle_burn"), req.FFmpeg, psnrArgs...)
		totalMs += psnrRes.DurationMs
		if psnrErr != nil || psnrRes.ExitCode != 0 {
			return Result{
				OK:          false,
				Stage:       "subtitle_burn",
				Reason:      reasonFormatIncompatible,
				Hint:        "Burned-in subtitle output could not be decoded for visual verification.",
				CommandLine: ffexec.FormatCommand(req.FFmpeg, psnrArgs),
				Stderr:      psnrRes.Stderr,
				DurationMs:  totalMs,
			}
		}
		if IsPSNRIdentical(psnrRes.Stderr) {
			return Result{
				OK:          false,
				Stage:       "subtitle_burn",
				Reason:      reasonFormatIncompatible,
				Hint:        fmt.Sprintf("Subtitle burn-in (%s) produced pixel-identical frames to the clean reference (subtitle did not visibly render; check fonts/libass or overlay timing).", req.Sub.Format),
				CommandLine: ffexec.FormatCommand(req.FFmpeg, psnrArgs),
				Stderr:      psnrRes.Stderr,
				DurationMs:  totalMs,
			}
		}
		burnCmds = append(burnCmds, model.PreflightVerifyStep{Tool: "ffmpeg", Phase: "subtitle_burn_psnr", CommandLine: ffexec.FormatCommand(req.FFmpeg, psnrArgs)})
	}

	return Result{OK: true, DurationMs: totalMs, Stages: []string{"subtitle_burn"}, Commands: burnCmds}
}
