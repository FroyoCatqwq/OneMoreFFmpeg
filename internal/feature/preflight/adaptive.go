package preflight

import (
	"context"
	"fmt"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/feature/capabilities"
)

var (
	stderrSizePattern       = regexp.MustCompile(`\b(\d{2,4}x\d{2,4})\b`)
	stderrSampleRatePattern = regexp.MustCompile(`\b(8000|11025|12000|16000|22050|24000|32000|44100|48000)\s*(?:hz|khz)?\b`)
	stderrKHzPattern        = regexp.MustCompile(`\b(\d+)\s*khz\b`)
	stderrBitratePattern    = regexp.MustCompile(`(?i)\b(\d+(?:\.\d+)?)\s*(kbps|kbit/s|k|mbps|mbit/s|m|bps)\b`)
	stderrRawBpsPattern     = regexp.MustCompile(`\b(4750|5150|5300|5900|6300|6600|6700|7400|7950|8000|10200|12200|13000|13330|15200|16000|24000|32000|48000|64000|96000|128000|192000|256000|320000|384000)\b`)
)

// deriveRetryProfileFromFailure inspects FFmpeg stderr (and optionally
// `-h encoder=<name>`) when an initial probe fails due to codec parameter
// constraints, returning an adapted profile for one automatic retry.
func (r *Runner) deriveRetryProfileFromFailure(
	ctx context.Context,
	opts Options,
	enc, mediaType, stderr string,
	prev encoderProbeProfile,
) (encoderProbeProfile, bool) {
	lower := strings.ToLower(stderr)
	next := prev
	var notes []string
	changed := false

	// 1. Bitmap subtitle constraint.
	if mediaType == "subtitle" && !prev.BitmapSubtitle && strings.Contains(lower, "bitmap to bitmap") {
		next.BitmapSubtitle = true
		notes = append(notes, "bitmap subtitle input stream")
		changed = true
	}

	// 2. Video/image dimensions suggested in stderr (e.g. "Valid sizes are 176x144, 352x288").
	if (mediaType == "video" || mediaType == "image") &&
		(strings.Contains(lower, "size") || strings.Contains(lower, "dimension") || strings.Contains(lower, "width") || strings.Contains(lower, "height")) {
		for _, m := range stderrSizePattern.FindAllStringSubmatch(stderr, -1) {
			candidate := m[1]
			if candidate != "256x256" && candidate != prev.VideoSize {
				next.VideoSize = candidate
				notes = append(notes, "size="+candidate)
				changed = true
				break
			}
		}
	}

	// 2b. Video frame rate constraint in stderr (e.g. MPEG-1/2 or H.261/H.263 non-standard fps).
	if (mediaType == "video" || mediaType == "image") &&
		(strings.Contains(lower, "fps") || strings.Contains(lower, "frame rate") || strings.Contains(lower, "framerate")) &&
		prev.VideoRate != "25" {
		next.VideoRate = "25"
		notes = append(notes, "rate=25")
		changed = true
	}

	// 3. Audio sample rate & mono constraints from stderr.
	if mediaType == "audio" {
		if strings.Contains(lower, "sample rate") || strings.Contains(lower, "hz") {
			if m := stderrKHzPattern.FindStringSubmatch(lower); len(m) == 2 {
				if khz, err := strconv.Atoi(m[1]); err == nil && khz > 0 {
					sr := khz * 1000
					if sr != prev.SampleRate && sr != 48000 {
						next.SampleRate = sr
						notes = append(notes, fmt.Sprintf("sample_rate=%dHz", sr))
						changed = true
					}
				}
			}
			if !changed {
				for _, m := range stderrSampleRatePattern.FindAllStringSubmatch(lower, -1) {
					if sr, err := strconv.Atoi(m[1]); err == nil && sr != 48000 && sr != prev.SampleRate {
						next.SampleRate = sr
						notes = append(notes, fmt.Sprintf("sample_rate=%dHz", sr))
						changed = true
						break
					}
				}
			}
		}
		if (strings.Contains(lower, "mono") || strings.Contains(lower, "1 channel") || strings.Contains(lower, "channel layout")) &&
			prev.ChannelLayout != "mono" {
			next.ChannelLayout = "mono"
			notes = append(notes, "layout=mono")
			changed = true
		}
	}

	// 3b. Audio/video bitrate constraints from stderr (e.g. "Bitrate 128000 is not allowed, valid bitrates are 12.2k...").
	if strings.Contains(lower, "bitrate") || strings.Contains(lower, "bit_rate") || strings.Contains(lower, "bit rate") {
		if br := extractBitrateHintFromStderr(stderr); br != "" {
			if mediaType == "audio" && br != prev.AudioBitrate {
				next.AudioBitrate = br
				notes = append(notes, "audio_bitrate="+br)
				changed = true
			} else if (mediaType == "video" || mediaType == "image") && br != prev.VideoBitrate {
				next.VideoBitrate = br
				notes = append(notes, "video_bitrate="+br)
				changed = true
			}
		} else if mediaType == "audio" && prev.AudioBitrate == "" {
			next.AudioBitrate = "64k"
			notes = append(notes, "audio_bitrate=64k")
			changed = true
		} else if mediaType == "video" && prev.VideoBitrate == "" {
			next.VideoBitrate = "1M"
			notes = append(notes, "video_bitrate=1M")
			changed = true
		}
	}

	// 4. Pixel format, color space/range, bit depth, or strict_std_compliance constraints from stderr.
	if strings.Contains(lower, "only support rgba") && prev.PixelFormat != "rgba" {
		next.PixelFormat = "rgba"
		notes = append(notes, "pix_fmt=rgba")
		changed = true
	}
	if (strings.Contains(lower, "10-bit") || strings.Contains(lower, "10bit") || strings.Contains(lower, "yuv420p10")) &&
		prev.PixelFormat != "yuv420p10le" {
		next.PixelFormat = "yuv420p10le"
		notes = append(notes, "pix_fmt=yuv420p10le")
		changed = true
	}
	if (strings.Contains(lower, "color space") || strings.Contains(lower, "colorspace") || strings.Contains(lower, "color_primaries") || strings.Contains(lower, "color_trc")) &&
		prev.ColorSpace == "" {
		next.ColorSpace = "bt709"
		next.ColorPrimaries = "bt709"
		next.ColorTrc = "bt709"
		next.ColorRange = "tv"
		notes = append(notes, "colorspace=bt709")
		changed = true
	}
	if (strings.Contains(lower, "full range") || strings.Contains(lower, "color range") || strings.Contains(lower, "yuvj")) &&
		prev.ColorRange != "pc" {
		next.ColorRange = "pc"
		if prev.PixelFormat == "" {
			next.PixelFormat = "yuvj420p"
			notes = append(notes, "pix_fmt=yuvj420p")
		}
		notes = append(notes, "color_range=pc")
		changed = true
	}
	if strings.Contains(lower, "strict_std_compliance") && !slices.Contains(prev.ExtraOutputArgs, "unofficial") {
		next.ExtraOutputArgs = append(slices.Clone(prev.ExtraOutputArgs), "-strict", "unofficial")
		notes = append(notes, "-strict unofficial")
		changed = true
	}

	// 5. Fallback: inspect `-h encoder=<enc>` via capabilities for supported
	// pixel formats / sample rates / channel layouts when stderr hints parameter
	// rejection without listing a value explicitly.
	if !changed && !isHardwareEncoder(enc) &&
		(strings.Contains(lower, "error while opening encoder") ||
			strings.Contains(lower, "not supported by the encoder") ||
			strings.Contains(lower, "incompatible pixel format") ||
			strings.Contains(lower, "unsupported pixel format") ||
			strings.Contains(lower, "pixel format") ||
			strings.Contains(lower, "color space") ||
			strings.Contains(lower, "specified sample rate") ||
			strings.Contains(lower, "specified channel layout")) {
		if helpProf, helpNotes, ok := r.profileFromEncoderHelp(ctx, opts, enc, mediaType, prev); ok {
			next = helpProf
			notes = append(notes, helpNotes...)
			changed = true
		}
	}

	if !changed {
		return prev, false
	}
	next.Note = "requires specific parameters: " + strings.Join(notes, ", ")
	return next, true
}

