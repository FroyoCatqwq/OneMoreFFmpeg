package preflight

import (
	"encoding/json"
	"fmt"
	"strconv"
	"strings"
)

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
