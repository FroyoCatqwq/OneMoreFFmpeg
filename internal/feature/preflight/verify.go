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

type verifyOutputRequest struct {
	FFmpeg            string
	FFprobe           string
	FFplay            string
	OutPath           string
	PrimaryEncoders   []string
	PrimaryMediaTypes []string
	AllEncoders       []string
	AllMediaTypes     []string
	AttachedPic       bool
	HasCustomInput    bool
	Declared          declaredCatalog
	Opts              Options
}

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
// visible video pictures, audible audio output, and displayable subtitles.
func (r *Runner) verifyFormatOutput(ctx context.Context, req verifyOutputRequest) verifyResult {
	info, err := os.Stat(req.OutPath)
	if err != nil || info.Size() == 0 {
		return verifyResult{
			OK:     false,
			Stage:  "stat",
			Reason: ReasonFormatIncompatible,
			Hint:   "FFmpeg exited 0 but produced an empty or missing output file.",
		}
	}

	runner := r.execRunner(req.Opts.Timeout)
	var (
		totalMs        int64
		stages         []string
		cmds           []model.PreflightVerifyStep
		ffprobeMissing bool
	)

	probedStreams, probeVR, missingProbe := runFFprobeVerifyStep(ctx, runner, req)
	totalMs += probeVR.DurationMs
	ffprobeMissing = missingProbe
	if !probeVR.OK {
		probeVR.DurationMs = totalMs
		return probeVR
	}
	stages = append(stages, probeVR.Stages...)
	cmds = append(cmds, probeVR.Commands...)

	hasVideo := slices.Contains(req.AllMediaTypes, "video")
	hasImage := slices.Contains(req.AllMediaTypes, "image")
	hasAudio := slices.Contains(req.AllMediaTypes, "audio")
	hasSubtitle := slices.Contains(req.AllMediaTypes, "subtitle")
	subtitleOnly := hasSubtitle && !hasVideo && !hasImage && !hasAudio

	decVR := runDecodeRoundTripVerifyStep(ctx, runner, req, hasVideo, hasImage, hasAudio, subtitleOnly)
	totalMs += decVR.DurationMs
	if !decVR.OK {
		decVR.DurationMs = totalMs
		return decVR
	}
	stages = append(stages, decVR.Stages...)
	cmds = append(cmds, decVR.Commands...)

	if hasSubtitle {
		subCodec := resolveProbedSubtitleCodec(probedStreams, req.AllEncoders, req.AllMediaTypes, req.Declared)
		subVR := r.verifySoftSubtitleStream(ctx, runner, req.FFmpeg, req.OutPath, subCodec, req.Declared)
		totalMs += subVR.DurationMs
		if !subVR.OK {
			subVR.DurationMs = totalMs
			return subVR
		}
		stages = append(stages, "subtitle_soft")
		cmds = append(cmds, subVR.Commands...)
	}

	state := verifyRunState{
		totalMs:        totalMs,
		ffprobeMissing: ffprobeMissing,
		stages:         stages,
		cmds:           cmds,
		hasVideo:       hasVideo,
		hasImage:       hasImage,
		hasAudio:       hasAudio,
		subtitleOnly:   subtitleOnly,
	}
	return runOptionalFFplayVerifyStep(ctx, runner, req, state)
}

type verifyRunState struct {
	totalMs        int64
	ffprobeMissing bool
	stages         []string
	cmds           []model.PreflightVerifyStep
	hasVideo       bool
	hasImage       bool
	hasAudio       bool
	subtitleOnly   bool
}

