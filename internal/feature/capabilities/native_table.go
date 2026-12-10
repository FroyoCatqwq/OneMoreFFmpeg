package capabilities

import (
	"fmt"
	"strings"
	"unicode/utf8"

	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/core/model"
)

// FormatNativeTableExplained renders the default (non---raw) human output for
// capability kinds that have an FFmpeg-native column header (pixel_formats,
// sample_formats, channel_layouts): legend + column headers + separator line +
// aligned rows with complete human-readable explanations.
func FormatNativeTableExplained(list model.CapabilityListData) string {
	canonical, ok := ResolveCapabilityKind(list.Kind)
	if !ok || !kindsWithNativeTable[canonical] {
		return ""
	}
	switch canonical {
	case "pixel_formats":
		return formatPixelFormatsExplained(list)
	case "sample_formats":
		return formatSampleFormatsExplained(list)
	case "channel_layouts":
		return formatChannelLayoutsExplained(list)
	default:
		return ""
	}
}

func formatPixelFormatsExplained(list model.CapabilityListData) string {
	var b strings.Builder
	b.WriteString("Pixel formats:\n")
	b.WriteString("  I.... = Supported input format\n")
	b.WriteString("  .O... = Supported output format\n")
	b.WriteString("  ..H.. = Hardware accelerated format\n")
	b.WriteString("  ...P. = Paletted format\n")
	b.WriteString("  ....B = Bitstream format\n")

	rows := make([][]string, 0, len(list.Entries))
	for _, entry := range list.Entries {
		fields := strings.Fields(entry.Description)
		nbComp, bpp, bitDepths := "-", "-", "-"
		if len(fields) >= 1 {
			nbComp = fields[0]
		}
		if len(fields) >= 2 {
			bpp = fields[1]
		}
		if len(fields) >= 3 {
			bitDepths = strings.Join(fields[2:], " ")
		}
		flags := strings.TrimSpace(entry.Flags)
		if flags == "" {
			flags = "-"
		}
		rows = append(rows, []string{entry.Name, nbComp, bpp, bitDepths, flags})
	}
	b.WriteString(renderAlignedTable(
		[]string{"NAME", "NB_COMPONENTS", "BITS_PER_PIXEL", "BIT_DEPTHS", "FLAGS"},
		rows,
	))
	return b.String()
}

var knownSampleFormatDescriptions = map[string]string{
	"u8":   "8-bit unsigned integer, interleaved",
	"u8p":  "8-bit unsigned integer, planar",
	"s16":  "16-bit signed integer, interleaved",
	"s16p": "16-bit signed integer, planar",
	"s32":  "32-bit signed integer, interleaved",
	"s32p": "32-bit signed integer, planar",
	"s64":  "64-bit signed integer, interleaved",
	"s64p": "64-bit signed integer, planar",
	"flt":  "32-bit IEEE float, interleaved",
	"fltp": "32-bit IEEE float, planar",
	"dbl":  "64-bit IEEE double, interleaved",
	"dblp": "64-bit IEEE double, planar",
	"dsd":  "Direct Stream Digital (1-bit PDM packed)",
}

func formatSampleFormatsExplained(list model.CapabilityListData) string {
	var b strings.Builder
	b.WriteString("Sample formats:\n")
	b.WriteString("  planar (p suffix) = separate plane per audio channel; interleaved = channels interleaved\n")

	rows := make([][]string, 0, len(list.Entries))
	for _, entry := range list.Entries {
		depth := strings.TrimSpace(entry.Description)
		if depth == "" {
			depth = "-"
		}
		rows = append(rows, []string{entry.Name, depth, explainSampleFormat(entry.Name, depth)})
	}
	b.WriteString(renderAlignedTable([]string{"NAME", "DEPTH", "DESCRIPTION"}, rows))
	return b.String()
}

func explainSampleFormat(name, depth string) string {
	if desc, ok := knownSampleFormatDescriptions[strings.ToLower(strings.TrimSpace(name))]; ok {
		return desc
	}
	layout := "interleaved"
	if strings.HasSuffix(strings.ToLower(strings.TrimSpace(name)), "p") {
		layout = "planar"
	}
	if depth != "" && depth != "-" {
		return depth + "-bit " + layout + " sample format"
	}
	return layout + " sample format"
}

type channelDescPair struct {
	name string
	desc string
}

var fallbackChannelDescriptions = map[string]string{
	"FL":   "front left",
	"FR":   "front right",
	"FC":   "front center",
	"LFE":  "low frequency",
	"BL":   "back left",
	"BR":   "back right",
	"FLC":  "front left-of-center",
	"FRC":  "front right-of-center",
	"BC":   "back center",
	"SL":   "side left",
	"SR":   "side right",
	"TC":   "top center",
	"TFL":  "top front left",
	"TFC":  "top front center",
	"TFR":  "top front right",
	"TBL":  "top back left",
	"TBC":  "top back center",
	"TBR":  "top back right",
	"DL":   "downmix left",
	"DR":   "downmix right",
	"WL":   "wide left",
	"WR":   "wide right",
	"SDL":  "surround direct left",
	"SDR":  "surround direct right",
	"LFE2": "low frequency 2",
	"TSL":  "top side left",
	"TSR":  "top side right",
	"BFC":  "bottom front center",
	"BFL":  "bottom front left",
	"BFR":  "bottom front right",
	"SSL":  "side surround left",
	"SSR":  "side surround right",
	"TTL":  "top surround left",
	"TTR":  "top surround right",
	"BIL":  "binaural left",
	"BIR":  "binaural right",
}

