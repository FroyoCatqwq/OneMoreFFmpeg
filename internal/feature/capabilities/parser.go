package capabilities

import (
	"bufio"
	"cmp"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/core/model"
)

var (
	flagPattern         = regexp.MustCompile(`^[A-Za-z.]{1,8}$`)
	versionPattern      = regexp.MustCompile(`(?im)^(?:ffmpeg|ffprobe|ffplay)\s+version\s+(\S+)`)
	helpMissPattern     = regexp.MustCompile(`^(?:Codec '[^']+' is not recognized by FFmpeg\.|Codec '[^']+' is known to FFmpeg, but no (?:decoders?|encoders?) for it (?:is|are) available\.|Unknown (?:filter|format|decoder|encoder|bitstream filter|protocol) '[^']+'\.|No help available for )`)
	helpAVOptionDashRe  = regexp.MustCompile(`^(\s+)(-[A-Za-z0-9._+-]+)\s+(?:(<[^>]+>)\s+)?([A-Za-z.]{4,12})(?:\s+(.*))?$`)
	helpAVOptionBareRe  = regexp.MustCompile(`^(\s+)([A-Za-z0-9][A-Za-z0-9._+-]*)\s+(<[^>]+>)\s+([A-Za-z.]{4,12})(?:\s+(.*))?$`)
	helpEnumValueNumRe  = regexp.MustCompile(`^(\s+)([A-Za-z0-9._+:-]+)\s+(-?(?:0x[0-9A-Fa-f]+|\d+(?:\.\d+)?))\s+([A-Za-z.]{4,12})(?:\s+(.*))?$`)
	helpEnumValueFlagRe = regexp.MustCompile(`^(\s+)([A-Za-z0-9._+:-]+)\s+([A-Za-z.]{4,12})(?:\s+(.*))?$`)
	helpCLIOptionLineRe = regexp.MustCompile(`^(-[A-Za-z0-9._+-]+(?:\[:<[^>]+>\]|\[:[A-Za-z0-9_]+\])?)(?:\s+(<[^>]*>|[^\s]+))?\s{2,}(.+)$`)
	helpOptionRangeRe   = regexp.MustCompile(`\(from\s+([^\s)]+)\s+to\s+([^\s)]+)\)`)
	helpOptionDefaultRe = regexp.MustCompile(`\(default\s+([^)]+)\)`)
)

func parseVersion(raw string) model.VersionInfo {
	info := model.VersionInfo{Raw: raw}
	if match := versionPattern.FindStringSubmatch(raw); len(match) >= 2 {
		info.Version = match[1]
	}
	for line := range strings.SplitSeq(raw, "\n") {
		trimmed := strings.TrimSpace(line)
		if strings.HasPrefix(strings.ToLower(trimmed), "configuration:") {
			info.Configuration = strings.TrimSpace(trimmed[len("configuration:"):])
			break
		}
	}
	return info
}

func parseLicense(primary, fallback string) model.LicenseInfo {
	raw := primary
	if strings.TrimSpace(raw) == "" {
		raw = fallback
	}
	info := model.LicenseInfo{Raw: raw}
	for line := range strings.SplitSeq(raw, "\n") {
		trimmed := strings.TrimSpace(line)
		if trimmed == "" || isBannerLine(trimmed) {
			continue
		}
		info.Summary = trimmed
		break
	}
	return info
}

// isBannerLine keeps a leaked build banner from being reported as the license.
func isBannerLine(line string) bool {
	lower := strings.ToLower(line)
	for _, prefix := range []string{"ffmpeg version ", "ffprobe version ", "ffplay version ", "built with ", "configuration:", "libav", "libsw", "libpostproc"} {
		if strings.HasPrefix(lower, prefix) {
			return true
		}
	}
	return false
}

// helpTopicMissing reports whether FFmpeg answered a help topic with a
// "not found" message instead of help text. FFmpeg exits 0 in that case and
// has written the diagnostic to stdout or stderr depending on version.
func helpTopicMissing(stdout, stderr string) bool {
	if firstContentLineMatches(stdout) || firstContentLineMatches(stderr) {
		return true
	}
	// A successful help command always prints something; empty stdout means
	// the topic produced no help at all.
	return strings.TrimSpace(stdout) == ""
}

