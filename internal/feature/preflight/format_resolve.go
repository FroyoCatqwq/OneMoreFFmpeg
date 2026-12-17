package preflight

import (
	"context"
	"slices"
	"strings"
)

// resolvedFormat describes an output format requested via `--format` after
// resolving container/image extension aliases against the active FFmpeg build's
// declared muxers (including `image2` Common extensions such as jpg/png/bmp).
type resolvedFormat struct {
	InputName           string   // user-supplied format name (e.g. "jpg", "png", "mp4", "mkv")
	MuxerName           string   // actual FFmpeg muxer name (e.g. "image2", "mp4", "matroska")
	FileExt             string   // output file extension with leading dot (e.g. ".jpg", ".png", ".out")
	Declared            bool     // whether this FFmpeg build supports the resolved muxer
	IsImageExtension    bool     // true when resolved from image2 Common extensions (jpg, png, bmp, ...)
	SupportsAttachedPic bool     // true for audio containers supporting embedded cover art (e.g. flac, mp3, m4a, mka, wma)
	RequiredCodecFam    string   // for single-codec image extensions (e.g. jpg -> "mjpeg", png -> "png")
	DefaultMediaTypes   []string // natural media categories for this format: image | audio | audio+image | subtitle | video+audio+subtitle
	MuxerDefaults       muxerDefaults
	ResolutionHint      string
}

var containerExtensionAliases = map[string][]string{
	"mkv":  {"matroska"},
	"mk3d": {"matroska"},
	"mka":  {"matroska"},
	"mks":  {"matroska"},
	"ts":   {"mpegts"},
	"m2ts": {"mpegts"},
	"mts":  {"mpegts"},
	"m2t":  {"mpegts"},
	"m4v":  {"mp4"},
	"m4a":  {"ipod", "mp4"},
	"m4b":  {"ipod", "mp4"},
	"qt":   {"mov"},
	"wmv":  {"asf"},
	"wma":  {"asf"},
	"vtt":  {"webvtt"},
	"ssa":  {"ass"},
	"mpg":  {"mpeg"},
	"vob":  {"vob", "dvd", "mpeg"},
	"aac":  {"adts"},
	"ogv":  {"ogv", "ogg"},
	"ogm":  {"ogg"},
	"3g2":  {"3gp2", "3gp"},
	"rmvb": {"rm"},
	"y4m":  {"yuv4mpegpipe"},
}

// imageExtensionCodecFamily maps image2 extensions whose FFmpeg canonical codec
// family name differs from the extension string itself. Extensions whose name
// already matches a declared codec family (e.g. png, bmp, exr, qoi, tiff, hdr,
// dpx, ppm, pgm, pbm, pam, pcx, sgi, xbm, xwd, xface, vbn, wbmp, pfm, phm) are
// matched dynamically against `declared.encoders` without needing an entry here.
var imageExtensionCodecFamily = map[string]string{
	"jpg":  "mjpeg",
	"jpeg": "mjpeg",
	"ljpg": "ljpeg",
	"tif":  "tiff",
	"tga":  "targa",
	"jp2":  "jpeg2000",
	"j2c":  "jpeg2000",
	"j2k":  "jpeg2000",
	"jls":  "jpegls",
	"jxl":  "jpegxl",
	"avif": "av1",
	"sun":  "sunrast",
	"ras":  "sunrast",
	"rs":   "sunrast",
	"im1":  "sunrast",
	"im8":  "sunrast",
	"im24": "sunrast",
	"pix":  "alias_pix",
}

func (r *Runner) resolveOutputFormat(ctx context.Context, opts Options, rawFormat string, declared declaredCatalog) resolvedFormat {
	input := strings.TrimSpace(rawFormat)
	lower := strings.ToLower(strings.TrimPrefix(input, "."))

	spec := resolvedFormat{
		InputName: input,
		MuxerName: lower,
		FileExt:   ".out",
	}

	// 1. Exact FFmpeg declared muxer match (mp4, matroska, webm, webp, gif, apng, mp3, srt, image2, ...).
	if declared.hasFormat(lower) {
		spec.Declared = true
		spec.MuxerName = lower
		spec.MuxerDefaults = r.collectMuxerDefaults(ctx, opts, lower)
		if len(spec.MuxerDefaults.Extensions) > 0 {
			spec.FileExt = "." + spec.MuxerDefaults.Extensions[0]
		}
		spec.DefaultMediaTypes, spec.SupportsAttachedPic = classifyFormatMediaTypes(spec, declared)
		return spec
	}

	// 2. Dynamic image2 Common extensions match (jpg, jpeg, png, bmp, tiff, exr, qoi, jxl, ...).
	if declared.hasFormat("image2") {
		img2Defaults := r.collectMuxerDefaults(ctx, opts, "image2")
		if slices.Contains(img2Defaults.Extensions, lower) {
			spec.Declared = true
			spec.MuxerName = "image2"
			spec.FileExt = "." + lower
			spec.IsImageExtension = true
			spec.MuxerDefaults = img2Defaults
			spec.RequiredCodecFam = resolveImageExtensionCodecFamily(lower, declared)
			spec.DefaultMediaTypes = []string{"image"}
			spec.ResolutionHint = "resolved via FFmpeg image2 muxer (." + lower + ")"
			return spec
		}
	}

	// 3. Common container file extension alias (mkv -> matroska, ts -> mpegts, m4a -> ipod/mp4, vtt -> webvtt, ...).
	if candidates, ok := containerExtensionAliases[lower]; ok {
		for _, cand := range candidates {
			if declared.hasFormat(cand) {
				spec.Declared = true
				spec.MuxerName = cand
				spec.FileExt = "." + lower
				spec.MuxerDefaults = r.collectMuxerDefaults(ctx, opts, cand)
				spec.DefaultMediaTypes, spec.SupportsAttachedPic = classifyFormatMediaTypes(spec, declared)
				spec.ResolutionHint = "resolved extension ." + lower + " to FFmpeg muxer " + cand
				return spec
			}
		}
	}

	spec.Declared = false
	spec.DefaultMediaTypes = []string{"video", "audio", "subtitle"}
	return spec
}

