package preflight

import (
	"context"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/core/model"
	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/infra/ffexec"
	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/infra/logging"
)

type verifyResult struct {
	OK                 bool
	Stage              string // "stat", "ffprobe", "decode", "subtitle_soft", "subtitle_burn", "ffplay"
	Reason             string
	Hint               string
	CommandLine        string
	Stderr             string
	DurationMs         int64
	FFprobeMissing     bool
	FFplayMissing      bool
	VerifiedWithFFplay bool
	Stages             []string
	Commands           []model.PreflightVerifyStep
}

type ffprobeJSON struct {
	Streams []ffprobeStream `json:"streams"`
	Format  struct {
		FormatName string `json:"format_name"`
		NbStreams  int    `json:"nb_streams"`
	} `json:"format"`
}

type ffprobeStream struct {
	Index         int    `json:"index"`
	CodecType     string `json:"codec_type"`
	CodecName     string `json:"codec_name"`
	Width         int    `json:"width"`
	Height        int    `json:"height"`
	SampleRate    string `json:"sample_rate"`
	Channels      int    `json:"channels"`
	NbReadFrames  string `json:"nb_read_frames"`
	NbFrames      string `json:"nb_frames"`
	NbReadPackets string `json:"nb_read_packets"`
	Disposition   struct {
		AttachedPic int `json:"attached_pic"`
	} `json:"disposition"`
}

var (
	volNSamplesPattern  = regexp.MustCompile(`n_samples:\s*(\d+)`)
	volMaxVolumePattern = regexp.MustCompile(`max_volume:\s*(-?\d+(?:\.\d+)?)\s*dB`)
	blackDurPattern     = regexp.MustCompile(`black_duration:\s*(\d+(?:\.\d+)?)`)
	psnrAvgPattern      = regexp.MustCompile(`average:([^\s]+)`)
)

func resolveSiblingTool(explicit, ffmpegPath, toolName string) string {
	if p := strings.TrimSpace(explicit); p != "" {
		if info, err := os.Stat(p); err == nil && !info.IsDir() {
			return p
		}
	}
	if dir := filepath.Dir(strings.TrimSpace(ffmpegPath)); dir != "" && dir != "." {
		return ffexec.FindBinary(dir, toolName)
	}
	return ""
}

