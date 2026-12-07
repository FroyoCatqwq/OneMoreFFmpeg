package model

var capabilityKinds = map[string]bool{
	"muxers": true, "demuxers": true, "devices": true,
	"decoders": true, "encoders": true, "filters": true,
	"pixel_formats": true, "channel_layouts": true, "sample_formats": true,
}

// IsCapabilityKind reports whether kind is a supported single-list query.
func IsCapabilityKind(kind string) bool { return capabilityKinds[kind] }

// CapabilityKinds returns the supported --only values in a stable order.
func CapabilityKinds() []string {
	return []string{
		"muxers", "demuxers", "devices", "decoders", "encoders", "filters",
		"pixel_formats", "channel_layouts", "sample_formats",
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
		"-muxers",
		"-demuxers",
		"-devices",
		"-decoders",
		"-encoders",
		"-filters",
		"-pix_fmts",
		"-layouts",
		"-sample_fmts",
	}
}
