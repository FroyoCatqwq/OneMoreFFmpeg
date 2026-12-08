package capabilities

import "strings"

const (
	// FFmpegDocsIndexURL is the official FFmpeg documentation portal.
	FFmpegDocsIndexURL = "https://ffmpeg.org/documentation.html"
)

// DocsURLForTopic returns the official FFmpeg documentation page corresponding
// to a `ffmpeg -h <topic>` query (aligned with https://ffmpeg.org/documentation.html).
func DocsURLForTopic(topic string) string {
	trimmed := strings.ToLower(strings.TrimSpace(topic))
	switch trimmed {
	case "full", "long":
		return "https://ffmpeg.org/ffmpeg-all.html"
	}
	kind, _, ok := strings.Cut(trimmed, "=")
	if !ok {
		return FFmpegDocsIndexURL
	}
	switch kind {
	case "encoder", "decoder":
		return "https://ffmpeg.org/ffmpeg-codecs.html"
	case "filter":
		return "https://ffmpeg.org/ffmpeg-filters.html"
	case "muxer", "demuxer":
		return "https://ffmpeg.org/ffmpeg-formats.html"
	case "bsf":
		return "https://ffmpeg.org/ffmpeg-bitstream-filters.html"
	case "protocol":
		return "https://ffmpeg.org/ffmpeg-protocols.html"
	default:
		return FFmpegDocsIndexURL
	}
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
