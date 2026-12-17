package capabilities

import (
	"fmt"
	"strconv"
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
		return matchEncoderDecoderFlagToken(kind, entry.Flags, token)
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

func matchEncoderDecoderFlagToken(kind, entryFlags, token string) bool {
	lower := strings.ToLower(token)
	switch lower {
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

func extractFilterIO(description string) string {
	trimmed := strings.TrimSpace(description)
	if !strings.HasPrefix(trimmed, "(") {
		return ""
	}
	if end := strings.IndexByte(trimmed, ')'); end > 0 {
		return trimmed[:end+1]
	}
	return ""
}

func matchFilterFlagToken(entry model.CapabilityEntry, token string) bool {
	lower := strings.ToLower(token)
	filterIO := extractFilterIO(entry.Description)
	lowerIO := strings.ToLower(filterIO)

	// Raw FFmpeg filter I/O notation (e.g. V->V, A->A, |->V, V->|, AA->A, V->N).
	if strings.Contains(token, "->") {
		if decodedIO, ok := decodeFilterIO(strings.ToUpper(token)); ok {
			return strings.EqualFold(filterIO, decodedIO)
		}
		return strings.Contains(lowerIO, lower)
	}
	// Readable filter I/O keywords (Video, Audio, Source, Sink, Dynamic).
	switch lower {
	case "video", "v":
		return strings.Contains(lowerIO, "video")
	case "audio", "a":
		return strings.Contains(lowerIO, "audio")
	case "source":
		return strings.Contains(lowerIO, "source")
	case "sink":
		return strings.Contains(lowerIO, "sink")
	case "dynamic", "n":
		return strings.Contains(lowerIO, "dynamic")
	}
	if strings.Contains(token, ".") && flagPattern.MatchString(token) {
		decoded := decodeCapabilityFlags("filters", token)
		if decoded != "" && decoded != token {
			return matchDecodedAll(entry.Flags, decoded)
		}
	}
	// Compact filter capability flags (T, S, C, TS, TC, SC, TSC).
	if isAllLettersIn(token, "TSCtsc") && len(token) <= 3 {
		for _, ch := range strings.ToUpper(token) {
			switch ch {
			case 'T':
				if !hasFlagLabel(entry.Flags, "timeline") {
					return false
				}
			case 'S':
				if !hasFlagLabel(entry.Flags, "slice") {
					return false
				}
			case 'C':
				if !hasFlagLabel(entry.Flags, "command") {
					return false
				}
			}
		}
		return true
	}
	return hasFlagLabel(entry.Flags, lower) || strings.Contains(lowerIO, lower)
}

func matchFormatFlagToken(entryFlags, token string) bool {
	lower := strings.ToLower(token)
	switch lower {
	case "mux", "muxer", "muxing", "muxing supported":
		return hasExactFlagItem(entryFlags, "Muxing supported")
	case "demux", "demuxer", "demuxing", "demuxing supported":
		return hasExactFlagItem(entryFlags, "Demuxing supported")
	case "device", "is a device":
		return hasExactFlagItem(entryFlags, "Is a device")
	}
	if flagPattern.MatchString(token) {
		decoded := decodeCapabilityFlags("formats", token)
		if decoded != "" && decoded != token {
			return matchDecodedAll(entryFlags, decoded)
		}
	}
	return hasFlagLabel(entryFlags, lower)
}

func matchProtocolFlagToken(entryFlags, token string) bool {
	lower := strings.ToLower(token)
	if flagPattern.MatchString(token) {
		decoded := decodeCapabilityFlags("protocols", token)
		if decoded != "" && decoded != token {
			return matchDecodedAll(entryFlags, decoded)
		}
	}
	return hasFlagLabel(entryFlags, lower)
}

func matchPixelFormatFlagToken(entry model.CapabilityEntry, token string) bool {
	lower := strings.ToLower(token)
	fields := strings.Fields(entry.Description)
	nbComp, bpp, bitDepths := "", "", ""
	if len(fields) >= 1 {
		nbComp = fields[0]
	}
	if len(fields) >= 2 {
		bpp = fields[1]
	}
	if len(fields) >= 3 {
		bitDepths = strings.Join(fields[2:], " ")
	}

	// Explicit bit-depth pattern (e.g. 8-8-8, 10-10-10, 8-8-8-8, 5-6-5).
	if strings.Contains(lower, "-") && isBitDepthPattern(lower) {
		return strings.EqualFold(bitDepths, lower)
	}
	// <N>bit (e.g. 10bit, 16bit, 8bit) or plain integer (e.g. 10, 16).
	if num, ok := strings.CutSuffix(lower, "bit"); ok && isDigits(num) {
		return bitDepthsHasComponent(bitDepths, num)
	}
	if isDigits(lower) {
		return bitDepthsHasComponent(bitDepths, lower)
	}
	// <N>bpp (e.g. 12bpp, 24bpp).
	if num, ok := strings.CutSuffix(lower, "bpp"); ok && isDigits(num) {
		return bpp == num
	}
	// <N>ch / <N>c / <N>comp (e.g. 3ch, 4ch).
	for _, suffix := range []string{"comp", "ch", "c"} {
		if num, ok := strings.CutSuffix(lower, suffix); ok && isDigits(num) {
			return nbComp == num
		}
	}
	switch lower {
	case "hw", "hardware":
		return hasFlagLabel(entry.Flags, "hardware accelerated")
	case "palette", "paletted":
		return hasFlagLabel(entry.Flags, "paletted")
	}
	if strings.Contains(token, ".") && flagPattern.MatchString(token) {
		decoded := decodeCapabilityFlags("pixel_formats", token)
		if decoded != "" && decoded != token {
			return matchDecodedAll(entry.Flags, decoded)
		}
	}
	// Unpositioned single/compact letters: I, O, H, P, B (e.g. H, O, IO, IOH, IOB).
	if isAllLettersIn(token, "IOHPBiohpb") && len(token) <= 5 {
		for _, ch := range strings.ToUpper(token) {
			switch ch {
			case 'I':
				if !hasFlagLabel(entry.Flags, "supported input") {
					return false
				}
			case 'O':
				if !hasFlagLabel(entry.Flags, "supported output") {
					return false
				}
			case 'H':
				if !hasFlagLabel(entry.Flags, "hardware accelerated") {
					return false
				}
			case 'P':
				if !hasFlagLabel(entry.Flags, "paletted") {
					return false
				}
			case 'B':
				if !hasFlagLabel(entry.Flags, "bitstream") {
					return false
				}
			}
		}
		return true
	}
	return hasFlagLabel(entry.Flags, lower)
}

func matchSampleFormatFlagToken(entry model.CapabilityEntry, token string) bool {
	lower := strings.ToLower(token)
	depth := strings.TrimSpace(entry.Description)
	explained := strings.ToLower(explainSampleFormat(entry.Name, depth))

	if num, ok := strings.CutSuffix(lower, "bit"); ok && isDigits(num) {
		return depth == num
	}
	if isDigits(lower) {
		return depth == lower
	}
	// Guard "signed" from matching "unsigned".
	if lower == "signed" {
		return strings.Contains(explained, " signed ") || strings.HasPrefix(explained, "signed ") ||
			(strings.Contains(explained, "signed") && !strings.Contains(explained, "unsigned"))
	}
	return strings.Contains(explained, lower)
}

func matchChannelLayoutFlagToken(entry model.CapabilityEntry, token string) bool {
	lower := strings.ToLower(token)
	decomp := strings.TrimSpace(entry.Description)
	parts := strings.Split(decomp, "+")
	count := 0
	for _, p := range parts {
		if t := strings.TrimSpace(p); t != "" {
			count++
			if strings.EqualFold(t, token) {
				return true
			}
		}
	}
	if num, ok := strings.CutSuffix(lower, "ch"); ok && isDigits(num) {
		return strconv.Itoa(count) == num
	}
	if isDigits(lower) {
		return strconv.Itoa(count) == lower
	}
	explained := strings.ToLower(explainChannelLayout(decomp, fallbackChannelDescriptions))
	return strings.Contains(explained, lower)
}

func isAllLettersIn(s, allowed string) bool {
	if s == "" {
		return false
	}
	for i := 0; i < len(s); i++ {
		if strings.IndexByte(allowed, s[i]) < 0 {
			return false
		}
	}
	return true
}

func isDigits(s string) bool {
	if s == "" {
		return false
	}
	for i := 0; i < len(s); i++ {
		if s[i] < '0' || s[i] > '9' {
			return false
		}
	}
	return true
}

func isBitDepthPattern(s string) bool {
	parts := strings.Split(s, "-")
	if len(parts) < 2 {
		return false
	}
	for _, p := range parts {
		if !isDigits(p) {
			return false
		}
	}
	return true
}

func bitDepthsHasComponent(bitDepths, target string) bool {
	if bitDepths == "" || target == "" {
		return false
	}
	for part := range strings.SplitSeq(bitDepths, "-") {
		if strings.TrimSpace(part) == target {
			return true
		}
	}
	return false
}
