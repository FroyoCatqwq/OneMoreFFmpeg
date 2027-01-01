package capabilities

import (
	"slices"
	"strconv"
	"strings"

	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/core/model"
)

// parseHelpTopic extracts structured summary, capability metadata lines, and
// options (both FFmpeg common/global CLI options and AVOptions with indented
// enum/flag values) from `ffmpeg -h [topic]` output.
func parseHelpTopic(raw string) (string, []string, []model.HelpOption) {
	var summary string
	var caps []string
	options := make([]model.HelpOption, 0)
	currentSection := ""
	lastOptionIndent := -1
	lastOptionIsAVOption := false

	scanner := newScanner(raw)
	for scanner.Scan() {
		rawLine := strings.TrimRight(scanner.Text(), "\r")
		trimmed := strings.TrimSpace(rawLine)
		if trimmed == "" || isBannerLine(trimmed) {
			continue
		}
		if summary == "" {
			summary = trimmed
			if !strings.HasPrefix(rawLine, " ") && !strings.HasPrefix(rawLine, "\t") &&
				strings.HasSuffix(trimmed, ":") && strings.HasSuffix(strings.ToLower(strings.TrimSuffix(trimmed, ":")), "avoptions") {
				currentSection = strings.TrimSpace(strings.TrimSuffix(trimmed, ":"))
			}
			continue
		}
		if isHelpCapabilityLine(trimmed) {
			caps = append(caps, trimmed)
			continue
		}
		// Unindented section headers (e.g. "Global options (...):", "Video options:",
		// "AVCodecContext AVOptions:", "scale AVOptions:").
		if !strings.HasPrefix(rawLine, " ") && !strings.HasPrefix(rawLine, "\t") && strings.HasSuffix(trimmed, ":") && !strings.HasPrefix(trimmed, "-") {
			header := strings.TrimSpace(strings.TrimSuffix(trimmed, ":"))
			if strings.EqualFold(header, "getting help") {
				currentSection = ""
			} else {
				currentSection = header
			}
			lastOptionIndent = -1
			lastOptionIsAVOption = false
			continue
		}

		// 1. Indented enum / bitmask flag sub-value belonging to the preceding AVOption.
		if lastOptionIsAVOption && len(options) > 0 {
			if m := helpEnumValueNumRe.FindStringSubmatch(rawLine); m != nil &&
				len(m[1]) > lastOptionIndent && isAVOptionFlags(m[4]) {
				options[len(options)-1].Values = append(options[len(options)-1].Values, model.HelpOptionValue{
					Name:        m[2],
					Value:       m[3],
					Flags:       decodeHelpOptionFlags(m[4]),
					Description: strings.TrimSpace(m[5]),
				})
				continue
			}
			if m := helpEnumValueFlagRe.FindStringSubmatch(rawLine); m != nil &&
				len(m[1]) > lastOptionIndent && !strings.HasPrefix(m[2], "<") && isAVOptionFlags(m[3]) {
				options[len(options)-1].Values = append(options[len(options)-1].Values, model.HelpOptionValue{
					Name:        m[2],
					Flags:       decodeHelpOptionFlags(m[3]),
					Description: strings.TrimSpace(m[4]),
				})
				continue
			}
		}

		// 2. AVOption with leading '-' (codecs, muxers, demuxers, protocols, bsfs, AVCodecContext).
		if m := helpAVOptionDashRe.FindStringSubmatch(rawLine); m != nil && isAVOptionFlags(m[4]) {
			desc := strings.TrimSpace(m[5])
			minVal, maxVal, defVal := extractOptionRangeAndDefault(desc)
			options = append(options, model.HelpOption{
				Section:     currentSection,
				Name:        m[2],
				Type:        normalizeHelpOptionType(m[3]),
				Flags:       decodeHelpOptionFlags(m[4]),
				Description: desc,
				Default:     defVal,
				Min:         minVal,
				Max:         maxVal,
			})
			lastOptionIndent = len(m[1])
			lastOptionIsAVOption = true
			continue
		}

		// 3. Filter AVOption without leading '-' (e.g. `   w   <string>   ..FV.....T. Output video width`).
		if m := helpAVOptionBareRe.FindStringSubmatch(rawLine); m != nil && isAVOptionFlags(m[4]) {
			desc := strings.TrimSpace(m[5])
			minVal, maxVal, defVal := extractOptionRangeAndDefault(desc)
			options = append(options, model.HelpOption{
				Section:     currentSection,
				Name:        m[2],
				Type:        normalizeHelpOptionType(m[3]),
				Flags:       decodeHelpOptionFlags(m[4]),
				Description: desc,
				Default:     defVal,
				Min:         minVal,
				Max:         maxVal,
			})
			lastOptionIndent = len(m[1])
			lastOptionIsAVOption = true
			continue
		}

		// 4. Common / global CLI option starting at column 0 (from `ffmpeg -h`, `-h long`, `-h full`).
		if strings.HasPrefix(rawLine, "-") {
			if m := helpCLIOptionLineRe.FindStringSubmatch(rawLine); m != nil {
				argType := strings.TrimSpace(m[2])
				if argType == "<>" {
					argType = ""
				}
				options = append(options, model.HelpOption{
					Section:     currentSection,
					Name:        m[1],
					Type:        argType,
					Description: strings.TrimSpace(m[3]),
				})
				lastOptionIndent = 0
				lastOptionIsAVOption = false
				continue
			}
		}
	}
	return summary, caps, options
}

