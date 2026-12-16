package preflight

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/infra/ffexec"
	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/infra/logging"
)

type verifyResult struct {
	OK                 bool
	Stage              string // "stat", "ffprobe", "decode", "ffplay"
	Reason             string
	Hint               string
	CommandLine        string
	Stderr             string
	DurationMs         int64
	FFplayMissing      bool
	VerifiedWithFFplay bool
}

type ffprobeJSON struct {
	Streams []ffprobeStream `json:"streams"`
	Format  struct {
		FormatName string `json:"format_name"`
		NbStreams  int    `json:"nb_streams"`
	} `json:"format"`
}

type ffprobeStream struct {
	Index        int    `json:"index"`
	CodecType    string `json:"codec_type"`
	CodecName    string `json:"codec_name"`
	Width        int    `json:"width"`
	Height       int    `json:"height"`
	NbReadFrames string `json:"nb_read_frames"`
	NbFrames     string `json:"nb_frames"`
}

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

// verifyFormatOutput validates that a muxed temporary file is genuinely
// demuxable and decodable (catching silent muxer mis-tagging such as FFmpeg's
// `rm` muxer writing H.264/AV1 packets under an `rv20` header):
//  1. non-empty file size
//  2. ffprobe stream/codec/frame-count check (when ffprobe is installed)
//  3. ffmpeg -v error -xerror full decode round-trip
//  4. optional headless ffplay playback verification (--verify-play)
func (r *Runner) verifyFormatOutput(
	ctx context.Context,
	ffmpeg, ffprobe, ffplay, outPath string,
	primaryEncoders, primaryMediaTypes []string,
	allMediaTypes []string,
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

	// 1. ffprobe demux + stream codec family + readable frame verification.
	if ffprobe != "" {
		probeArgs := []string{
			"-hide_banner", "-v", "error",
			"-show_entries", "format=format_name,nb_streams:stream=index,codec_type,codec_name,width,height,nb_read_frames,nb_frames",
			"-count_frames",
			"-of", "json",
			outPath,
		}
		probeCtx := ffexec.WithCommandPhase(ctx, "ffprobe")
		probeRes, probeErr := runner.Run(probeCtx, ffprobe, probeArgs...)
		totalMs += probeRes.DurationMs
		if probeErr != nil || probeRes.ExitCode != 0 {
			return verifyResult{
				OK:          false,
				Stage:       "ffprobe",
				Reason:      ReasonFormatIncompatible,
				Hint:        "Output file was written but ffprobe failed to demux/inspect it (corrupt or unplayable container output).",
				CommandLine: ffexec.FormatCommand(ffprobe, probeArgs),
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
				CommandLine: ffexec.FormatCommand(ffprobe, probeArgs),
				Stderr:      probeRes.Stderr,
				DurationMs:  totalMs,
			}
		}
		if errMsg := validateFFprobeStreams(probeRes.Stdout, primaryEncoders, primaryMediaTypes, declared); errMsg != "" {
			return verifyResult{
				OK:          false,
				Stage:       "ffprobe",
				Reason:      ReasonFormatIncompatible,
				Hint:        errMsg,
				CommandLine: ffexec.FormatCommand(ffprobe, probeArgs),
				Stderr:      probeRes.Stderr,
				DurationMs:  totalMs,
			}
		}
	}

	// 2. Full decode round-trip via ffmpeg -v error -xerror.
	subtitleOnly := len(allMediaTypes) > 0
	for _, mt := range allMediaTypes {
		if mt != "subtitle" {
			subtitleOnly = false
			break
		}
	}
	var decArgs []string
	if subtitleOnly {
		decArgs = []string{"-hide_banner", "-v", "error", "-xerror", "-i", outPath, "-map", "0", "-c", "copy", "-f", "null", "-"}
	} else {
		decArgs = []string{"-hide_banner", "-v", "error", "-xerror", "-i", outPath, "-f", "null", "-"}
	}
	decCtx := ffexec.WithCommandPhase(ctx, "decode")
	decRes, decErr := runner.Run(decCtx, ffmpeg, decArgs...)
	totalMs += decRes.DurationMs
	if decErr != nil || decRes.ExitCode != 0 {
		return verifyResult{
			OK:          false,
			Stage:       "decode",
			Reason:      ReasonFormatIncompatible,
			Hint:        "Container accepted muxing, but round-trip FFmpeg decoding failed (unplayable output stream).",
			CommandLine: ffexec.FormatCommand(ffmpeg, decArgs),
			Stderr:      decRes.Stderr,
			DurationMs:  totalMs,
		}
	}

	// 3. Optional headless ffplay playback verification (--verify-play).
	if !opts.VerifyPlay {
		return verifyResult{OK: true, DurationMs: totalMs}
	}
	if subtitleOnly {
		logging.LogProbe(ctx, "preflight ffplay skipped for subtitle-only output", "tool", "ffplay", "phase", "ffplay", "path", outPath)
		return verifyResult{OK: true, DurationMs: totalMs}
	}
	if ffplay == "" {
		return verifyResult{OK: true, DurationMs: totalMs, FFplayMissing: true}
	}

	audioOnly := len(allMediaTypes) > 0
	for _, mt := range allMediaTypes {
		if mt != "audio" {
			audioOnly = false
			break
		}
	}
	playArgs := []string{"-hide_banner", "-v", "error"}
	if audioOnly {
		playArgs = append(playArgs, "-nodisp")
	}
	playArgs = append(playArgs, "-autoexit", "-nostats", "-t", "0.5", outPath)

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
			CommandLine: ffexec.FormatCommand(ffplay, playArgs),
			Stderr:      playRes.Stderr,
			DurationMs:  totalMs,
		}
	}

	return verifyResult{OK: true, DurationMs: totalMs, VerifiedWithFFplay: true}
}

