package capabilities

import (
	"fmt"
	"strings"

	apperrors "github.com/FroyoCatqwq/OneMoreFFmpeg/internal/core/errors"
	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/core/model"
)

// SupportsFlagsFilter reports whether kind has filterable flags or structured
// attributes (e.g. filter I/O topology, pixel bit depths, sample format traits).
func SupportsFlagsFilter(kind string) bool {
	canonical, ok := ResolveCapabilityKind(kind)
	if !ok {
		return false
	}
	switch canonical {
	case "hwaccels", "bsfs", "buildconf":
		return false
	default:
		return true
	}
}

// ValidateFlagsFilter rejects --flags on capability kinds that have no flag or
// attribute columns (hwaccels, bsfs, buildconf) and rejects malformed
// comma-separated expressions containing empty tokens (e.g. "Video,,Timeline",
// ",Video", "Video,") with OMF-E7001.
func ValidateFlagsFilter(kind, flagsFilter string) error {
	if flagsFilter == "" {
		return nil
	}
	canonical, ok := ResolveCapabilityKind(kind)
	if !ok {
		canonical = kind
	}
	if ok && !SupportsFlagsFilter(canonical) {
		return apperrors.New(apperrors.E7001,
			fmt.Sprintf("--flags is not supported for %s (this list has no flag attributes; use --match instead)", canonical)).
			WithDetails(map[string]any{"kind": canonical, "flags": strings.TrimSpace(flagsFilter)})
	}
	if strings.TrimSpace(flagsFilter) == "" {
		return apperrors.New(apperrors.E7001, "--flags must not be empty or whitespace-only").
			WithDetails(map[string]any{"kind": canonical, "flags": flagsFilter})
	}
	for part := range strings.SplitSeq(flagsFilter, ",") {
		if strings.TrimSpace(part) == "" {
			return apperrors.New(apperrors.E7001, "--flags contains an empty comma-separated token (remove leading, trailing, or repeated commas)").
				WithDetails(map[string]any{"kind": canonical, "flags": flagsFilter})
		}
	}
	return nil
}

// matchesEntryFlagFilter applies comma-separated AND flag filtering across all
// flaggable capability kinds, supporting readable labels, positional FFmpeg
// flag codes, single-letter shorthands, filter I/O topologies, pixel format
// bit-depth/component attributes, sample format traits, and channel layout traits.
func matchesEntryFlagFilter(kind string, entry model.CapabilityEntry, flagsFilter string) bool {
	trimmed := strings.TrimSpace(flagsFilter)
	if trimmed == "" {
		return true
	}
	canonical, ok := ResolveCapabilityKind(kind)
	if ok {
		kind = canonical
	}
	tokens := splitFlagFilterTokens(trimmed)
	if len(tokens) == 0 {
		return true
	}
	for _, tok := range tokens {
		if !matchSingleFlagToken(kind, entry, tok) {
			return false
		}
	}
	return true
}

func splitFlagFilterTokens(raw string) []string {
	var out []string
	for part := range strings.SplitSeq(raw, ",") {
		if t := strings.TrimSpace(part); t != "" {
			out = append(out, t)
		}
	}
	return out
}

func matchSingleFlagToken(kind string, entry model.CapabilityEntry, token string) bool {
	switch kind {
	case "encoders", "decoders":
		return matchEncoderDecoderFlagToken(kind, entry, token)
	case "codecs":
		return matchCodecFlagToken(entry.Flags, token)
	case "filters":
		return matchFilterFlagToken(entry, token)
	case "formats", "muxers", "demuxers", "devices":
		return matchFormatFlagToken(entry.Flags, token)
	case "protocols":
		return matchProtocolFlagToken(entry.Flags, token)
	case "pixel_formats":
		return matchPixelFormatFlagToken(entry, token)
	case "sample_formats":
		return matchSampleFormatFlagToken(entry, token)
	case "channel_layouts":
		return matchChannelLayoutFlagToken(entry, token)
	default:
		return strings.Contains(strings.ToLower(entry.Flags), strings.ToLower(token))
	}
}

func hasFlagLabel(entryFlags, needle string) bool {
	return strings.Contains(strings.ToLower(entryFlags), strings.ToLower(needle))
}

func hasExactFlagItem(entryFlags, needle string) bool {
	lowerNeedle := strings.ToLower(strings.TrimSpace(needle))
	for item := range strings.SplitSeq(entryFlags, ",") {
		if strings.ToLower(strings.TrimSpace(item)) == lowerNeedle {
			return true
		}
	}
	return false
}

func matchDecodedAll(entryFlags, decoded string) bool {
	matchedAny := false
	for part := range strings.SplitSeq(decoded, ",") {
		label := strings.TrimSpace(part)
		if label == "" {
			continue
		}
		matchedAny = true
		if !hasExactFlagItem(entryFlags, label) {
			return false
		}
	}
	return matchedAny
}