func runFFprobeVerifyStep(ctx context.Context, runner ffexec.Runner, req verifyOutputRequest) ([]ffprobeStream, verifyResult, bool) {
	if req.FFprobe == "" {
		logging.LogProbe(ctx, "preflight ffprobe binary missing; skipping stream inspection", "tool", "ffprobe", "phase", "ffprobe", "path", req.OutPath)
		return nil, verifyResult{OK: true}, true
	}
	probeArgs := []string{
		"-hide_banner", "-v", "error",
		"-show_entries", "format=format_name,nb_streams:stream=index,codec_type,codec_name,width,height,sample_rate,channels,nb_read_frames,nb_frames,nb_read_packets:stream_disposition=attached_pic",
		"-count_frames", "-count_packets", "-of", "json", req.OutPath,
	}
	probeCmd := ffexec.FormatCommand(req.FFprobe, probeArgs)
	probeRes, probeErr := runner.Run(ffexec.WithCommandPhase(ctx, "ffprobe"), req.FFprobe, probeArgs...)
	if probeErr != nil || probeRes.ExitCode != 0 {
		return nil, verifyResult{
			OK: false, Stage: "ffprobe", Reason: ReasonFormatIncompatible,
			Hint:        "Output file was written but ffprobe failed to demux/inspect it (corrupt or unplayable container output).",
			CommandLine: probeCmd, Stderr: probeRes.Stderr, DurationMs: probeRes.DurationMs,
		}, false
	}
	if hasSevereProbeError(probeRes.Stderr) {
		return nil, verifyResult{
			OK: false, Stage: "ffprobe", Reason: ReasonFormatIncompatible,
			Hint:        "ffprobe reported stream decode/header errors on the muxed file (container/codec mismatch).",
			CommandLine: probeCmd, Stderr: probeRes.Stderr, DurationMs: probeRes.DurationMs,
		}, false
	}
	streams, errMsg := validateFFprobeStreams(probeRes.Stdout, req.PrimaryEncoders, req.PrimaryMediaTypes, req.Declared)
	if errMsg != "" {
		return nil, verifyResult{
			OK: false, Stage: "ffprobe", Reason: ReasonFormatIncompatible,
			Hint: errMsg, CommandLine: probeCmd, Stderr: probeRes.Stderr, DurationMs: probeRes.DurationMs,
		}, false
	}
	return streams, verifyResult{
		OK: true, DurationMs: probeRes.DurationMs,
		Stages:   []string{"ffprobe"},
		Commands: []model.PreflightVerifyStep{{Tool: "ffprobe", Phase: "ffprobe", CommandLine: probeCmd}},
	}, false
}

func runDecodeRoundTripVerifyStep(
	ctx context.Context,
	runner ffexec.Runner,
	req verifyOutputRequest,
	hasVideo, hasImage, hasAudio, subtitleOnly bool,
) verifyResult {
	var decArgs []string
	if subtitleOnly {
		decArgs = []string{"-hide_banner", "-v", "error", "-xerror", "-i", req.OutPath, "-map", "0", "-c", "copy", "-f", "null", "-"}
	} else if req.AttachedPic && hasAudio && hasImage && !hasVideo {
		decArgs = []string{"-hide_banner", "-v", "info", "-xerror", "-i", req.OutPath, "-map", "0:a:0"}
		if req.Declared.hasFilter("volumedetect") {
			decArgs = append(decArgs, "-af", "volumedetect")
		}
		decArgs = append(decArgs, "-f", "null", "-")
	} else {
		decArgs = []string{"-hide_banner", "-v", "info", "-xerror", "-i", req.OutPath}
		if hasVideo && !req.HasCustomInput && req.Declared.hasFilter("blackdetect") {
			decArgs = append(decArgs, "-vf", "blackdetect=d=0.25:pix_th=0.05")
		}
		if hasAudio && req.Declared.hasFilter("volumedetect") {
			decArgs = append(decArgs, "-af", "volumedetect")
		}
		decArgs = append(decArgs, "-f", "null", "-")
	}
	decCmd := ffexec.FormatCommand(req.FFmpeg, decArgs)
	decRes, decErr := runner.Run(ffexec.WithCommandPhase(ctx, "decode"), req.FFmpeg, decArgs...)
	totalMs := decRes.DurationMs
	if decErr != nil || decRes.ExitCode != 0 {
		return verifyResult{
			OK: false, Stage: "decode", Reason: ReasonFormatIncompatible,
			Hint:        "Container accepted muxing, but round-trip FFmpeg decoding failed (unplayable output stream).",
			CommandLine: decCmd, Stderr: decRes.Stderr, DurationMs: totalMs,
		}
	}
	stages := []string{"decode"}
	cmds := []model.PreflightVerifyStep{{Tool: "ffmpeg", Phase: "decode", CommandLine: decCmd}}
	if req.AttachedPic && hasImage && !hasVideo {
		picArgs := []string{"-hide_banner", "-v", "error", "-xerror", "-i", req.OutPath, "-map", "0:v:0", "-frames:v", "1", "-f", "null", "-"}
		picCmd := ffexec.FormatCommand(req.FFmpeg, picArgs)
		picRes, picErr := runner.Run(ffexec.WithCommandPhase(ctx, "decode_cover"), req.FFmpeg, picArgs...)
		totalMs += picRes.DurationMs
		if picErr != nil || picRes.ExitCode != 0 {
			return verifyResult{
				OK: false, Stage: "decode", Reason: ReasonFormatIncompatible,
				Hint:        "Audio stream decoded, but embedded cover art (attached_pic) image stream failed decode verification.",
				CommandLine: picCmd, Stderr: picRes.Stderr, DurationMs: totalMs,
			}
		}
		stages = append(stages, "decode_cover")
		cmds = append(cmds, model.PreflightVerifyStep{Tool: "ffmpeg", Phase: "decode_cover", CommandLine: picCmd})
	}
	if !subtitleOnly {
		if hasVideo && !req.HasCustomInput {
			if msg := checkDecodedVideoSignal(decRes.Stderr); msg != "" {
				return verifyResult{OK: false, Stage: "decode", Reason: ReasonFormatIncompatible, Hint: msg, CommandLine: decCmd, Stderr: decRes.Stderr, DurationMs: totalMs}
			}
		}
		if hasAudio {
			if msg := checkDecodedAudioSignal(decRes.Stderr, req.HasCustomInput); msg != "" {
				return verifyResult{OK: false, Stage: "decode", Reason: ReasonFormatIncompatible, Hint: msg, CommandLine: decCmd, Stderr: decRes.Stderr, DurationMs: totalMs}
			}
		}
	}
	return verifyResult{OK: true, DurationMs: totalMs, Stages: stages, Commands: cmds}
}