// normalizeHelpOptionType trims internal padding inside FFmpeg 7.1+/8.x
// AV_OPT_TYPE_FLAG_ARRAY bracketed types (e.g. "[<int>     ]" -> "[<int>]").
func normalizeHelpOptionType(raw string) string {
	trimmed := strings.TrimSpace(raw)
	if strings.HasPrefix(trimmed, "[") && strings.HasSuffix(trimmed, "]") {
		inner := strings.TrimSpace(trimmed[1 : len(trimmed)-1])
		return "[" + inner + "]"
	}
	return trimmed
}

// isAVOptionFlags checks whether token looks like an FFmpeg AVOption flag
// column (e.g. "E..V.......", "..FV.....T.", ".D.V..X...."). Requiring at
// least one '.' prevents matching plain words in free-form descriptions.
func isAVOptionFlags(token string) bool {
	if len(token) < 4 || len(token) > 12 {
		return false
	}
	return strings.ContainsRune(token, '.')
}

func isHelpCapabilityLine(line string) bool {
	lower := strings.ToLower(line)
	for _, prefix := range []string{
		"usage:",
		"general capabilities:",
		"threading capabilities:",
		"supported hardware devices:",
		"supported framerates:",
		"supported pixel formats:",
		"supported sample rates:",
		"supported sample formats:",
		"supported channel layouts:",
		"supported codecs:",
		"common extensions:",
		"mime type:",
		"default video codec:",
		"default audio codec:",
		"default subtitle codec:",
	} {
		if strings.HasPrefix(lower, prefix) {
			return true
		}
	}
	return false
}

// extractOptionRangeAndDefault parses FFmpeg's trailing `(from X to Y)` and
// `(default Z)` annotations from an AVOption description while leaving the
// original Description untouched for backward compatibility.
func extractOptionRangeAndDefault(desc string) (minVal, maxVal, defaultVal string) {
	if m := helpOptionRangeRe.FindStringSubmatch(desc); len(m) == 3 {
		minVal = strings.TrimSpace(m[1])
		maxVal = strings.TrimSpace(m[2])
	}
	if m := helpOptionDefaultRe.FindStringSubmatch(desc); len(m) == 2 {
		defaultVal = strings.TrimSpace(m[1])
		if len(defaultVal) >= 2 && defaultVal[0] == '"' && defaultVal[len(defaultVal)-1] == '"' {
			defaultVal = defaultVal[1 : len(defaultVal)-1]
		}
	}
	return minVal, maxVal, defaultVal
}