func firstContentLineMatches(raw string) bool {
	// Scan every non-empty line, not just the first: a version banner printed
	// before "Unknown filter ..." must not hide the diagnostic (some FFmpeg
	// builds emit both, and exit 0).
	for line := range strings.SplitSeq(raw, "\n") {
		trimmed := strings.TrimSpace(line)
		if trimmed == "" {
			continue
		}
		if helpMissPattern.MatchString(trimmed) {
			return true
		}
	}
	return false
}

func parseList(kind, raw string) ([]model.CapabilityEntry, int) {
	switch kind {
	case "formats", "muxers", "demuxers", "devices", "decoders", "encoders", "codecs", "filters", "pixel_formats":
		return parseFlagList(kind, raw)
	case "hwaccels", "bsfs":
		return parseWordList(raw)
	case "protocols":
		return parseProtocols(raw)
	case "buildconf":
		return parseBuildConf(raw)
	case "channel_layouts":
		return parseChannelLayouts(raw)
	case "sample_formats":
		return parseSimpleList(raw)
	default:
		return []model.CapabilityEntry{}, 0
	}
}

func parseWordList(raw string) ([]model.CapabilityEntry, int) {
	entries := make([]model.CapabilityEntry, 0)
	unknown := 0
	scanner := newScanner(raw)
	for scanner.Scan() {
		rawLine := scanner.Text()
		line := strings.TrimSpace(rawLine)
		if skipCapabilityLine(line) {
			continue
		}
		fields := strings.Fields(line)
		if len(fields) == 0 {
			continue
		}
		entries = append(entries, model.CapabilityEntry{
			Name:        fields[0],
			Description: strings.Join(fields[1:], " "),
			Raw:         rawLine,
		})
	}
	if scanner.Err() != nil {
		unknown++
	}
	return normalizeEntries(entries), unknown
}

func parseProtocols(raw string) ([]model.CapabilityEntry, int) {
	type protoState struct {
		in  bool
		out bool
		raw string
	}
	order := make([]string, 0)
	seen := map[string]*protoState{}
	section := ""
	unknown := 0
	scanner := newScanner(raw)
	for scanner.Scan() {
		rawLine := scanner.Text()
		line := strings.TrimSpace(rawLine)
		if line == "" || isBannerLine(line) {
			continue
		}
		lower := strings.ToLower(line)
		switch lower {
		case "supported file protocols:":
			continue
		case "input:":
			section = "I"
			continue
		case "output:":
			section = "O"
			continue
		}
		if skipCapabilityLine(line) {
			continue
		}
		fields := strings.Fields(line)
		if len(fields) == 0 {
			unknown++
			continue
		}
		name := fields[0]
		st, ok := seen[name]
		if !ok {
			st = &protoState{raw: rawLine}
			seen[name] = st
			order = append(order, name)
		}
		switch section {
		case "I":
			st.in = true
		case "O":
			st.out = true
		}
	}
	if scanner.Err() != nil {
		unknown++
	}
	entries := make([]model.CapabilityEntry, 0, len(order))
	for _, name := range order {
		st := seen[name]
		flags := ""
		if st.in {
			flags += "I"
		}
		if st.out {
			flags += "O"
		}
		entries = append(entries, model.CapabilityEntry{
			Name:  name,
			Flags: decodeCapabilityFlags("protocols", flags),
			Raw:   st.raw,
		})
	}
	return normalizeEntries(entries), unknown
}

func parseBuildConf(raw string) ([]model.CapabilityEntry, int) {
	entries := make([]model.CapabilityEntry, 0)
	unknown := 0
	scanner := newScanner(raw)
	for scanner.Scan() {
		rawLine := strings.TrimRight(scanner.Text(), "\r")
		line := strings.TrimSpace(rawLine)
		if line == "" || isBannerLine(line) {
			continue
		}
		if strings.EqualFold(line, "configuration:") {
			continue
		}
		indent := rawLine[:len(rawLine)-len(strings.TrimLeft(rawLine, " \t"))]
		// FFmpeg -buildconf usually emits one --flag per line, but some builds
		// pack multiple flags on one line (e.g. --pkg-config=pkg-config --cross-prefix=...)
		// and quote values containing spaces (e.g. --extra-libs='-lgomp -ldl').
		// Tokenize shell-style so quoted values stay intact and each flag gets
		// its own clean raw line without duplication under --raw.
		for _, field := range splitBuildConfTokens(line) {
			if !strings.HasPrefix(field, "-") {
				continue
			}
			name, desc, hasEq := strings.Cut(field, "=")
			if hasEq {
				desc = unquoteBuildConfValue(desc)
			}
			entries = append(entries, model.CapabilityEntry{
				Name:        name,
				Description: desc,
				Raw:         indent + field,
			})
		}
	}
	if scanner.Err() != nil {
		unknown++
	}
	return normalizeEntries(entries), unknown
}