func validateFFprobeStreams(rawJSON string, encoders, mediaTypes []string, declared declaredCatalog) string {
	trimmed := strings.TrimSpace(rawJSON)
	if trimmed == "" {
		return "ffprobe produced empty output while verifying muxed file."
	}
	var parsed ffprobeJSON
	if err := json.Unmarshal([]byte(trimmed), &parsed); err != nil {
		return "ffprobe returned invalid JSON while verifying muxed file."
	}
	if len(parsed.Streams) < len(encoders) {
		return fmt.Sprintf("ffprobe found %d stream(s), expected at least %d.", len(parsed.Streams), len(encoders))
	}

	for i, enc := range encoders {
		mtype := "video"
		if i < len(mediaTypes) {
			mtype = mediaTypes[i]
		}
		wantType := mtype
		if wantType == "image" {
			wantType = "video"
		}
		wantFamily := declared.encoderCodecFamily(enc)

		matched := false
		var seenNames []string
		for _, st := range parsed.Streams {
			if st.CodecType != wantType {
				continue
			}
			seenNames = append(seenNames, st.CodecName)
			if !codecFamiliesMatch(wantFamily, enc, st.CodecName) {
				continue
			}
			if wantType != "subtitle" && !streamHasReadableFrames(st) {
				return fmt.Sprintf("ffprobe demuxed %s stream (%s) with 0 readable frames (corrupt or undecodable output).", wantType, st.CodecName)
			}
			matched = true
			break
		}
		if !matched {
			if len(seenNames) > 0 {
				return fmt.Sprintf("container remapped/corrupted %s encoder %q (expected codec %q, ffprobe read %s); output is not genuinely compatible.",
					mtype, enc, wantFamily, strings.Join(seenNames, ","))
			}
			return fmt.Sprintf("ffprobe found no playable %s stream for encoder %q in muxed output.", mtype, enc)
		}
	}
	return ""
}

func streamHasReadableFrames(st ffprobeStream) bool {
	for _, raw := range []string{st.NbReadFrames, st.NbFrames} {
		raw = strings.TrimSpace(raw)
		if raw == "" || strings.EqualFold(raw, "N/A") {
			continue
		}
		if n, err := strconv.Atoi(raw); err == nil && n > 0 {
			return true
		}
	}
	return false
}

func codecFamiliesMatch(expectedFamily, encoderName, probedCodec string) bool {
	got := canonicalCodecAlias(probedCodec)
	if got == "" {
		return false
	}
	if got == canonicalCodecAlias(expectedFamily) || got == canonicalCodecAlias(encoderName) {
		return true
	}
	return false
}

func canonicalCodecAlias(name string) string {
	s := strings.ToLower(strings.TrimSpace(name))
	switch s {
	case "flv", "flv1":
		return "flv1"
	case "srt", "subrip":
		return "subrip"
	case "ssa", "ass":
		return "ass"
	case "h263p", "h263":
		return "h263"
	case "h264", "avc":
		return "h264"
	case "hevc", "h265":
		return "hevc"
	case "vvc", "h266":
		return "vvc"
	case "jpeg2000", "j2k":
		return "jpeg2000"
	case "jpegxl", "jxl":
		return "jpegxl"
	case "a64multi", "a64_multi":
		return "a64_multi"
	case "a64multi5", "a64_multi5":
		return "a64_multi5"
	case "real_144", "ra_144":
		return "ra_144"
	case "dvdsub", "dvd_subtitle":
		return "dvd_subtitle"
	case "dvbsub", "dvb_subtitle":
		return "dvb_subtitle"
	case "ljpeg", "mjpeg":
		return "mjpeg"
	case "ac3_fixed", "ac3":
		return "ac3"
	case "prores_ks", "prores_aw", "prores":
		return "prores"
	case "mpeg2video", "mpeg2":
		return "mpeg2video"
	case "mpeg1video", "mpeg1":
		return "mpeg1video"
	default:
		return s
	}
}

func hasSevereProbeError(stderr string) bool {
	lower := strings.ToLower(stderr)
	return matchesAny(lower,
		"header error",
		"invalid data found when processing input",
		"error submitting packet to decoder",
		"could not find codec parameters",
		"decode error rate",
		"invalid qscale value",
	)
}

func hasSeverePlaybackError(stderr string) bool {
	lower := strings.ToLower(stderr)
	return matchesAny(lower,
		"failed to open file",
		"header error",
		"invalid data found",
		"error while decoding",
		"error submitting packet",
		"could not open codec",
		"unable to find a suitable",
		"decode error rate",
		"invalid qscale value",
	)
}
