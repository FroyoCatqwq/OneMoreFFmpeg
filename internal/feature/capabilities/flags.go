package capabilities

import "strings"

// decodeCapabilityFlags translates FFmpeg's compact single-letter capability
// flag column into complete, human-readable labels matching FFmpeg's official
// legends. Dots ('.') are omitted; unknown non-dot letters are preserved so
// future FFmpeg releases never lose information.
func decodeCapabilityFlags(kind, raw string) string {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return ""
	}
	var labels []string
	switch kind {
	case "encoders", "decoders":
		labels = decodeEncoderDecoderFlags(trimmed)
	case "codecs":
		labels = decodeCodecsFlags(trimmed)
	case "filters":
		labels = decodeFilterFlags(trimmed)
	case "formats", "muxers", "demuxers", "devices":
		labels = decodeFormatFlags(trimmed)
	case "pixel_formats":
		labels = decodePixelFormatFlags(trimmed)
	case "protocols":
		labels = decodeProtocolFlags(trimmed)
	default:
		return trimmed
	}
	return strings.Join(labels, ", ")
}

func decodeEncoderDecoderFlags(raw string) []string {
	var out []string
	for i := 0; i < len(raw); i++ {
		ch := raw[i]
		if ch == '.' {
			continue
		}
		switch i {
		case 0:
			switch ch {
			case 'V':
				out = append(out, "Video")
			case 'A':
				out = append(out, "Audio")
			case 'S':
				out = append(out, "Subtitle")
			case 'D':
				out = append(out, "Data")
			default:
				out = append(out, string(ch))
			}
		case 1:
			if ch == 'F' {
				out = append(out, "Frame-level multithreading")
			} else {
				out = append(out, string(ch))
			}
		case 2:
			if ch == 'S' {
				out = append(out, "Slice-level multithreading")
			} else {
				out = append(out, string(ch))
			}
		case 3:
			if ch == 'X' {
				out = append(out, "Codec is experimental")
			} else {
				out = append(out, string(ch))
			}
		case 4:
			if ch == 'B' {
				out = append(out, "Supports draw_horiz_band")
			} else {
				out = append(out, string(ch))
			}
		case 5:
			if ch == 'D' {
				out = append(out, "Supports direct rendering method 1")
			} else {
				out = append(out, string(ch))
			}
		default:
			out = append(out, string(ch))
		}
	}
	return out
}

func decodeCodecsFlags(raw string) []string {
	var out []string
	for i := 0; i < len(raw); i++ {
		ch := raw[i]
		if ch == '.' {
			continue
		}
		switch i {
		case 0:
			if ch == 'D' {
				out = append(out, "Decoding supported")
			} else {
				out = append(out, string(ch))
			}
		case 1:
			if ch == 'E' {
				out = append(out, "Encoding supported")
			} else {
				out = append(out, string(ch))
			}
		case 2:
			switch ch {
			case 'V':
				out = append(out, "Video codec")
			case 'A':
				out = append(out, "Audio codec")
			case 'S':
				out = append(out, "Subtitle codec")
			case 'D':
				out = append(out, "Data codec")
			case 'T':
				out = append(out, "Attachment codec")
			default:
				out = append(out, string(ch))
			}
		case 3:
			if ch == 'I' {
				out = append(out, "Intra frame-only codec")
			} else {
				out = append(out, string(ch))
			}
		case 4:
			if ch == 'L' {
				out = append(out, "Lossy compression")
			} else {
				out = append(out, string(ch))
			}
		case 5:
			if ch == 'S' {
				out = append(out, "Lossless compression")
			} else {
				out = append(out, string(ch))
			}
		default:
			out = append(out, string(ch))
		}
	}
	return out
}

func decodeFilterFlags(raw string) []string {
	var out []string
	for i := 0; i < len(raw); i++ {
		ch := raw[i]
		if ch == '.' {
			continue
		}
		switch i {
		case 0:
			if ch == 'T' {
				out = append(out, "Timeline support")
			} else {
				out = append(out, string(ch))
			}
		case 1:
			if ch == 'S' {
				out = append(out, "Slice threading")
			} else {
				out = append(out, string(ch))
			}
		case 2:
			if ch == 'C' {
				out = append(out, "Command support")
			} else {
				out = append(out, string(ch))
			}
		default:
			out = append(out, string(ch))
		}
	}
	return out
}

// decodeFormatFlags decodes FFmpeg muxer/demuxer/device flags. Because FFmpeg
// prints spaces instead of dots (e.g. " E " -> "E", " DE " -> "DE", " Ed" -> "Ed"),
// matching is character-based rather than positional.
func decodeFormatFlags(raw string) []string {
	var out []string
	for i := 0; i < len(raw); i++ {
		ch := raw[i]
		if ch == '.' {
			continue
		}
		switch ch {
		case 'D':
			out = append(out, "Demuxing supported")
		case 'E':
			out = append(out, "Muxing supported")
		case 'd':
			out = append(out, "Is a device")
		default:
			out = append(out, string(ch))
		}
	}
	return out
}

