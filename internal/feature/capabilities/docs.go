package capabilities

import "strings"

const (
	// FFmpegDocsIndexURL is the official FFmpeg documentation portal.
	FFmpegDocsIndexURL = "https://ffmpeg.org/documentation.html"
)

// DocsURLForTopic returns the official FFmpeg documentation page corresponding
// to a `ffmpeg -h <topic>` query (aligned with https://ffmpeg.org/documentation.html
// and https://ffmpeg.org/ffmpeg-all.html). For `<kind>=<name>` topics, a `#<name>`
// anchor is appended so users jump directly to the component section.
func DocsURLForTopic(topic string) string {
	raw := strings.TrimSpace(topic)
	lower := strings.ToLower(raw)
	switch lower {
	case "full":
		return "https://ffmpeg.org/ffmpeg-all.html"
	case "long", "basic", "common":
		return "https://ffmpeg.org/ffmpeg-all.html#Options"
	}
	kind, name, ok := strings.Cut(raw, "=")
	if !ok {
		return FFmpegDocsIndexURL
	}
	kind = strings.ToLower(strings.TrimSpace(kind))
	name = strings.TrimSpace(name)
	var base string
	switch kind {
	case "encoder", "decoder":
		base = "https://ffmpeg.org/ffmpeg-codecs.html"
	case "filter":
		base = "https://ffmpeg.org/ffmpeg-filters.html"
	case "muxer", "demuxer":
		base = "https://ffmpeg.org/ffmpeg-formats.html"
	case "bsf":
		base = "https://ffmpeg.org/ffmpeg-bitstream-filters.html"
	case "protocol":
		base = "https://ffmpeg.org/ffmpeg-protocols.html"
	default:
		return FFmpegDocsIndexURL
	}
	if name != "" {
		return base + "#" + name
	}
	return base
}

// DocsURLForKind returns the official FFmpeg documentation page corresponding
// to a capability list kind (aligned with https://ffmpeg.org/documentation.html).
func DocsURLForKind(kind string) string {
	switch strings.ToLower(strings.TrimSpace(kind)) {
	case "encoders", "decoders", "codecs":
		return "https://ffmpeg.org/ffmpeg-codecs.html"
	case "filters":
		return "https://ffmpeg.org/ffmpeg-filters.html"
	case "muxers", "demuxers":
		return "https://ffmpeg.org/ffmpeg-formats.html"
	case "devices":
		return "https://ffmpeg.org/ffmpeg-devices.html"
	case "protocols":
		return "https://ffmpeg.org/ffmpeg-protocols.html"
	case "bsfs":
		return "https://ffmpeg.org/ffmpeg-bitstream-filters.html"
	case "pixel_formats":
		return "https://ffmpeg.org/ffmpeg-scaler.html"
	case "channel_layouts", "sample_formats":
		return "https://ffmpeg.org/ffmpeg-utils.html"
	case "hwaccels":
		return "https://ffmpeg.org/ffmpeg.html"
	case "buildconf":
		return "https://ffmpeg.org/general.html"
	default:
		return FFmpegDocsIndexURL
	}
}