// verifyFormatOutput validates that a muxed temporary file genuinely produces
// visible video pictures, audible audio output, and displayable subtitles:
//  1. non-empty file size
//  2. ffprobe stream/codec/dimension/sample-rate/frame/packet check
//  3. ffmpeg -v info -xerror full decode round-trip with video blackdetect + audio volumedetect
//  4. soft subtitle extraction (text via go-astisub) or bitmap overlay render (PGS/DVD/DVB/XSUB)
//  5. optional headless ffplay playback verification (--verify-play)
func (r *Runner) verifyFormatOutput(
	ctx context.Context,
	ffmpeg, ffprobe, ffplay, outPath string,
	primaryEncoders, primaryMediaTypes []string,
	allEncoders, allMediaTypes []string,
	attachedPic, hasCustomInput bool,
	declared declaredCatalog,
	opts Options,
) verifyResult {
	var totalMs int64

	info, err := os.Stat(outPath)
	if err != nil || info.Size() == 0 {
		return verifyResult{
			OK:     false,
			Stage:  "stat",
			Reason: ReasonFormatIncompatible,
			Hint:   "FFmpeg exited 0 but produced an empty or missing output file.",
		}
	}

	runner := r.execRunner(opts.Timeout)
	var (
		probedStreams  []ffprobeStream
		stages         []string
		cmds           []model.PreflightVerifyStep
		ffprobeMissing bool
	)

	// 1. ffprobe demux + stream codec family + readable frame/packet verification.
	if ffprobe == "" {
		ffprobeMissing = true
		logging.LogProbe(ctx, "preflight ffprobe binary missing; skipping stream inspection", "tool", "ffprobe", "phase", "ffprobe", "path", outPath)
	} else {
		probeArgs := []string{
			"-hide_banner", "-v", "error",
			"-show_entries", "format=format_name,nb_streams:stream=index,codec_type,codec_name,width,height,sample_rate,channels,nb_read_frames,nb_frames,nb_read_packets:stream_disposition=attached_pic",
			"-count_frames", "-count_packets",
			"-of", "json",
			outPath,
		}
		probeCmd := ffexec.FormatCommand(ffprobe, probeArgs)
		probeCtx := ffexec.WithCommandPhase(ctx, "ffprobe")
		probeRes, probeErr := runner.Run(probeCtx, ffprobe, probeArgs...)
		totalMs += probeRes.DurationMs
		if probeErr != nil || probeRes.ExitCode != 0 {
			return verifyResult{
				OK:          false,
				Stage:       "ffprobe",
				Reason:      ReasonFormatIncompatible,
				Hint:        "Output file was written but ffprobe failed to demux/inspect it (corrupt or unplayable container output).",
				CommandLine: probeCmd,
				Stderr:      probeRes.Stderr,
				DurationMs:  totalMs,
			}
		}
		if hasSevereProbeError(probeRes.Stderr) {
			return verifyResult{
				OK:          false,
				Stage:       "ffprobe",
				Reason:      ReasonFormatIncompatible,
				Hint:        "ffprobe reported stream decode/header errors on the muxed file (container/codec mismatch).",
				CommandLine: probeCmd,
				Stderr:      probeRes.Stderr,
				DurationMs:  totalMs,
			}
		}
		streams, errMsg := validateFFprobeStreams(probeRes.Stdout, primaryEncoders, primaryMediaTypes, declared)
		if errMsg != "" {
			return verifyResult{
				OK:          false,
				Stage:       "ffprobe",
				Reason:      ReasonFormatIncompatible,
				Hint:        errMsg,
				CommandLine: probeCmd,
				Stderr:      probeRes.Stderr,
				DurationMs:  totalMs,
			}
		}
		probedStreams = streams
		stages = append(stages, "ffprobe")
		cmds = append(cmds, model.PreflightVerifyStep{Tool: "ffprobe", Phase: "ffprobe", CommandLine: probeCmd})
	}

	hasVideo := slices.Contains(allMediaTypes, "video")
	hasImage := slices.Contains(allMediaTypes, "image")
	hasAudio := slices.Contains(allMediaTypes, "audio")
	hasSubtitle := slices.Contains(allMediaTypes, "subtitle")
	subtitleOnly := hasSubtitle && !hasVideo && !hasImage && !hasAudio

	// 2. Full decode round-trip via ffmpeg -xerror + video picture & audio signal checks.
	var decArgs []string
	if subtitleOnly {
		decArgs = []string{"-hide_banner", "-v", "error", "-xerror", "-i", outPath, "-map", "0", "-c", "copy", "-f", "null", "-"}
	} else if attachedPic && hasAudio && hasImage && !hasVideo {
		decArgs = []string{"-hide_banner", "-v", "info", "-xerror", "-i", outPath, "-map", "0:a:0"}
		if declared.hasFilter("volumedetect") {
			decArgs = append(decArgs, "-af", "volumedetect")
		}
		decArgs = append(decArgs, "-f", "null", "-")
	} else {
		decArgs = []string{"-hide_banner", "-v", "info", "-xerror", "-i", outPath}
		if hasVideo && !hasCustomInput && declared.hasFilter("blackdetect") {
			decArgs = append(decArgs, "-vf", "blackdetect=d=0.25:pix_th=0.05")
		}
		if hasAudio && declared.hasFilter("volumedetect") {
			decArgs = append(decArgs, "-af", "volumedetect")
		}
		decArgs = append(decArgs, "-f", "null", "-")
	}
	decCmd := ffexec.FormatCommand(ffmpeg, decArgs)
	decCtx := ffexec.WithCommandPhase(ctx, "decode")
	decRes, decErr := runner.Run(decCtx, ffmpeg, decArgs...)
	totalMs += decRes.DurationMs
	if decErr != nil || decRes.ExitCode != 0 {
		return verifyResult{
			OK:          false,
			Stage:       "decode",
			Reason:      ReasonFormatIncompatible,
			Hint:        "Container accepted muxing, but round-trip FFmpeg decoding failed (unplayable output stream).",
			CommandLine: decCmd,
			Stderr:      decRes.Stderr,
			DurationMs:  totalMs,
		}
	}
	stages = append(stages, "decode")
	cmds = append(cmds, model.PreflightVerifyStep{Tool: "ffmpeg", Phase: "decode", CommandLine: decCmd})
	if attachedPic && hasImage && !hasVideo {
		picArgs := []string{"-hide_banner", "-v", "error", "-xerror", "-i", outPath, "-map", "0:v:0", "-frames:v", "1", "-f", "null", "-"}
		picCmd := ffexec.FormatCommand(ffmpeg, picArgs)
		picRes, picErr := runner.Run(ffexec.WithCommandPhase(ctx, "decode_cover"), ffmpeg, picArgs...)
		totalMs += picRes.DurationMs
		if picErr != nil || picRes.ExitCode != 0 {
			return verifyResult{
				OK:          false,
				Stage:       "decode",
				Reason:      ReasonFormatIncompatible,
				Hint:        "Audio stream decoded, but embedded cover art (attached_pic) image stream failed decode verification.",
				CommandLine: picCmd,
				Stderr:      picRes.Stderr,
				DurationMs:  totalMs,
			}
		}
		stages = append(stages, "decode_cover")
		cmds = append(cmds, model.PreflightVerifyStep{Tool: "ffmpeg", Phase: "decode_cover", CommandLine: picCmd})
	}
	if !subtitleOnly {
		if hasVideo && !hasCustomInput {
			if msg := checkDecodedVideoSignal(decRes.Stderr); msg != "" {
				return verifyResult{
					OK:          false,
					Stage:       "decode",
					Reason:      ReasonFormatIncompatible,
					Hint:        msg,
					CommandLine: ffexec.FormatCommand(ffmpeg, decArgs),
					Stderr:      decRes.Stderr,
					DurationMs:  totalMs,
				}
			}
		}
		if hasAudio {
			if msg := checkDecodedAudioSignal(decRes.Stderr, hasCustomInput); msg != "" {
				return verifyResult{
					OK:          false,
					Stage:       "decode",
					Reason:      ReasonFormatIncompatible,
					Hint:        msg,
					CommandLine: ffexec.FormatCommand(ffmpeg, decArgs),
					Stderr:      decRes.Stderr,
					DurationMs:  totalMs,
				}
			}
		}
	}

	// 3. Soft / embedded subtitle display verification (text cues via go-astisub
	// or bitmap overlay rendering for HDMV PGS / DVD dvdsub / DVB dvbsub / XSUB).
	if hasSubtitle {
		subCodec := resolveProbedSubtitleCodec(probedStreams, allEncoders, allMediaTypes, declared)
		subVR := r.verifySoftSubtitleStream(ctx, runner, ffmpeg, outPath, subCodec, declared)
		totalMs += subVR.DurationMs
		if !subVR.OK {
			subVR.DurationMs = totalMs
			return subVR
		}
		stages = append(stages, "subtitle_soft")
		cmds = append(cmds, subVR.Commands...)
	}

	// 4. Optional headless ffplay playback verification (--verify-play).
	if !opts.VerifyPlay {
		return verifyResult{
			OK:             true,
			DurationMs:     totalMs,
			FFprobeMissing: ffprobeMissing,
			Stages:         stages,
			Commands:       cmds,
		}
	}
	if subtitleOnly {
		logging.LogProbe(ctx, "preflight ffplay skipped for subtitle-only output", "tool", "ffplay", "phase", "ffplay", "path", outPath)
		return verifyResult{
			OK:             true,
			DurationMs:     totalMs,
			FFprobeMissing: ffprobeMissing,
			Stages:         stages,
			Commands:       cmds,
		}
	}
	if ffplay == "" {
		return verifyResult{
			OK:             true,
			DurationMs:     totalMs,
			FFprobeMissing: ffprobeMissing,
			FFplayMissing:  true,
			Stages:         stages,
			Commands:       cmds,
		}
	}

	audioOnly := hasAudio && !hasVideo && !hasImage
	playArgs := []string{"-hide_banner", "-v", "error"}
	if audioOnly {
		playArgs = append(playArgs, "-nodisp")
	}
	playArgs = append(playArgs, "-autoexit", "-nostats", "-t", "0.5", outPath)
	playCmd := ffexec.FormatCommand(ffplay, playArgs)

	playRunner := runner
	playRunner.Env = append(append([]string(nil), runner.Env...), "SDL_VIDEODRIVER=dummy", "SDL_AUDIODRIVER=dummy")
	playCtx := ffexec.WithCommandPhase(ctx, "ffplay")
	playRes, playErr := playRunner.Run(playCtx, ffplay, playArgs...)
	totalMs += playRes.DurationMs
	if playErr != nil || playRes.ExitCode != 0 || hasSeverePlaybackError(playRes.Stderr) {
		return verifyResult{
			OK:          false,
			Stage:       "ffplay",
			Reason:      ReasonFormatIncompatible,
			Hint:        "Container muxed the stream, but headless ffplay playback verification reported errors.",
			CommandLine: playCmd,
			Stderr:      playRes.Stderr,
			DurationMs:  totalMs,
		}
	}
	stages = append(stages, "ffplay")
	cmds = append(cmds, model.PreflightVerifyStep{Tool: "ffplay", Phase: "ffplay", CommandLine: playCmd})

	return verifyResult{
		OK:                 true,
		DurationMs:         totalMs,
		FFprobeMissing:     ffprobeMissing,
		VerifiedWithFFplay: true,
		Stages:             stages,
		Commands:           cmds,
	}
}
