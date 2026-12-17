package capabilities

import (
	"strings"

	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/core/model"
)

const (
	// FFmpegDocsIndexURL is the official FFmpeg documentation portal.
	FFmpegDocsIndexURL   = "https://ffmpeg.org/documentation.html"
	FFmpegCodecsDocsURL  = "https://ffmpeg.org/ffmpeg-codecs.html"
	FFmpegFormatsDocsURL = "https://ffmpeg.org/ffmpeg-formats.html"
	FFmpegFiltersDocsURL = "https://ffmpeg.org/ffmpeg-filters.html"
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
	case "formats", "format":
		return "https://ffmpeg.org/ffmpeg-formats.html#Format-Options"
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
	case "format", "formats", "muxer", "demuxer":
		base = "https://ffmpeg.org/ffmpeg-formats.html"
	case "bsf":
		base = "https://ffmpeg.org/ffmpeg-bitstream-filters.html"
	case "protocol":
		base = "https://ffmpeg.org/ffmpeg-protocols.html"
	case "common-args":
		if queries, err := ParseCommonArgQueries(name); err == nil {
			return DocsURLForCommonArgs(queries, nil, "")
		}
		return "https://ffmpeg.org/ffmpeg-all.html#Options"
	default:
		return FFmpegDocsIndexURL
	}
	if name != "" {
		return base + "#" + name
	}
	return base
}

// DocsURLForCommonArgs maps one or more common FFmpeg parameter queries and
// their resolved option sections to the most appropriate FFmpeg manual page.
func DocsURLForCommonArgs(queries []CommonArgQuery, options []model.HelpOption, scopeTopic string) string {
	if strings.TrimSpace(scopeTopic) != "" {
		return DocsURLForTopic(scopeTopic)
	}
	if len(queries) == 1 {
		return DocsURLForCommonArg(queries[0], options, scopeTopic)
	}
	if len(options) > 0 {
		allAV := true
		hasCLI := false
		for _, opt := range options {
			sec := strings.TrimSpace(opt.Section)
			if sec == "" {
				continue
			}
			if !strings.HasSuffix(strings.ToLower(sec), "avoptions") {
				allAV = false
				hasCLI = true
			}
		}
		if allAV && !hasCLI {
			return "https://ffmpeg.org/ffmpeg-codecs.html"
		}
	}
	return "https://ffmpeg.org/ffmpeg-all.html#Options"
}

// DocsURLForCommonArg maps a common FFmpeg parameter query and its resolved
// option sections to the most specific official FFmpeg manual page and anchor.
func DocsURLForCommonArg(q CommonArgQuery, options []model.HelpOption, scopeTopic string) string {
	if strings.TrimSpace(scopeTopic) != "" {
		return DocsURLForTopic(scopeTopic)
	}
	sections := make([]string, 0, len(options))
	for _, opt := range options {
		sec := strings.TrimSpace(opt.Section)
		if sec != "" {
			sections = appendUniqueStr(sections, sec)
		}
	}
	if len(sections) == 1 {
		if url := docsURLForSectionName(sections[0]); url != "" {
			return url
		}
	}
	for _, sec := range sections {
		lower := strings.ToLower(sec)
		if !strings.HasSuffix(lower, "avoptions") || strings.HasPrefix(lower, "avcodeccontext") || strings.HasPrefix(lower, "avformatcontext") {
			if url := docsURLForSectionName(sec); url != "" {
				return url
			}
		}
	}
	if len(sections) > 1 {
		allAV := true
		for _, sec := range sections {
			if !strings.HasSuffix(sec, "AVOptions") {
				allAV = false
				break
			}
		}
		if allAV {
			return "https://ffmpeg.org/ffmpeg-codecs.html"
		}
	}
	switch q.BaseFlag {
	case "-s", "-vf", "-vcodec", "-vframes", "-vb", "-vq", "-vsync":
		return "https://ffmpeg.org/ffmpeg-all.html#Video-Options"
	case "-af", "-acodec", "-aframes", "-ab", "-ac", "-ar", "-aq", "-vol":
		return "https://ffmpeg.org/ffmpeg-all.html#Audio-Options"
	case "-i":
		return "https://ffmpeg.org/ffmpeg-all.html#Main-options"
	case "-scodec":
		return "https://ffmpeg.org/ffmpeg-all.html#Subtitle-Options"
	case "-bufsize", "-maxrate", "-bt", "-g":
		return "https://ffmpeg.org/ffmpeg-codecs.html#Codec-Options"
	case "-crf":
		return "https://ffmpeg.org/ffmpeg-codecs.html"
	}
	switch firstStreamTypeToken(q.StreamSpecifier) {
	case "v":
		return "https://ffmpeg.org/ffmpeg-all.html#Video-Options"
	case "a":
		return "https://ffmpeg.org/ffmpeg-all.html#Audio-Options"
	case "s":
		return "https://ffmpeg.org/ffmpeg-all.html#Subtitle-Options"
	}
	return "https://ffmpeg.org/ffmpeg-all.html#Options"
}

func docsURLForSectionName(section string) string {
	sec := strings.TrimSpace(section)
	if sec == "" {
		return ""
	}
	lower := strings.ToLower(sec)
	switch {
	case strings.HasPrefix(lower, "avcodeccontext"):
		return "https://ffmpeg.org/ffmpeg-codecs.html#Codec-Options"
	case strings.HasPrefix(lower, "avformatcontext"):
		return "https://ffmpeg.org/ffmpeg-formats.html#Format-Options"
	case strings.Contains(lower, "video options"):
		return "https://ffmpeg.org/ffmpeg-all.html#Video-Options"
	case strings.Contains(lower, "audio options"):
		return "https://ffmpeg.org/ffmpeg-all.html#Audio-Options"
	case strings.Contains(lower, "subtitle options"):
		return "https://ffmpeg.org/ffmpeg-all.html#Subtitle-Options"
	case strings.Contains(lower, "global options"), strings.Contains(lower, "per-file options"), strings.Contains(lower, "per-stream options"):
		return "https://ffmpeg.org/ffmpeg-all.html#Main-options"
	case strings.HasSuffix(lower, "avoptions"):
		comp := strings.TrimSpace(strings.TrimSuffix(sec, "AVOptions"))
		comp = strings.TrimSpace(strings.TrimSuffix(comp, "encoder"))
		comp = strings.TrimSpace(strings.TrimSuffix(comp, "decoder"))
		if comp != "" && !strings.ContainsAny(comp, " ()/") {
			return "https://ffmpeg.org/ffmpeg-codecs.html#" + comp
		}
		return "https://ffmpeg.org/ffmpeg-codecs.html"
	default:
		return ""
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
	case "formats", "muxers", "demuxers":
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