func resolveImageExtensionCodecFamily(ext string, declared declaredCatalog) string {
	if mapped, ok := imageExtensionCodecFamily[ext]; ok {
		return mapped
	}
	if enc := declared.findPreferredEncoderForCodec(ext); enc != "" {
		return declared.encoderCodecFamily(enc)
	}
	return ext
}

// classifyFormatMediaTypes derives the natural media category of a muxer
// directly from FFmpeg's declared MIME type and default video/audio/subtitle
// codecs:
//   - image formats                      -> ["image"], false
//   - audio + cover-art formats          -> ["audio", "image"], true
//   - audio-only formats                 -> ["audio"], false
//   - subtitle formats                   -> ["subtitle"], false
//   - video/multi-stream containers      -> ["video", "audio", "subtitle"], false
func classifyFormatMediaTypes(spec resolvedFormat, declared declaredCatalog) ([]string, bool) {
	if spec.IsImageExtension {
		return []string{"image"}, false
	}
	lowerMux := strings.ToLower(spec.MuxerName)
	if strings.HasPrefix(lowerMux, "image2") {
		return []string{"image"}, false
	}

	supportsCoverArt := func() bool {
		if spec.MuxerDefaults.DefaultVideo != "" {
			if enc := declared.findPreferredEncoderForCodec(spec.MuxerDefaults.DefaultVideo); enc != "" && declared.encoderMediaType(enc) == "image" {
				return true
			}
			// Audio-focused aliases of multi-stream containers (m4a/ipod, mka/matroska, wma/asf, ogg)
			// also carry attached picture cover art cleanly.
			switch lowerMux {
			case "ipod", "mp4", "matroska", "asf", "ogg", "flac", "mp3", "wv", "aiff":
				return true
			}
		}
		return false
	}

	mime := strings.ToLower(strings.TrimSpace(spec.MuxerDefaults.MimeType))
	switch {
	case strings.HasPrefix(mime, "image/"):
		return []string{"image"}, false
	case strings.HasPrefix(mime, "audio/"):
		if supportsCoverArt() {
			return []string{"audio", "image"}, true
		}
		return []string{"audio"}, false
	case strings.HasPrefix(mime, "text/") || strings.Contains(mime, "subrip") || strings.Contains(mime, "subtitle"):
		return []string{"subtitle"}, false
	}

	// Special-case audio/subtitle aliases on multi-stream containers (e.g. mka/mks).
	switch strings.ToLower(strings.TrimPrefix(spec.InputName, ".")) {
	case "mka", "m4a", "wma":
		if supportsCoverArt() {
			return []string{"audio", "image"}, true
		}
		return []string{"audio"}, false
	case "mks":
		return []string{"subtitle"}, false
	}

	hasVideo := spec.MuxerDefaults.DefaultVideo != ""
	hasAudio := spec.MuxerDefaults.DefaultAudio != ""
	hasSub := spec.MuxerDefaults.DefaultSubtitle != ""

	if hasSub && !hasVideo && !hasAudio {
		return []string{"subtitle"}, false
	}
	if hasAudio && !hasVideo && !hasSub {
		return []string{"audio"}, false
	}
	if hasVideo && !hasAudio && !hasSub {
		if enc := declared.findPreferredEncoderForCodec(spec.MuxerDefaults.DefaultVideo); enc != "" && declared.encoderMediaType(enc) == "image" {
			return []string{"image"}, false
		}
	}

	return []string{"video", "audio", "subtitle"}, false
}

func effectiveFormatMediaTypes(opts Options, spec resolvedFormat) []string {
	if len(opts.MediaTypes) > 0 {
		return normalizeMediaTypes(opts.MediaTypes)
	}
	return spec.DefaultMediaTypes
}

func normalizeMediaTypes(inputs []string) []string {
	var out []string
	for _, raw := range inputs {
		v := strings.ToLower(strings.TrimSpace(raw))
		if v != "" && !slices.Contains(out, v) {
			out = append(out, v)
		}
	}
	return out
}