func (r *Runner) profileFromEncoderHelp(
	ctx context.Context,
	opts Options,
	enc, mediaType string,
	prev encoderProbeProfile,
) (encoderProbeProfile, []string, bool) {
	collector := r.Collector
	if collector == nil {
		collector = capabilities.New()
	}
	help, err := collector.CollectHelp(ctx, capabilities.Options{
		Installation: opts.Installation,
		NoCache:      opts.NoCache,
		Refresh:      opts.Refresh,
		CacheDir:     opts.CacheDir,
	}, "encoder="+enc)
	if err != nil || !help.Found {
		return prev, nil, false
	}

	next := prev
	var notes []string
	changed := false
	text := help.Summary + "\n" + help.Raw
	for line := range strings.SplitSeq(strings.ReplaceAll(text, "\r\n", "\n"), "\n") {
		trimmed := strings.TrimSpace(line)
		lower := strings.ToLower(trimmed)
		switch {
		case (mediaType == "video" || mediaType == "image") && strings.HasPrefix(lower, "supported pixel formats:"):
			rest := strings.TrimSpace(trimmed[len("supported pixel formats:"):])
			for _, pf := range strings.Fields(rest) {
				if isHardwareOnlyPixFmt(pf) {
					continue
				}
				if pf != prev.PixelFormat {
					next.PixelFormat = pf
					notes = append(notes, "pix_fmt="+pf)
					changed = true
					break
				}
			}
		case (mediaType == "video" || mediaType == "image") && strings.HasPrefix(lower, "supported framerates:"):
			rest := strings.TrimSpace(trimmed[len("supported framerates:"):])
			if fields := strings.Fields(rest); len(fields) > 0 && fields[0] != prev.VideoRate {
				next.VideoRate = fields[0]
				notes = append(notes, "rate="+fields[0])
				changed = true
			}
		case mediaType == "audio" && strings.HasPrefix(lower, "supported sample rates:"):
			rest := strings.TrimSpace(trimmed[len("supported sample rates:"):])
			for _, tok := range strings.Fields(rest) {
				if sr, err := strconv.Atoi(tok); err == nil && sr > 0 && sr != 48000 && sr != prev.SampleRate {
					next.SampleRate = sr
					notes = append(notes, fmt.Sprintf("sample_rate=%dHz", sr))
					changed = true
					break
				}
			}
		case mediaType == "audio" && strings.HasPrefix(lower, "supported channel layouts:"):
			rest := strings.TrimSpace(trimmed[len("supported channel layouts:"):])
			if fields := strings.Fields(rest); len(fields) > 0 && fields[0] != prev.ChannelLayout {
				next.ChannelLayout = fields[0]
				notes = append(notes, "layout="+fields[0])
				changed = true
			}
		}
	}
	return next, notes, changed
}

