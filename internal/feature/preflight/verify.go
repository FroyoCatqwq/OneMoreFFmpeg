package preflight

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"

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
	var probedStreams []ffprobeStream

	// 1. ffprobe demux + stream codec family + readable frame/packet verification.
	if ffprobe != "" {
		probeArgs := []string{
			"-hide_banner", "-v", "error",
			"-show_entries", "format=format_name,nb_streams:stream=index,codec_type,codec_name,width,height,sample_rate,channels,nb_read_frames,nb_frames,nb_read_packets:stream_disposition=attached_pic",
			"-count_frames", "-count_packets",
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
		streams, errMsg := validateFFprobeStreams(probeRes.Stdout, primaryEncoders, primaryMediaTypes, declared)
		if errMsg != "" {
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
		probedStreams = streams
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
	if attachedPic && hasImage && !hasVideo {
		picArgs := []string{"-hide_banner", "-v", "error", "-xerror", "-i", outPath, "-map", "0:v:0", "-frames:v", "1", "-f", "null", "-"}
		picRes, picErr := runner.Run(ffexec.WithCommandPhase(ctx, "decode_cover"), ffmpeg, picArgs...)
		totalMs += picRes.DurationMs
		if picErr != nil || picRes.ExitCode != 0 {
			return verifyResult{
				OK:          false,
				Stage:       "decode",
				Reason:      ReasonFormatIncompatible,
				Hint:        "Audio stream decoded, but embedded cover art (attached_pic) image stream failed decode verification.",
				CommandLine: ffexec.FormatCommand(ffmpeg, picArgs),
				Stderr:      picRes.Stderr,
				DurationMs:  totalMs,
			}
		}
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
	}

	// 4. Optional headless ffplay playback verification (--verify-play).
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

	audioOnly := hasAudio && !hasVideo && !hasImage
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
		return verifyResult{OK: true, DurationMs: res.DurationMs}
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
	return verifyResult{OK: true, DurationMs: res.DurationMs}
}

// verifySubtitleBurnIn renders a synthetic text (SRT/ASS/VTT via libass) or
// bitmap (HDMV PGS / DVD dvdsub / DVB dvbsub via overlay) subtitle onto video
// frames and proves via PSNR against a clean reference that subtitle pixels
// genuinely appeared on the output picture.
func (r *Runner) verifySubtitleBurnIn(
	ctx context.Context,
	ffmpeg, tmpDir, tag, videoEnc string,
	spec resolvedFormat,
	profile encoderProbeProfile,
	sub syntheticSubtitle,
	declared declaredCatalog,
	opts Options,
) verifyResult {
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
	}

	return verifyResult{OK: true, DurationMs: totalMs}
}

func checkDecodedVideoSignal(stderr string) string {
	if hasAllBlackDuration(stderr, 0.28) {
		return "Decoded video stream rendered as solid black frames (no valid picture output)."
	}
	return ""
}

func checkDecodedAudioSignal(stderr string, allowQuietIntro bool) string {
	// FFmpeg may reinitialize the filtergraph once after stream start, emitting
	// an initial `n_samples: 0` before the real decoded summary. Use the max
	// reported sample count and max volume across all volumedetect blocks.
	if matches := volNSamplesPattern.FindAllStringSubmatch(stderr, -1); len(matches) > 0 {
		maxSamples := -1
		for _, m := range matches {
			if n, err := strconv.Atoi(m[1]); err == nil && n > maxSamples {
				maxSamples = n
			}
		}
		if maxSamples == 0 {
			return "Decoded audio stream produced 0 samples (no audible output)."
		}
	}
	if !allowQuietIntro {
		if matches := volMaxVolumePattern.FindAllStringSubmatch(stderr, -1); len(matches) > 0 {
			bestDB := -999.0
			found := false
			for _, m := range matches {
				if db, err := strconv.ParseFloat(m[1], 64); err == nil {
					if !found || db > bestDB {
						bestDB = db
						found = true
					}
				}
			}
			if found && bestDB <= -60.0 {
				return fmt.Sprintf("Decoded audio stream is silent (max_volume=%.1f dB <= -60 dB; expected audible signal).", bestDB)
			}
		}
	}
	return ""
}

func hasAllBlackDuration(stderr string, thresholdSec float64) bool {
	for _, m := range blackDurPattern.FindAllStringSubmatch(stderr, -1) {
		if dur, err := strconv.ParseFloat(m[1], 64); err == nil && dur >= thresholdSec {
			return true
		}
	}
	return false
}

func isPSNRIdentical(stderr string) bool {
	matches := psnrAvgPattern.FindAllStringSubmatch(stderr, -1)
	if len(matches) == 0 {
		return false
	}
	last := strings.ToLower(strings.TrimSpace(matches[len(matches)-1][1]))
	return last == "inf"
}

func resolveProbedSubtitleCodec(streams []ffprobeStream, encoders, mediaTypes []string, declared declaredCatalog) string {
	for _, st := range streams {
		if st.CodecType == "subtitle" && st.CodecName != "" {
			return st.CodecName
		}
	}
	for i, mt := range mediaTypes {
		if mt == "subtitle" && i < len(encoders) {
			return declared.encoderCodecFamily(encoders[i])
		}
	}
	return ""
}

func validateFFprobeStreams(rawJSON string, encoders, mediaTypes []string, declared declaredCatalog) ([]ffprobeStream, string) {
	trimmed := strings.TrimSpace(rawJSON)
	if trimmed == "" {
		return nil, "ffprobe produced empty output while verifying muxed file."
	}
	var parsed ffprobeJSON
	if err := json.Unmarshal([]byte(trimmed), &parsed); err != nil {
		return nil, "ffprobe returned invalid JSON while verifying muxed file."
	}
	if len(parsed.Streams) < len(encoders) {
		return parsed.Streams, fmt.Sprintf("ffprobe found %d stream(s), expected at least %d.", len(parsed.Streams), len(encoders))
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
			switch wantType {
			case "video":
				if !streamHasReadableFrames(st) {
					return parsed.Streams, fmt.Sprintf("ffprobe demuxed video stream (%s) with 0 readable frames (corrupt or undecodable output).", st.CodecName)
				}
				if st.Width <= 0 || st.Height <= 0 {
					return parsed.Streams, fmt.Sprintf("ffprobe demuxed video stream (%s) with invalid dimensions %dx%d.", st.CodecName, st.Width, st.Height)
				}
			case "audio":
				if !streamHasReadableFrames(st) {
					return parsed.Streams, fmt.Sprintf("ffprobe demuxed audio stream (%s) with 0 readable frames (corrupt or undecodable output).", st.CodecName)
				}
			case "subtitle":
				if isBitmapSubtitleCodec(st.CodecName) && !streamHasReadablePackets(st) {
					return parsed.Streams, fmt.Sprintf("ffprobe demuxed bitmap subtitle stream (%s) with 0 readable packets.", st.CodecName)
				}
			}
			matched = true
			break
		}
		if !matched {
			if len(seenNames) > 0 {
				return parsed.Streams, fmt.Sprintf("container remapped/corrupted %s encoder %q (expected codec %q, ffprobe read %s); output is not genuinely compatible.",
					mtype, enc, wantFamily, strings.Join(seenNames, ","))
			}
			return parsed.Streams, fmt.Sprintf("ffprobe found no playable %s stream for encoder %q in muxed output.", mtype, enc)
		}
	}
	return parsed.Streams, ""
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

func streamHasReadablePackets(st ffprobeStream) bool {
	for _, raw := range []string{st.NbReadPackets, st.NbReadFrames, st.NbFrames} {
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
	case "pgs", "pgssub", "hdmv_pgs_subtitle":
		return "hdmv_pgs_subtitle"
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
		"un-supported bit-depth",
		"unsupported bit-depth",
		"unsupported bit depth",
		"failed to update decoder",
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
		"un-supported bit-depth",
		"unsupported bit-depth",
		"unsupported bit depth",
		"failed to update decoder",
	)
}
