package capabilities

import (
	"strconv"
	"strings"

	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/core/model"
)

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
	// Readable filter I/O and hardware keywords (Video, Audio, Source, Sink, Dynamic, Hardware, Software).
	switch lower {
	case "hardware", "hw", "hwaccel":
		return model.ClassifyCapabilityHardware("filters", entry.Name, entry.Flags) == model.HardwareClassHardware
	case "software", "sw", "cpu":
		return model.ClassifyCapabilityHardware("filters", entry.Name, entry.Flags) == model.HardwareClassSoftware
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
	lower := strings.ToLower(strings.TrimSpace(token))
	switch lower {
	case "input", "in", "i":
		return hasExactFlagItem(entryFlags, "Input")
	case "output", "out", "o":
		return hasExactFlagItem(entryFlags, "Output")
	case "io", "oi", "both", "input+output":
		return hasExactFlagItem(entryFlags, "Input") && hasExactFlagItem(entryFlags, "Output")
	}
	if len(token) <= 2 && isAllLettersIn(token, "IOio.") {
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
	case "hw", "hardware", "hwaccel":
		return model.ClassifyCapabilityHardware("pixel_formats", entry.Name, entry.Flags) == model.HardwareClassHardware
	case "sw", "software", "cpu":
		return model.ClassifyCapabilityHardware("pixel_formats", entry.Name, entry.Flags) == model.HardwareClassSoftware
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
	explained := strings.ToLower(model.ExplainSampleFormat(entry.Name, depth))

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
	explained := strings.ToLower(model.ExplainChannelLayout(decomp, nil))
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
