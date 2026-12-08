package capabilities

import (
	"bufio"
	"cmp"
	"regexp"
	"slices"
	"strings"

	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/core/model"
)

var (
	flagPattern      = regexp.MustCompile(`^[A-Za-z.]{1,8}$`)
	versionPattern   = regexp.MustCompile(`(?im)^(?:ffmpeg|ffprobe|ffplay)\s+version\s+(\S+)`)
	helpMissPattern  = regexp.MustCompile(`^(?:Codec '[^']+' is not recognized by FFmpeg\.|Codec '[^']+' is known to FFmpeg, but no (?:decoders?|encoders?) for it (?:is|are) available\.|Unknown (?:filter|format|decoder|encoder|bitstream filter|protocol) '[^']+'\.|No help available for )`)
	helpOptionLineRe = regexp.MustCompile(`^\s*(-[A-Za-z0-9._+-]+)\s+(?:(<[^>]+>)\s+)?([A-Za-z.]{4,12})(?:\s+(.*))?$`)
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
	case "muxers", "demuxers", "devices", "decoders", "encoders", "codecs", "filters", "pixel_formats":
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
		rawLine := scanner.Text()
		line := strings.TrimSpace(rawLine)
		if line == "" || isBannerLine(line) {
			continue
		}
		if strings.EqualFold(line, "configuration:") {
			continue
		}
		// FFmpeg -buildconf emits one --flag per line, though some builds emit
		// space-separated flags on one line.
		for field := range strings.FieldsSeq(line) {
			if !strings.HasPrefix(field, "-") {
				continue
			}
			name, desc, _ := strings.Cut(field, "=")
			entries = append(entries, model.CapabilityEntry{
				Name:        name,
				Description: desc,
				Raw:         rawLine,
			})
		}
	}
	if scanner.Err() != nil {
		unknown++
	}
	return normalizeEntries(entries), unknown
}

// parseHelpTopic extracts structured summary, capability metadata lines, and
// AVOptions from `ffmpeg -h <topic>` output.
func parseHelpTopic(raw string) (string, []string, []model.HelpOption) {
	var summary string
	var caps []string
	options := make([]model.HelpOption, 0)
	scanner := newScanner(raw)
	for scanner.Scan() {
		rawLine := scanner.Text()
		trimmed := strings.TrimSpace(rawLine)
		if trimmed == "" || isBannerLine(trimmed) {
			continue
		}
		if summary == "" {
			summary = trimmed
			continue
		}
		if m := helpOptionLineRe.FindStringSubmatch(rawLine); m != nil {
			options = append(options, model.HelpOption{
				Name:        m[1],
				Type:        m[2],
				Flags:       decodeHelpOptionFlags(m[3]),
				Description: strings.TrimSpace(m[4]),
			})
			continue
		}
		if isHelpCapabilityLine(trimmed) {
			caps = append(caps, trimmed)
		}
	}
	return summary, caps, options
}

func isHelpCapabilityLine(line string) bool {
	lower := strings.ToLower(line)
	for _, prefix := range []string{
		"general capabilities:",
		"threading capabilities:",
		"supported hardware devices:",
		"supported framerates:",
		"supported pixel formats:",
		"supported sample rates:",
		"supported sample formats:",
		"supported channel layouts:",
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
		if (kind == "muxers" || kind == "demuxers" || kind == "devices") &&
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