func runOptionalFFplayVerifyStep(ctx context.Context, runner ffexec.Runner, req verifyOutputRequest, st verifyRunState) verifyResult {
	if !req.Opts.VerifyPlay {
		return verifyResult{OK: true, DurationMs: st.totalMs, FFprobeMissing: st.ffprobeMissing, Stages: st.stages, Commands: st.cmds}
	}
	if st.subtitleOnly {
		logging.LogProbe(ctx, "preflight ffplay skipped for subtitle-only output", "tool", "ffplay", "phase", "ffplay", "path", req.OutPath)
		return verifyResult{OK: true, DurationMs: st.totalMs, FFprobeMissing: st.ffprobeMissing, Stages: st.stages, Commands: st.cmds}
	}
	if req.FFplay == "" {
		return verifyResult{OK: true, DurationMs: st.totalMs, FFprobeMissing: st.ffprobeMissing, FFplayMissing: true, Stages: st.stages, Commands: st.cmds}
	}

	audioOnly := st.hasAudio && !st.hasVideo && !st.hasImage
	playArgs := []string{"-hide_banner", "-v", "error"}
	if audioOnly {
		playArgs = append(playArgs, "-nodisp")
	}
	playArgs = append(playArgs, "-autoexit", "-nostats", "-t", "0.5", req.OutPath)
	playCmd := ffexec.FormatCommand(req.FFplay, playArgs)

	playRunner := runner
	playRunner.Env = append(append([]string(nil), runner.Env...), "SDL_VIDEODRIVER=dummy", "SDL_AUDIODRIVER=dummy")
	playRes, playErr := playRunner.Run(ffexec.WithCommandPhase(ctx, "ffplay"), req.FFplay, playArgs...)
	st.totalMs += playRes.DurationMs
	if playErr != nil || playRes.ExitCode != 0 || hasSeverePlaybackError(playRes.Stderr) {
		return verifyResult{
			OK: false, Stage: "ffplay", Reason: ReasonFormatIncompatible,
			Hint:        "Container muxed the stream, but headless ffplay playback verification reported errors.",
			CommandLine: playCmd, Stderr: playRes.Stderr, DurationMs: st.totalMs,
		}
	}
	st.stages = append(st.stages, "ffplay")
	st.cmds = append(st.cmds, model.PreflightVerifyStep{Tool: "ffplay", Phase: "ffplay", CommandLine: playCmd})
	return verifyResult{
		OK: true, DurationMs: st.totalMs, FFprobeMissing: st.ffprobeMissing, VerifiedWithFFplay: true, Stages: st.stages, Commands: st.cmds,
	}
}
