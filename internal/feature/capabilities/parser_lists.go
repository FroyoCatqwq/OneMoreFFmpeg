package capabilities

import (
	"strings"

	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/core/model"
	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/infra/simd"
)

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
	entries := make([]model.CapabilityEntry, 0, simd.CountByteString(raw, '\n')+1)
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
	entries := make([]model.CapabilityEntry, 0, simd.CountByteString(raw, '\n')+1)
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
	entries := make([]model.CapabilityEntry, 0, simd.CountByteString(raw, '\n')+1)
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