func isHardwareOnlyPixFmt(pf string) bool {
	switch strings.ToLower(strings.TrimSpace(pf)) {
	case "cuda", "vaapi", "vulkan", "qsv", "d3d11", "d3d12", "dxva2_vld",
		"drm_prime", "opencl", "vdpau", "videotoolbox_vld", "mediacodec", "mmal", "amf_surface":
		return true
	default:
		return false
	}
}

// isNativeFormatOnlyAudioFailure detects encoders (such as DSD) whose input
// format cannot be converted from synthetic PCM via libswresample.
func isNativeFormatOnlyAudioFailure(stderr string) bool {
	lower := strings.ToLower(stderr)
	return strings.Contains(lower, "conversion to dsd is not supported")
}

func extractBitrateHintFromStderr(stderr string) string {
	// Prefer explicit valid/supported/allowed lines first so we don't pick the
	// rejected bitrate mentioned at the start of the error message.
	for line := range strings.SplitSeq(strings.ReplaceAll(stderr, "\r\n", "\n"), "\n") {
		lower := strings.ToLower(line)
		if !strings.Contains(lower, "valid") && !strings.Contains(lower, "supported") &&
			!strings.Contains(lower, "allowed") && !strings.Contains(lower, "must be") &&
			!strings.Contains(lower, "use ") {
			continue
		}
		if br := parseFirstBitrateToken(line); br != "" {
			return br
		}
	}
	return parseFirstBitrateToken(stderr)
}

func parseFirstBitrateToken(text string) string {
	if matches := stderrBitratePattern.FindAllStringSubmatch(text, -1); len(matches) > 0 {
		last := matches[len(matches)-1]
		num := last[1]
		unit := strings.ToLower(last[2])
		switch {
		case strings.HasPrefix(unit, "m"):
			return num + "M"
		case strings.HasPrefix(unit, "k"):
			return num + "k"
		default:
			return num
		}
	}
	if matches := stderrRawBpsPattern.FindAllStringSubmatch(text, -1); len(matches) > 0 {
		return matches[len(matches)-1][1]
	}
	return ""
}