func decodePixelFormatFlags(raw string) []string {
	var out []string
	for i := 0; i < len(raw); i++ {
		ch := raw[i]
		if ch == '.' {
			continue
		}
		switch i {
		case 0:
			if ch == 'I' {
				out = append(out, "Supported input format")
			} else {
				out = append(out, string(ch))
			}
		case 1:
			if ch == 'O' {
				out = append(out, "Supported output format")
			} else {
				out = append(out, string(ch))
			}
		case 2:
			if ch == 'H' {
				out = append(out, "Hardware accelerated format")
			} else {
				out = append(out, string(ch))
			}
		case 3:
			if ch == 'P' {
				out = append(out, "Paletted format")
			} else {
				out = append(out, string(ch))
			}
		case 4:
			if ch == 'B' {
				out = append(out, "Bitstream format")
			} else {
				out = append(out, string(ch))
			}
		default:
			out = append(out, string(ch))
		}
	}
	return out
}

func decodeProtocolFlags(raw string) []string {
	var out []string
	for i := 0; i < len(raw); i++ {
		ch := raw[i]
		if ch == '.' {
			continue
		}
		switch ch {
		case 'I':
			out = append(out, "Input")
		case 'O':
			out = append(out, "Output")
		default:
			out = append(out, string(ch))
		}
	}
	return out
}

// decodeHelpOptionFlags translates FFmpeg AVOption flag columns (from `ffmpeg -h`)
// such as "E..V.....T." into readable labels ("Encoding, Video, Runtime").
func decodeHelpOptionFlags(raw string) string {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return ""
	}
	var out []string
	for i := 0; i < len(trimmed); i++ {
		ch := trimmed[i]
		if ch == '.' {
			continue
		}
		switch i {
		case 0:
			if ch == 'E' {
				out = append(out, "Encoding")
			} else {
				out = append(out, string(ch))
			}
		case 1:
			if ch == 'D' {
				out = append(out, "Decoding")
			} else {
				out = append(out, string(ch))
			}
		case 2:
			if ch == 'F' {
				out = append(out, "Filtering")
			} else {
				out = append(out, string(ch))
			}
		case 3:
			if ch == 'V' {
				out = append(out, "Video")
			} else {
				out = append(out, string(ch))
			}
		case 4:
			if ch == 'A' {
				out = append(out, "Audio")
			} else {
				out = append(out, string(ch))
			}
		case 5:
			if ch == 'S' {
				out = append(out, "Subtitle")
			} else {
				out = append(out, string(ch))
			}
		case 6:
			if ch == 'X' {
				out = append(out, "Export")
			} else {
				out = append(out, string(ch))
			}
		case 7:
			if ch == 'R' {
				out = append(out, "Read-only")
			} else {
				out = append(out, string(ch))
			}
		case 8:
			if ch == 'B' {
				out = append(out, "Bitstream filter")
			} else {
				out = append(out, string(ch))
			}
		case 9:
			if ch == 'T' {
				out = append(out, "Runtime")
			} else {
				out = append(out, string(ch))
			}
		case 10:
			if ch == 'P' {
				out = append(out, "Deprecated")
			} else {
				out = append(out, string(ch))
			}
		default:
			out = append(out, string(ch))
		}
	}
	return strings.Join(out, ", ")
}

// decodeFilterIO translates FFmpeg's compact filter I/O stream topology token
// (e.g. "V->V", "AA->A", "|->A", "A->|", "V->N") into readable stream labels.
func decodeFilterIO(token string) (string, bool) {
	left, right, ok := strings.Cut(token, "->")
	if !ok || left == "" || right == "" {
		return "", false
	}
	inLabel, okIn := decodeFilterSide(left, true)
	outLabel, okOut := decodeFilterSide(right, false)
	if !okIn || !okOut {
		return "", false
	}
	return "(" + inLabel + " -> " + outLabel + ")", true
}

func decodeFilterSide(side string, isInput bool) (string, bool) {
	if side == "|" {
		if isInput {
			return "Source", true
		}
		return "Sink", true
	}
	parts := make([]string, 0, len(side))
	for i := 0; i < len(side); i++ {
		switch side[i] {
		case 'V':
			parts = append(parts, "Video")
		case 'A':
			parts = append(parts, "Audio")
		case 'N':
			parts = append(parts, "Dynamic")
		default:
			return "", false
		}
	}
	return strings.Join(parts, "+"), true
}

func matchesFlagFilter(kind, entryFlags, flagsFilter string) bool {
	if flagsFilter == "" {
		return true
	}
	lowerEntry := strings.ToLower(entryFlags)
	lowerFilter := strings.ToLower(flagsFilter)
	if strings.Contains(lowerEntry, lowerFilter) {
		return true
	}
	// Also allow legacy compact FFmpeg flag shorthand (e.g. "IO", "VF...D", "DE")
	// by expanding it through the same decoder and requiring every decoded label.
	if flagPattern.MatchString(flagsFilter) {
		decoded := decodeCapabilityFlags(kind, flagsFilter)
		if decoded != "" && decoded != flagsFilter {
			for part := range strings.SplitSeq(decoded, ",") {
				token := strings.ToLower(strings.TrimSpace(part))
				if token != "" && !strings.Contains(lowerEntry, token) {
					return false
				}
			}
			return true
		}
	}
	return false
}