func formatChannelLayoutsExplained(list model.CapabilityListData) string {
	chanOrder, chanMap := parseIndividualChannels(list.NativeRaw())
	mergedMap := make(map[string]string, len(fallbackChannelDescriptions)+len(chanMap))
	for k, v := range fallbackChannelDescriptions {
		mergedMap[k] = v
	}
	for k, v := range chanMap {
		mergedMap[k] = v
	}

	var b strings.Builder
	if list.Match == "" && list.FlagsFilter == "" && len(chanOrder) > 0 {
		b.WriteString("Individual channels:\n")
		chanRows := make([][]string, 0, len(chanOrder))
		for _, ch := range chanOrder {
			chanRows = append(chanRows, []string{ch.name, ch.desc})
		}
		b.WriteString(renderAlignedTable([]string{"NAME", "DESCRIPTION"}, chanRows))
		b.WriteString("\n\n")
	}

	b.WriteString("Standard channel layouts:\n")
	layoutRows := make([][]string, 0, len(list.Entries))
	for _, entry := range list.Entries {
		decomp := strings.TrimSpace(entry.Description)
		if decomp == "" {
			decomp = "-"
		}
		layoutRows = append(layoutRows, []string{
			entry.Name,
			decomp,
			explainChannelLayout(decomp, mergedMap),
		})
	}
	b.WriteString(renderAlignedTable([]string{"NAME", "DECOMPOSITION", "DESCRIPTION"}, layoutRows))
	return b.String()
}

func parseIndividualChannels(raw string) ([]channelDescPair, map[string]string) {
	cleaned := stripLeadingBannerLines(raw)
	order := make([]channelDescPair, 0)
	byName := make(map[string]string)
	inSection := false
	for line := range strings.SplitSeq(cleaned, "\n") {
		trimmed := strings.TrimSpace(line)
		if trimmed == "" {
			continue
		}
		normalizedHeader := strings.Join(strings.Fields(trimmed), " ")
		if strings.EqualFold(normalizedHeader, "individual channels:") {
			inSection = true
			continue
		}
		if strings.EqualFold(normalizedHeader, "standard channel layouts:") {
			break
		}
		if !inSection {
			continue
		}
		fields := strings.Fields(trimmed)
		if len(fields) < 2 {
			continue
		}
		if strings.EqualFold(fields[0], "name") && strings.EqualFold(fields[1], "description") {
			continue
		}
		desc := strings.Join(fields[1:], " ")
		order = append(order, channelDescPair{name: fields[0], desc: desc})
		byName[fields[0]] = desc
	}
	return order, byName
}

func explainChannelLayout(decomp string, chanMap map[string]string) string {
	if decomp == "" || decomp == "-" {
		return "-"
	}
	parts := strings.Split(decomp, "+")
	if len(parts) == 0 {
		return decomp
	}
	resolved := make([]string, 0, len(parts))
	anyKnown := false
	for _, rawTok := range parts {
		tok := strings.TrimSpace(rawTok)
		if tok == "" {
			continue
		}
		if desc, ok := chanMap[tok]; ok && desc != "" {
			resolved = append(resolved, desc)
			anyKnown = true
		} else {
			resolved = append(resolved, tok)
		}
	}
	if len(resolved) == 0 {
		return decomp
	}
	if !anyKnown {
		return decomp
	}
	return fmt.Sprintf("%d ch (%s)", len(resolved), strings.Join(resolved, " + "))
}

func renderAlignedTable(headers []string, rows [][]string) string {
	if len(headers) == 0 {
		return ""
	}
	widths := make([]int, len(headers))
	for i, h := range headers {
		widths[i] = utf8.RuneCountInString(h)
	}
	for _, row := range rows {
		for i := 0; i < len(headers) && i < len(row); i++ {
			if w := utf8.RuneCountInString(row[i]); w > widths[i] {
				widths[i] = w
			}
		}
	}

	var b strings.Builder
	writeAlignedRow(&b, headers, widths)
	seps := make([]string, len(headers))
	for i, w := range widths {
		seps[i] = strings.Repeat("-", w)
	}
	b.WriteByte('\n')
	writeAlignedRow(&b, seps, widths)
	for _, row := range rows {
		b.WriteByte('\n')
		writeAlignedRow(&b, row, widths)
	}
	return b.String()
}

func writeAlignedRow(b *strings.Builder, cols []string, widths []int) {
	var line strings.Builder
	for i := range widths {
		val := ""
		if i < len(cols) {
			val = cols[i]
		}
		if i > 0 {
			line.WriteString("  ")
		}
		line.WriteString(val)
		if i < len(widths)-1 {
			if pad := widths[i] - utf8.RuneCountInString(val); pad > 0 {
				line.WriteString(strings.Repeat(" ", pad))
			}
		}
	}
	b.WriteString(strings.TrimRight(line.String(), " "))
}