func matchEncoderDecoderFlagToken(kind string, entry model.CapabilityEntry, token string) bool {
	entryFlags := entry.Flags
	lower := strings.ToLower(token)
	switch lower {
	case "hardware", "hw", "hwaccel":
		return model.ClassifyCapabilityHardware(kind, entry.Name, entryFlags) == model.HardwareClassHardware
	case "software", "sw", "cpu":
		return model.ClassifyCapabilityHardware(kind, entry.Name, entryFlags) == model.HardwareClassSoftware
	case "dr1":
		return hasFlagLabel(entryFlags, "direct rendering")
	case "horiz", "draw_horiz_band":
		return hasFlagLabel(entryFlags, "draw_horiz_band")
	}
	if strings.Contains(token, ".") && flagPattern.MatchString(token) {
		decoded := decodeCapabilityFlags(kind, token)
		if decoded != "" && decoded != token {
			return matchDecodedAll(entryFlags, decoded)
		}
	}
	// Single-letter or compact uppercase shorthand (e.g. V, A, F, S, X, B, D, VF, VFD).
	if isAllLettersIn(token, "VASDFXBDvasdfxbd") && len(token) <= 6 {
		if len(token) == 1 {
			switch strings.ToUpper(token) {
			case "V":
				return hasExactFlagItem(entryFlags, "Video")
			case "A":
				return hasExactFlagItem(entryFlags, "Audio")
			case "S":
				return hasExactFlagItem(entryFlags, "Subtitle") || hasFlagLabel(entryFlags, "slice-level multithreading")
			case "D":
				return hasExactFlagItem(entryFlags, "Data") || hasFlagLabel(entryFlags, "direct rendering")
			case "F":
				return hasFlagLabel(entryFlags, "frame-level multithreading")
			case "X":
				return hasFlagLabel(entryFlags, "experimental")
			case "B":
				return hasFlagLabel(entryFlags, "draw_horiz_band")
			}
		}
		if matchCompactEncoderLetters(entryFlags, strings.ToUpper(token)) {
			return true
		}
	}
	return hasFlagLabel(entryFlags, lower)
}

func matchCompactEncoderLetters(entryFlags, upper string) bool {
	for i := 0; i < len(upper); i++ {
		ch := upper[i]
		var ok bool
		switch ch {
		case 'V':
			ok = hasExactFlagItem(entryFlags, "Video")
		case 'A':
			ok = hasExactFlagItem(entryFlags, "Audio")
		case 'F':
			ok = hasFlagLabel(entryFlags, "frame-level multithreading")
		case 'X':
			ok = hasFlagLabel(entryFlags, "experimental")
		case 'B':
			ok = hasFlagLabel(entryFlags, "draw_horiz_band")
		case 'S':
			if i == 0 {
				ok = hasExactFlagItem(entryFlags, "Subtitle") || hasFlagLabel(entryFlags, "slice-level multithreading")
			} else {
				ok = hasFlagLabel(entryFlags, "slice-level multithreading")
			}
		case 'D':
			if i == 0 {
				ok = hasExactFlagItem(entryFlags, "Data") || hasFlagLabel(entryFlags, "direct rendering")
			} else {
				ok = hasFlagLabel(entryFlags, "direct rendering")
			}
		}
		if !ok {
			return false
		}
	}
	return len(upper) > 0
}

func matchCodecFlagToken(entryFlags, token string) bool {
	lower := strings.ToLower(token)
	switch lower {
	case "decode", "decoder":
		return hasFlagLabel(entryFlags, "decoding supported")
	case "encode", "encoder":
		return hasFlagLabel(entryFlags, "encoding supported")
	}
	if strings.Contains(token, ".") && flagPattern.MatchString(token) {
		decoded := decodeCapabilityFlags("codecs", token)
		if decoded != "" && decoded != token {
			return matchDecodedAll(entryFlags, decoded)
		}
	}
	if isAllLettersIn(token, "DEVASDTILdevasdtil") && len(token) <= 6 {
		upper := strings.ToUpper(token)
		if len(upper) == 1 {
			switch upper {
			case "D":
				return hasFlagLabel(entryFlags, "decoding supported") || hasFlagLabel(entryFlags, "data codec")
			case "E":
				return hasFlagLabel(entryFlags, "encoding supported")
			case "V":
				return hasFlagLabel(entryFlags, "video codec")
			case "A":
				return hasFlagLabel(entryFlags, "audio codec")
			case "S":
				return hasFlagLabel(entryFlags, "subtitle codec") || hasFlagLabel(entryFlags, "lossless compression")
			case "T":
				return hasFlagLabel(entryFlags, "attachment codec")
			case "I":
				return hasFlagLabel(entryFlags, "intra frame-only")
			case "L":
				return hasFlagLabel(entryFlags, "lossy compression")
			}
		}
		if matchCompactCodecLetters(entryFlags, upper) {
			return true
		}
	}
	return hasFlagLabel(entryFlags, lower)
}

func matchCompactCodecLetters(entryFlags, upper string) bool {
	for i := 0; i < len(upper); i++ {
		var ok bool
		switch upper[i] {
		case 'D':
			if i == 0 {
				ok = hasFlagLabel(entryFlags, "decoding supported")
			} else {
				ok = hasFlagLabel(entryFlags, "decoding supported") || hasFlagLabel(entryFlags, "data codec")
			}
		case 'E':
			ok = hasFlagLabel(entryFlags, "encoding supported")
		case 'V':
			ok = hasFlagLabel(entryFlags, "video codec")
		case 'A':
			ok = hasFlagLabel(entryFlags, "audio codec")
		case 'T':
			ok = hasFlagLabel(entryFlags, "attachment codec")
		case 'I':
			ok = hasFlagLabel(entryFlags, "intra frame-only")
		case 'L':
			ok = hasFlagLabel(entryFlags, "lossy compression")
		case 'S':
			if i > 0 && (upper[i-1] == 'L' || upper[i-1] == 'I' || strings.ContainsAny(upper[:i], "VA")) {
				ok = hasFlagLabel(entryFlags, "lossless compression")
			} else {
				ok = hasFlagLabel(entryFlags, "subtitle codec") || hasFlagLabel(entryFlags, "lossless compression")
			}
		}
		if !ok {
			return false
		}
	}
	return len(upper) > 0
}