type helpStructuredMeta struct {
	SupportedPixelFormats   []string
	SupportedFramerates     []string
	SupportedHWDevices      []string
	SupportedSampleRates    []int
	SupportedSampleFormats  []string
	SupportedChannelLayouts []string
	MuxerDefaults           *model.MuxerDefaults
}

// parseHelpStructuredMeta extracts strongly typed audio/video encoder
// constraints and muxer defaults from the capability header lines captured by
// parseHelpTopic (including `[muxer] ` / `[demuxer] ` prefixed lines from
// merged `format=<name>` queries).
func parseHelpStructuredMeta(caps []string) helpStructuredMeta {
	var meta helpStructuredMeta
	var mux model.MuxerDefaults
	hasMux := false

	for _, raw := range caps {
		line := strings.TrimSpace(raw)
		if after, ok := strings.CutPrefix(line, "[muxer]"); ok {
			line = strings.TrimSpace(after)
		} else if after, ok := strings.CutPrefix(line, "[demuxer]"); ok {
			line = strings.TrimSpace(after)
		}
		key, val, ok := strings.Cut(line, ":")
		if !ok {
			continue
		}
		val = strings.TrimSpace(val)
		if val == "" {
			continue
		}
		switch strings.ToLower(strings.TrimSpace(key)) {
		case "supported pixel formats":
			meta.SupportedPixelFormats = appendUniqueFields(meta.SupportedPixelFormats, val)
		case "supported framerates":
			meta.SupportedFramerates = appendUniqueFields(meta.SupportedFramerates, val)
		case "supported hardware devices":
			meta.SupportedHWDevices = appendUniqueFields(meta.SupportedHWDevices, val)
		case "supported sample rates":
			for _, f := range strings.Fields(val) {
				if n, err := strconv.Atoi(strings.TrimSuffix(f, ".")); err == nil && n > 0 {
					if !slices.Contains(meta.SupportedSampleRates, n) {
						meta.SupportedSampleRates = append(meta.SupportedSampleRates, n)
					}
				}
			}
		case "supported sample formats":
			meta.SupportedSampleFormats = appendUniqueFields(meta.SupportedSampleFormats, val)
		case "supported channel layouts":
			meta.SupportedChannelLayouts = appendUniqueFields(meta.SupportedChannelLayouts, val)
		case "common extensions":
			clean := strings.TrimRight(val, ".")
			for part := range strings.SplitSeq(clean, ",") {
				ext := strings.TrimSpace(part)
				if ext != "" && !slices.Contains(mux.CommonExtensions, ext) {
					mux.CommonExtensions = append(mux.CommonExtensions, ext)
					hasMux = true
				}
			}
		case "mime type":
			if clean := strings.TrimRight(val, "."); clean != "" {
				mux.MimeType = clean
				hasMux = true
			}
		case "default video codec":
			if clean := strings.TrimRight(val, "."); clean != "" {
				mux.DefaultVideoCodec = clean
				hasMux = true
			}
		case "default audio codec":
			if clean := strings.TrimRight(val, "."); clean != "" {
				mux.DefaultAudioCodec = clean
				hasMux = true
			}
		case "default subtitle codec":
			if clean := strings.TrimRight(val, "."); clean != "" {
				mux.DefaultSubtitleCodec = clean
				hasMux = true
			}
		}
	}
	if hasMux {
		meta.MuxerDefaults = &mux
	}
	return meta
}

func appendUniqueFields(dst []string, raw string) []string {
	for _, f := range strings.Fields(strings.TrimRight(raw, ".")) {
		if f != "" && !slices.Contains(dst, f) {
			dst = append(dst, f)
		}
	}
	return dst
}
