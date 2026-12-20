// Package verify performs round-trip output verification for preflight probes:
// ffprobe stream inspection, FFmpeg decode/signal checks (blackdetect,
// volumedetect, PSNR), subtitle synthesis/soft-extraction/burn-in checks, and
// optional headless ffplay playback verification.
package verify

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

const (
	reasonFormatIncompatible = "format_incompatible"
	reasonFilterInitFailed   = "filter_init_failed"
)

// Catalog provides declared FFmpeg filter and codec family lookups needed
// during output verification without coupling to preflight internals.
type Catalog interface {
	HasFilter(name string) bool
	EncoderCodecFamily(encoder string) string
}

// OutputRequest configures round-trip verification of a muxed probe output.
type OutputRequest struct {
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
	VerifyPlay        bool
	Catalog           Catalog
	Runner            ffexec.Runner
}

// Result reports the outcome and per-stage diagnostics of output verification.
type Result struct {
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
	Streams []FFprobeStream `json:"streams"`
	Format  struct {
		FormatName string `json:"format_name"`
		NbStreams  int    `json:"nb_streams"`
	} `json:"format"`
}

// FFprobeStream describes a single stream entry parsed from ffprobe JSON.
type FFprobeStream struct {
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

// ResolveSiblingTool locates ffprobe or ffplay alongside ffmpeg when no
// explicit binary path was supplied.
func ResolveSiblingTool(explicit, ffmpegPath, toolName string) string {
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

// FormatOutput validates that a muxed temporary file genuinely produces
// visible video pictures, audible audio output, and displayable subtitles.
func FormatOutput(ctx context.Context, req OutputRequest) Result {
	info, err := os.Stat(req.OutPath)
	if err != nil || info.Size() == 0 {
		return Result{
			OK:     false,
			Stage:  "stat",
			Reason: reasonFormatIncompatible,
			Hint:   "FFmpeg exited 0 but produced an empty or missing output file.",
		}
	}

	var (
		totalMs        int64
		stages         []string
		cmds           []model.PreflightVerifyStep
		ffprobeMissing bool
	)

	probedStreams, probeVR, missingProbe := runFFprobeVerifyStep(ctx, req)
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

	decVR := runDecodeRoundTripVerifyStep(ctx, req, hasVideo, hasImage, hasAudio, subtitleOnly)
	totalMs += decVR.DurationMs
	if !decVR.OK {
		decVR.DurationMs = totalMs
		return decVR
	}
	stages = append(stages, decVR.Stages...)
	cmds = append(cmds, decVR.Commands...)

	if hasSubtitle {
		subCodec := ResolveProbedSubtitleCodec(probedStreams, req.AllEncoders, req.AllMediaTypes, req.Catalog)
		subVR := VerifySoftSubtitleStream(ctx, req.Runner, req.FFmpeg, req.OutPath, subCodec, req.Catalog)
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
	return runOptionalFFplayVerifyStep(ctx, req, state)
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

func runFFprobeVerifyStep(ctx context.Context, req OutputRequest) ([]FFprobeStream, Result, bool) {
	if req.FFprobe == "" {
		logging.LogProbe(ctx, "preflight ffprobe binary missing; skipping stream inspection", "tool", "ffprobe", "phase", "ffprobe", "path", req.OutPath)
		return nil, Result{OK: true}, true
	}
	probeArgs := []string{
		"-hide_banner", "-v", "error",
		"-show_entries", "format=format_name,nb_streams:stream=index,codec_type,codec_name,width,height,sample_rate,channels,nb_read_frames,nb_frames,nb_read_packets:stream_disposition=attached_pic",
		"-count_frames", "-count_packets", "-of", "json", req.OutPath,
	}
	probeCmd := ffexec.FormatCommand(req.FFprobe, probeArgs)
	probeRes, probeErr := req.Runner.Run(ffexec.WithCommandPhase(ctx, "ffprobe"), req.FFprobe, probeArgs...)
	if probeErr != nil || probeRes.ExitCode != 0 {
		return nil, Result{
			OK: false, Stage: "ffprobe", Reason: reasonFormatIncompatible,
			Hint:        "Output file was written but ffprobe failed to demux/inspect it (corrupt or unplayable container output).",
			CommandLine: probeCmd, Stderr: probeRes.Stderr, DurationMs: probeRes.DurationMs,
		}, false
	}
	if HasSevereProbeError(probeRes.Stderr) {
		return nil, Result{
			OK: false, Stage: "ffprobe", Reason: reasonFormatIncompatible,
			Hint:        "ffprobe reported stream decode/header errors on the muxed file (container/codec mismatch).",
			CommandLine: probeCmd, Stderr: probeRes.Stderr, DurationMs: probeRes.DurationMs,
		}, false
	}
	streams, errMsg := ValidateFFprobeStreams(probeRes.Stdout, req.PrimaryEncoders, req.PrimaryMediaTypes, req.Catalog)
	if errMsg != "" {
		return nil, Result{
			OK: false, Stage: "ffprobe", Reason: reasonFormatIncompatible,
			Hint: errMsg, CommandLine: probeCmd, Stderr: probeRes.Stderr, DurationMs: probeRes.DurationMs,
		}, false
	}
	return streams, Result{
		OK: true, DurationMs: probeRes.DurationMs,
		Stages:   []string{"ffprobe"},
		Commands: []model.PreflightVerifyStep{{Tool: "ffprobe", Phase: "ffprobe", CommandLine: probeCmd}},
	}, false
}

func runDecodeRoundTripVerifyStep(
	ctx context.Context,
	req OutputRequest,
	hasVideo, hasImage, hasAudio, subtitleOnly bool,
) Result {
	hasFilter := func(name string) bool {
		return req.Catalog != nil && req.Catalog.HasFilter(name)
	}
	var decArgs []string
	if subtitleOnly {
		decArgs = []string{"-hide_banner", "-v", "error", "-xerror", "-i", req.OutPath, "-map", "0", "-c", "copy", "-f", "null", "-"}
	} else if req.AttachedPic && hasAudio && hasImage && !hasVideo {
		decArgs = []string{"-hide_banner", "-v", "info", "-xerror", "-i", req.OutPath, "-map", "0:a:0"}
		if hasFilter("volumedetect") {
			decArgs = append(decArgs, "-af", "volumedetect")
		}
		decArgs = append(decArgs, "-f", "null", "-")
	} else {
		decArgs = []string{"-hide_banner", "-v", "info", "-xerror", "-i", req.OutPath}
		if hasVideo && !req.HasCustomInput && hasFilter("blackdetect") {
			decArgs = append(decArgs, "-vf", "blackdetect=d=0.25:pix_th=0.05")
		}
		if hasAudio && hasFilter("volumedetect") {
			decArgs = append(decArgs, "-af", "volumedetect")
		}
		decArgs = append(decArgs, "-f", "null", "-")
	}
	decCmd := ffexec.FormatCommand(req.FFmpeg, decArgs)
	decRes, decErr := req.Runner.Run(ffexec.WithCommandPhase(ctx, "decode"), req.FFmpeg, decArgs...)
	totalMs := decRes.DurationMs
	if decErr != nil || decRes.ExitCode != 0 {
		return Result{
			OK: false, Stage: "decode", Reason: reasonFormatIncompatible,
			Hint:        "Container accepted muxing, but round-trip FFmpeg decoding failed (unplayable output stream).",
			CommandLine: decCmd, Stderr: decRes.Stderr, DurationMs: totalMs,
		}
	}
	stages := []string{"decode"}
	cmds := []model.PreflightVerifyStep{{Tool: "ffmpeg", Phase: "decode", CommandLine: decCmd}}
	if req.AttachedPic && hasImage && !hasVideo {
		picArgs := []string{"-hide_banner", "-v", "error", "-xerror", "-i", req.OutPath, "-map", "0:v:0", "-frames:v", "1", "-f", "null", "-"}
		picCmd := ffexec.FormatCommand(req.FFmpeg, picArgs)
		picRes, picErr := req.Runner.Run(ffexec.WithCommandPhase(ctx, "decode_cover"), req.FFmpeg, picArgs...)
		totalMs += picRes.DurationMs
		if picErr != nil || picRes.ExitCode != 0 {
			return Result{
				OK: false, Stage: "decode", Reason: reasonFormatIncompatible,
				Hint:        "Audio stream decoded, but embedded cover art (attached_pic) image stream failed decode verification.",
				CommandLine: picCmd, Stderr: picRes.Stderr, DurationMs: totalMs,
			}
		}
		stages = append(stages, "decode_cover")
		cmds = append(cmds, model.PreflightVerifyStep{Tool: "ffmpeg", Phase: "decode_cover", CommandLine: picCmd})
	}
	if !subtitleOnly {
		if hasVideo && !req.HasCustomInput {
			if msg := CheckDecodedVideoSignal(decRes.Stderr); msg != "" {
				return Result{OK: false, Stage: "decode", Reason: reasonFormatIncompatible, Hint: msg, CommandLine: decCmd, Stderr: decRes.Stderr, DurationMs: totalMs}
			}
		}
		if hasAudio {
			if msg := CheckDecodedAudioSignal(decRes.Stderr, req.HasCustomInput); msg != "" {
				return Result{OK: false, Stage: "decode", Reason: reasonFormatIncompatible, Hint: msg, CommandLine: decCmd, Stderr: decRes.Stderr, DurationMs: totalMs}
			}
		}
	}
	return Result{OK: true, DurationMs: totalMs, Stages: stages, Commands: cmds}
}

func runOptionalFFplayVerifyStep(ctx context.Context, req OutputRequest, st verifyRunState) Result {
	if !req.VerifyPlay {
		return Result{OK: true, DurationMs: st.totalMs, FFprobeMissing: st.ffprobeMissing, Stages: st.stages, Commands: st.cmds}
	}
	if st.subtitleOnly {
		logging.LogProbe(ctx, "preflight ffplay skipped for subtitle-only output", "tool", "ffplay", "phase", "ffplay", "path", req.OutPath)
		return Result{OK: true, DurationMs: st.totalMs, FFprobeMissing: st.ffprobeMissing, Stages: st.stages, Commands: st.cmds}
	}
	if req.FFplay == "" {
		return Result{OK: true, DurationMs: st.totalMs, FFprobeMissing: st.ffprobeMissing, FFplayMissing: true, Stages: st.stages, Commands: st.cmds}
	}

	audioOnly := st.hasAudio && !st.hasVideo && !st.hasImage
	playArgs := []string{"-hide_banner", "-v", "error"}
	if audioOnly {
		playArgs = append(playArgs, "-nodisp")
	}
	playArgs = append(playArgs, "-autoexit", "-nostats", "-t", "0.5", req.OutPath)
	playCmd := ffexec.FormatCommand(req.FFplay, playArgs)

	playRunner := req.Runner
	playRunner.Env = append(append([]string(nil), req.Runner.Env...), "SDL_VIDEODRIVER=dummy", "SDL_AUDIODRIVER=dummy")
	playRes, playErr := playRunner.Run(ffexec.WithCommandPhase(ctx, "ffplay"), req.FFplay, playArgs...)
	st.totalMs += playRes.DurationMs
	if playErr != nil || playRes.ExitCode != 0 || HasSeverePlaybackError(playRes.Stderr) {
		return Result{
			OK: false, Stage: "ffplay", Reason: reasonFormatIncompatible,
			Hint:        "Container muxed the stream, but headless ffplay playback verification reported errors.",
			CommandLine: playCmd, Stderr: playRes.Stderr, DurationMs: st.totalMs,
		}
	}
	st.stages = append(st.stages, "ffplay")
	st.cmds = append(st.cmds, model.PreflightVerifyStep{Tool: "ffplay", Phase: "ffplay", CommandLine: playCmd})
	return Result{
		OK: true, DurationMs: st.totalMs, FFprobeMissing: st.ffprobeMissing, VerifiedWithFFplay: true, Stages: st.stages, Commands: st.cmds,
	}
}