// splitBuildConfTokens splits a buildconf line on unquoted ASCII whitespace
// while preserving single-quoted, double-quoted, and backslash-escaped spans
// inside a single token (for example: --extra-libs='-lgomp -ldl').
func splitBuildConfTokens(line string) []string {
	var tokens []string
	var buf strings.Builder
	inSingle := false
	inDouble := false
	escaped := false

	for i := 0; i < len(line); i++ {
		ch := line[i]
		switch {
		case inSingle:
			buf.WriteByte(ch)
			if ch == '\'' {
				inSingle = false
			}
		case inDouble:
			buf.WriteByte(ch)
			if escaped {
				escaped = false
			} else if ch == '\\' {
				escaped = true
			} else if ch == '"' {
				inDouble = false
			}
		default:
			if escaped {
				buf.WriteByte(ch)
				escaped = false
				continue
			}
			switch ch {
			case '\\':
				buf.WriteByte(ch)
				escaped = true
			case '\'':
				buf.WriteByte(ch)
				inSingle = true
			case '"':
				buf.WriteByte(ch)
				inDouble = true
			case ' ', '\t', '\r':
				if buf.Len() > 0 {
					tokens = append(tokens, buf.String())
					buf.Reset()
				}
			default:
				buf.WriteByte(ch)
			}
		}
	}
	if buf.Len() > 0 {
		tokens = append(tokens, buf.String())
	}
	return tokens
}

// unquoteBuildConfValue removes matching outer single or double quotes from a
// buildconf flag value (e.g. "'-lgomp -ldl'" -> "-lgomp -ldl") while leaving
// embedded quotes (e.g. -DMSG="hi") untouched.
func unquoteBuildConfValue(val string) string {
	if len(val) < 2 {
		return val
	}
	if val[0] == '\'' && val[len(val)-1] == '\'' {
		inner := val[1 : len(val)-1]
		if !strings.ContainsRune(inner, '\'') {
			return inner
		}
		return val
	}
	if val[0] == '"' && val[len(val)-1] == '"' {
		inner := val[1 : len(val)-1]
		var out strings.Builder
		out.Grow(len(inner))
		escaped := false
		for i := 0; i < len(inner); i++ {
			ch := inner[i]
			if escaped {
				if ch != '"' && ch != '\\' {
					out.WriteByte('\\')
				}
				out.WriteByte(ch)
				escaped = false
				continue
			}
			if ch == '\\' {
				escaped = true
				continue
			}
			if ch == '"' {
				return val
			}
			out.WriteByte(ch)
		}
		if escaped {
			return val
		}
		return out.String()
	}
	return val
}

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
				Type:        m[3],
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
				Type:        m[3],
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

// parseChannelLayouts keeps only the "Standard channel layouts" section.
// FFmpeg prints individual channels and standard layouts in one output; mixing
// them would report FL/FR as if they were standalone layouts.
func parseChannelLayouts(raw string) ([]model.CapabilityEntry, int) {
	lines := strings.Split(raw, "\n")
	for index, line := range lines {
		if strings.EqualFold(strings.Join(strings.Fields(line), " "), "standard channel layouts:") {
			return parseSimpleList(strings.Join(lines[index+1:], "\n"))
		}
	}
	return parseSimpleList(raw)
}

