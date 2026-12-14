package model

import "strings"

var capabilityKinds = map[string]bool{
	"formats": true, "muxers": true, "demuxers": true, "devices": true,
	"decoders": true, "encoders": true, "codecs": true, "filters": true,
	"hwaccels": true, "protocols": true, "bsfs": true,
	"pixel_formats": true, "channel_layouts": true, "sample_formats": true,
	"buildconf": true,
}

var capabilityKindAliases = map[string]string{
	"format":          "formats",
	"formats":         "formats",
	"muxer":           "muxers",
	"muxers":          "muxers",
	"demuxer":         "demuxers",
	"demuxers":        "demuxers",
	"device":          "devices",
	"devices":         "devices",
	"decoder":         "decoders",
	"decoders":        "decoders",
	"encoder":         "encoders",
	"encoders":        "encoders",
	"codec":           "codecs",
	"codecs":          "codecs",
	"filter":          "filters",
	"filters":         "filters",
	"hwaccel":         "hwaccels",
	"hwaccels":        "hwaccels",
	"protocol":        "protocols",
	"protocols":       "protocols",
	"bsf":             "bsfs",
	"bsfs":            "bsfs",
	"pix-fmts":        "pixel_formats",
	"pix_fmts":        "pixel_formats",
	"pixel-formats":   "pixel_formats",
	"pixel_formats":   "pixel_formats",
	"layout":          "channel_layouts",
	"layouts":         "channel_layouts",
	"channel-layouts": "channel_layouts",
	"channel_layouts": "channel_layouts",
	"sample-fmts":     "sample_formats",
	"sample_fmts":     "sample_formats",
	"sample-formats":  "sample_formats",
	"sample_formats":  "sample_formats",
	"buildconf":       "buildconf",
	"build-conf":      "buildconf",
}

// IsCapabilityKind reports whether kind is a supported single-list query.
func IsCapabilityKind(kind string) bool { return capabilityKinds[kind] }

// ResolveCapabilityKind normalizes a kind name or CLI alias to its canonical kind.
func ResolveCapabilityKind(raw string) (string, bool) {
	canonical, ok := capabilityKindAliases[strings.ToLower(strings.TrimSpace(raw))]
	return canonical, ok
}

// CapabilityKinds returns the supported --only values in a stable order.
func CapabilityKinds() []string {
	return []string{
		"formats", "muxers", "demuxers", "devices", "decoders", "encoders", "codecs", "filters",
		"hwaccels", "protocols", "bsfs",
		"pixel_formats", "channel_layouts", "sample_formats", "buildconf",
	}
}

// CapabilityCommandKeys returns the ordered FFmpeg capability command keys
// expected for a full probe of the given help topic.
func CapabilityCommandKeys(topic string) []string {
	return []string{
		"-L",
		"-license",
		"-h " + topic,
		"-version",
		"-formats",
		"-muxers",
		"-demuxers",
		"-devices",
		"-decoders",
		"-encoders",
		"-codecs",
		"-filters",
		"-hwaccels",
		"-protocols",
		"-bsfs",
		"-pix_fmts",
		"-layouts",
		"-sample_fmts",
		"-buildconf",
	}
}
