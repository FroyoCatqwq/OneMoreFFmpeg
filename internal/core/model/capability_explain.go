package model

import (
	"fmt"
	"maps"
	"strconv"
	"strings"
)

// CapabilityAttributes carries structured, machine-readable metadata extracted
// from FFmpeg capability rows (pixel_formats, sample_formats, channel_layouts)
// so downstream UIs and AI clients do not have to re-parse raw column strings.
type CapabilityAttributes struct {
	// Pixel format attributes (pixel_formats)
	Components    int    `json:"components,omitzero" cbor:"components,omitempty"`
	BitsPerPixel  int    `json:"bits_per_pixel,omitzero" cbor:"bits_per_pixel,omitempty"`
	BitDepths     []int  `json:"bit_depths,omitzero" cbor:"bit_depths,omitempty"`
	BitDepthSpec  string `json:"bit_depth_spec,omitzero" cbor:"bit_depth_spec,omitempty"`
	HardwareFrame bool   `json:"hardware_frame,omitzero" cbor:"hardware_frame,omitempty"`
	Paletted      bool   `json:"paletted,omitzero" cbor:"paletted,omitempty"`
	Bitstream     bool   `json:"bitstream,omitzero" cbor:"bitstream,omitempty"`

	// Sample format attributes (sample_formats)
	BitDepth     int    `json:"bit_depth,omitzero" cbor:"bit_depth,omitempty"`
	SampleLayout string `json:"sample_layout,omitzero" cbor:"sample_layout,omitempty"`
	SampleType   string `json:"sample_type,omitzero" cbor:"sample_type,omitempty"`

	// Channel layout attributes (channel_layouts)
	ChannelCount int      `json:"channel_count,omitzero" cbor:"channel_count,omitempty"`
	Channels     []string `json:"channels,omitzero" cbor:"channels,omitempty"`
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

// FallbackChannelDescriptions returns a defensive copy of the built-in FFmpeg
// individual channel label map (FL, FR, FC, LFE, ...).
func FallbackChannelDescriptions() map[string]string {
	return maps.Clone(fallbackChannelDescriptions)
}

// ExplainSampleFormat returns a concise human-readable description for an
// FFmpeg audio sample format (e.g. fltp -> "32-bit IEEE float, planar").
func ExplainSampleFormat(name, depth string) string {
	lower := strings.ToLower(strings.TrimSpace(name))
	if desc, ok := knownSampleFormatDescriptions[lower]; ok {
		return desc
	}
	layout := "interleaved"
	if strings.HasSuffix(lower, "p") {
		layout = "planar"
	}
	trimmedDepth := strings.TrimSpace(depth)
	if trimmedDepth != "" && trimmedDepth != "-" {
		return trimmedDepth + "-bit " + layout + " sample format"
	}
	return layout + " sample format"
}

// ParseSampleFormatAttributes extracts structured bit depth, memory layout, and
// numeric sample type from an FFmpeg sample_formats row.
func ParseSampleFormatAttributes(name, depth string) *CapabilityAttributes {
	lower := strings.ToLower(strings.TrimSpace(name))
	if lower == "" {
		return nil
	}
	attr := &CapabilityAttributes{
		SampleLayout: "interleaved",
	}
	if strings.HasSuffix(lower, "p") && lower != "dsd" {
		attr.SampleLayout = "planar"
	}
	if n, err := strconv.Atoi(strings.TrimSpace(depth)); err == nil && n > 0 {
		attr.BitDepth = n
	}
	base := strings.TrimSuffix(lower, "p")
	switch {
	case strings.HasPrefix(base, "u"):
		attr.SampleType = "unsigned_int"
	case strings.HasPrefix(base, "s"):
		attr.SampleType = "signed_int"
	case base == "flt":
		attr.SampleType = "float"
	case base == "dbl":
		attr.SampleType = "double"
	case strings.HasPrefix(lower, "dsd"):
		attr.SampleType = "dsd"
		attr.SampleLayout = "packed"
	}
	return attr
}

// ExplainChannelLayout expands an FFmpeg channel decomposition string
// (e.g. "FL+FR+FC+LFE+BL+BR") into a readable summary with channel count.
func ExplainChannelLayout(decomp string, chanMap map[string]string) string {
	trimmed := strings.TrimSpace(decomp)
	if trimmed == "" || trimmed == "-" {
		return "-"
	}
	if chanMap == nil {
		chanMap = fallbackChannelDescriptions
	}
	parts := strings.Split(trimmed, "+")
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
	if len(resolved) == 0 || !anyKnown {
		return trimmed
	}
	return fmt.Sprintf("%d ch (%s)", len(resolved), strings.Join(resolved, " + "))
}

// ParseChannelLayoutAttributes extracts channel count and individual channel
// tokens from an FFmpeg channel_layouts decomposition string.
func ParseChannelLayoutAttributes(decomp string) *CapabilityAttributes {
	trimmed := strings.TrimSpace(decomp)
	if trimmed == "" || trimmed == "-" {
		return nil
	}
	var channels []string
	for raw := range strings.SplitSeq(trimmed, "+") {
		if tok := strings.TrimSpace(raw); tok != "" {
			channels = append(channels, tok)
		}
	}
	if len(channels) == 0 {
		return nil
	}
	return &CapabilityAttributes{
		ChannelCount: len(channels),
		Channels:     channels,
	}
}

// ParsePixelFormatAttributes extracts component count, bits-per-pixel, per-plane
// bit depths, and hardware/paletted/bitstream flags from a pixel_formats row.
func ParsePixelFormatAttributes(flags, desc string) *CapabilityAttributes {
	fields := strings.Fields(desc)
	attr := &CapabilityAttributes{}
	hasAny := false
	if len(fields) >= 1 {
		if n, err := strconv.Atoi(fields[0]); err == nil && n > 0 {
			attr.Components = n
			hasAny = true
		}
	}
	if len(fields) >= 2 {
		if n, err := strconv.Atoi(fields[1]); err == nil && n > 0 {
			attr.BitsPerPixel = n
			hasAny = true
		}
	}
	if len(fields) >= 3 {
		spec := strings.Join(fields[2:], " ")
		if spec != "" && spec != "-" {
			attr.BitDepthSpec = spec
			hasAny = true
			for part := range strings.SplitSeq(spec, "-") {
				if n, err := strconv.Atoi(strings.TrimSpace(part)); err == nil && n > 0 {
					attr.BitDepths = append(attr.BitDepths, n)
				}
			}
		}
	}
	lowerFlags := strings.ToLower(flags)
	if isHardwareCapabilityFlags("pixel_formats", flags) {
		attr.HardwareFrame = true
		hasAny = true
	}
	if strings.Contains(lowerFlags, "paletted") {
		attr.Paletted = true
		hasAny = true
	}
	if strings.Contains(lowerFlags, "bitstream") {
		attr.Bitstream = true
		hasAny = true
	}
	if !hasAny {
		return nil
	}
	return attr
}

// ExplainPixelFormat formats a concise human-readable summary for a pixel_formats
// row (e.g. "3 components, 12 bpp, bit depths 8-8-8" or "hardware accelerated frame").
func ExplainPixelFormat(flags, desc string) string {
	attr := ParsePixelFormatAttributes(flags, desc)
	if attr == nil {
		return ""
	}
	var parts []string
	if attr.HardwareFrame {
		parts = append(parts, "hardware accelerated frame")
	}
	if attr.Components > 0 {
		parts = append(parts, fmt.Sprintf("%d components", attr.Components))
	}
	if attr.BitsPerPixel > 0 {
		parts = append(parts, fmt.Sprintf("%d bpp", attr.BitsPerPixel))
	}
	if attr.BitDepthSpec != "" {
		parts = append(parts, "bit depths "+attr.BitDepthSpec)
	}
	if attr.Paletted {
		parts = append(parts, "paletted")
	}
	if attr.Bitstream {
		parts = append(parts, "bitstream")
	}
	return strings.Join(parts, ", ")
}

// ExplainCapabilityEntry returns a human-readable explanation and structured
// attributes for FFmpeg capability kinds whose raw description uses compact
// column notation (pixel_formats, sample_formats, channel_layouts).
func ExplainCapabilityEntry(kind string, e CapabilityEntry, chanMap map[string]string) (string, *CapabilityAttributes) {
	canonical := normalizeClassifyKind(kind)
	switch canonical {
	case "pixel_formats":
		attr := ParsePixelFormatAttributes(e.Flags, e.Description)
		return ExplainPixelFormat(e.Flags, e.Description), attr
	case "sample_formats":
		attr := ParseSampleFormatAttributes(e.Name, e.Description)
		return ExplainSampleFormat(e.Name, e.Description), attr
	case "channel_layouts":
		attr := ParseChannelLayoutAttributes(e.Description)
		explained := ExplainChannelLayout(e.Description, chanMap)
		if explained == "-" {
			explained = ""
		}
		return explained, attr
	default:
		return "", nil
	}
}