func parseFlagList(kind, raw string) ([]model.CapabilityEntry, int) {
	entries := make([]model.CapabilityEntry, 0)
	unknown := 0
	scanner := newScanner(raw)
	for scanner.Scan() {
		rawLine := scanner.Text()
		line := strings.TrimSpace(rawLine)
		if skipCapabilityLine(line) {
			continue
		}
		fields := strings.Fields(line)
		if len(fields) < 2 {
			unknown++
			continue
		}
		if isColumnHeader(fields) {
			continue
		}
		flags := fields[0]
		nameIdx := 1
		// FFmpeg prints demuxing-only devices with an internal space (" D d kmsgrab ...").
		if (kind == "formats" || kind == "muxers" || kind == "demuxers" || kind == "devices") &&
			len(fields) >= 3 && fields[0] == "D" && fields[1] == "d" {
			flags = "Dd"
			nameIdx = 2
		}
		if flagPattern.MatchString(flags) {
			descFields := fields[nameIdx+1:]
			if kind == "filters" && len(descFields) > 0 {
				if decodedIO, ok := decodeFilterIO(descFields[0]); ok {
					descFields = append([]string{decodedIO}, descFields[1:]...)
				}
			}
			entries = append(entries, model.CapabilityEntry{
				Name:        fields[nameIdx],
				Flags:       decodeCapabilityFlags(kind, flags),
				Description: strings.Join(descFields, " "),
				Raw:         rawLine,
			})
			continue
		}
		entries = append(entries, model.CapabilityEntry{
			Name:        fields[0],
			Description: strings.Join(fields[1:], " "),
			Raw:         rawLine,
		})
	}
	if scanner.Err() != nil {
		unknown++
	}
	return normalizeEntries(entries), unknown
}

func parseSimpleList(raw string) ([]model.CapabilityEntry, int) {
	entries := make([]model.CapabilityEntry, 0)
	unknown := 0
	scanner := newScanner(raw)
	for scanner.Scan() {
		rawLine := scanner.Text()
		line := strings.TrimSpace(rawLine)
		if skipCapabilityLine(line) {
			continue
		}
		fields := strings.Fields(line)
		if len(fields) == 0 {
			unknown++
			continue
		}
		entries = append(entries, model.CapabilityEntry{
			Name:        fields[0],
			Description: strings.Join(fields[1:], " "),
			Raw:         rawLine,
		})
	}
	if scanner.Err() != nil {
		unknown++
	}
	return normalizeEntries(entries), unknown
}

// isColumnHeader matches table headers such as
// "FLAGS NAME            NB_COMPONENTS BITS_PER_PIXEL BIT_DEPTHS".
// FFmpeg prints them to the same stream as data rows.
func isColumnHeader(fields []string) bool {
	return len(fields) >= 2 && strings.EqualFold(fields[0], "flags") && strings.EqualFold(fields[1], "name")
}

func newScanner(raw string) *bufio.Scanner {
	scanner := bufio.NewScanner(strings.NewReader(raw))
	scanner.Buffer(make([]byte, 64*1024), 8*1024*1024)
	return scanner
}

func skipCapabilityLine(line string) bool {
	if line == "" || isBannerLine(line) {
		return true
	}
	lower := strings.ToLower(line)
	if strings.HasSuffix(line, ":") {
		return true
	}
	if strings.HasPrefix(line, "--") {
		return true
	}
	if strings.Contains(line, " = ") {
		return true
	}
	if strings.HasPrefix(lower, "configuration:") {
		return true
	}
	if lower == "name depth" || lower == "name description" || lower == "name decomposition" {
		return true
	}
	if strings.HasPrefix(lower, "name ") && (strings.Contains(lower, "description") || strings.Contains(lower, "depth") || strings.Contains(lower, "decomposition")) {
		return true
	}
	if lower == "input:" || lower == "output:" || lower == "supported:" {
		return true
	}
	return false
}

func normalizeEntries(entries []model.CapabilityEntry) []model.CapabilityEntry {
	out := slices.Clone(entries)
	slices.SortStableFunc(out, func(a, b model.CapabilityEntry) int {
		return cmp.Or(
			cmp.Compare(a.Name, b.Name),
			cmp.Compare(a.Flags, b.Flags),
			cmp.Compare(a.Description, b.Description),
		)
	})
	return slices.CompactFunc(out, func(a, b model.CapabilityEntry) bool {
		return a.Name == b.Name && a.Flags == b.Flags && a.Description == b.Description
	})
}
