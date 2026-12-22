package preflight

import (
	"context"
	"regexp"
	"strings"

	apperrors "github.com/FroyoCatqwq/OneMoreFFmpeg/internal/core/errors"
	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/core/model"
	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/feature/capabilities"
)

var codecDescPattern = regexp.MustCompile(`\(codec\s+([A-Za-z0-9_.-]+)\)`)

type declaredCatalog struct {
	encoders map[string]model.CapabilityEntry
	decoders map[string]model.CapabilityEntry
	hwaccels map[string]model.CapabilityEntry
	filters  map[string]model.CapabilityEntry
	muxers   map[string]model.CapabilityEntry
}

func (d declaredCatalog) hasEncoder(name string) bool { _, ok := d.encoders[name]; return ok }
func (d declaredCatalog) hasDecoder(name string) bool { _, ok := d.decoders[name]; return ok }
func (d declaredCatalog) hasHWAccel(name string) bool { _, ok := d.hwaccels[name]; return ok }
func (d declaredCatalog) hasFilter(name string) bool  { _, ok := d.filters[name]; return ok }
func (d declaredCatalog) hasFormat(name string) bool  { _, ok := d.muxers[name]; return ok }

// encoderMediaType derives video | audio | image | subtitle directly from
// FFmpeg's declared encoder flags and description (no hardcoded encoder lists).
func (d declaredCatalog) encoderMediaType(name string) string {
	entry, ok := d.encoders[name]
	if !ok {
		return "video"
	}
	switch {
	case strings.HasPrefix(entry.Flags, "A"):
		return "audio"
	case strings.HasPrefix(entry.Flags, "S"):
		return "subtitle"
	case strings.HasPrefix(entry.Flags, "V"):
		if isImageDescription(entry.Description) {
			return "image"
		}
		return "video"
	default:
		return "video"
	}
}

func (d declaredCatalog) isExperimentalEncoder(name string) bool {
	entry, ok := d.encoders[name]
	if !ok {
		return false
	}
	if strings.Contains(strings.ToLower(entry.Flags), "experimental") {
		return true
	}
	return len(entry.Flags) >= 4 && entry.Flags[3] == 'X' && !strings.Contains(entry.Flags, ",")
}

// encoderCodecFamily extracts the canonical codec ID from FFmpeg's "(codec X)"
// annotation in the encoder description, falling back to the encoder name.
func (d declaredCatalog) encoderCodecFamily(name string) string {
	if entry, ok := d.encoders[name]; ok {
		if m := codecDescPattern.FindStringSubmatch(entry.Description); len(m) == 2 {
			return strings.ToLower(m[1])
		}
	}
	return strings.ToLower(strings.TrimSpace(name))
}

func (d declaredCatalog) decoderMediaType(name string) string {
	entry, ok := d.decoders[name]
	if !ok {
		return "video"
	}
	switch {
	case strings.HasPrefix(entry.Flags, "A"):
		return "audio"
	case strings.HasPrefix(entry.Flags, "S"):
		return "subtitle"
	default:
		return "video"
	}
}

func (d declaredCatalog) decoderCodecFamily(name string) string {
	if entry, ok := d.decoders[name]; ok {
		if m := codecDescPattern.FindStringSubmatch(entry.Description); len(m) == 2 {
			return strings.ToLower(m[1])
		}
	}
	return strings.ToLower(strings.TrimSpace(name))
}

func (d declaredCatalog) filterMediaType(name string) string {
	if entry, ok := d.filters[name]; ok {
		if strings.Contains(entry.Description, "A->A") || strings.Contains(entry.Description, "|->A") {
			return "audio"
		}
	}
	return "video"
}

// findPreferredEncoderForCodec dynamically locates a declared encoder for the
// given codec ID, preferring non-experimental software encoders first.
func (d declaredCatalog) findPreferredEncoderForCodec(codecID string) string {
	want := strings.ToLower(strings.TrimSpace(codecID))
	if want == "" {
		return ""
	}
	var sw, hw, exp string
	for _, name := range sortedKeys(d.encoders) {
		if d.encoderCodecFamily(name) != want && !strings.EqualFold(name, want) {
			continue
		}
		if d.isExperimentalEncoder(name) {
			if exp == "" {
				exp = name
			}
			continue
		}
		if isHardwareEncoder(name) {
			if hw == "" {
				hw = name
			}
			continue
		}
		if strings.EqualFold(name, want) {
			return name
		}
		if sw == "" {
			sw = name
		}
	}
	if sw != "" {
		return sw
	}
	if hw != "" {
		return hw
	}
	return exp
}

func isImageDescription(desc string) bool {
	lower := strings.ToLower(desc)
	for _, kw := range []string{
		" image",
		"bitmap",
		"pixmap",
		"portable network graphics",
		"graphics interchange format",
		"flexible image",
		"sun rasterfile",
		"x-face",
		"jpeg",
		"webp",
		"qoi",
		"targa",
		"tiff",
		"exr",
		"bmp",
		"xpm",
		"xbm",
		"xwd",
	} {
		if strings.Contains(lower, kw) {
			return true
		}
	}
	return false
}

func (r *Runner) collectDeclaredCatalog(ctx context.Context, opts Options, scope string) (declaredCatalog, []model.Warning, error) {
	cat := declaredCatalog{
		encoders: map[string]model.CapabilityEntry{},
		decoders: map[string]model.CapabilityEntry{},
		hwaccels: map[string]model.CapabilityEntry{},
		filters:  map[string]model.CapabilityEntry{},
		muxers:   map[string]model.CapabilityEntry{},
	}
	collector := r.Collector
	if collector == nil {
		collector = capabilities.New()
	}
	capOpts := capabilities.Options{
		Installation: opts.Installation,
		NoCache:      opts.NoCache,
		Refresh:      opts.Refresh,
		CacheDir:     opts.CacheDir,
	}

	kinds := requiredCapabilityKinds(scope, opts)
	seen := map[string]bool{}
	var warnings []model.Warning
	for _, kind := range kinds {
		if seen[kind] {
			continue
		}
		seen[kind] = true
		list, err := collector.CollectList(ctx, capOpts, kind)
		if err != nil {
			return cat, warnings, err
		}
		for _, w := range list.Warnings {
			if w.Code != string(apperrors.W1001) {
				warnings = append(warnings, w)
			}
		}
		target := make(map[string]model.CapabilityEntry, len(list.Entries))
		for _, entry := range list.Entries {
			target[entry.Name] = entry
		}
		switch kind {
		case "encoders":
			cat.encoders = target
		case "decoders":
			cat.decoders = target
		case "hwaccels":
			cat.hwaccels = target
		case "filters":
			cat.filters = target
		case "muxers":
			cat.muxers = target
		}
	}
	return cat, warnings, nil
}

func requiredCapabilityKinds(scope string, opts Options) []string {
	switch scope {
	case "format":
		return []string{"encoders", "muxers", "filters"}
	case "targeted":
		var kinds []string
		if len(requestedEncoders(opts)) > 0 {
			kinds = append(kinds, "encoders", "filters")
		}
		if len(opts.Decoders) > 0 {
			kinds = append(kinds, "decoders", "encoders", "filters")
		}
		if len(opts.HWAccels) > 0 {
			kinds = append(kinds, "hwaccels", "filters")
		}
		if len(opts.Filters) > 0 {
			kinds = append(kinds, "filters")
		}
		if strings.TrimSpace(opts.Format) != "" {
			kinds = append(kinds, "muxers", "encoders", "filters")
		}
		return kinds
	case "auto", "hardware", "all":
		kinds := []string{"encoders", "hwaccels", "filters"}
		if strings.TrimSpace(opts.Format) != "" {
			kinds = append(kinds, "muxers")
		}
		return kinds
	default:
		return []string{"encoders", "filters"}
	}
}

type muxerDefaults struct {
	MimeType        string
	DefaultVideo    string
	DefaultAudio    string
	DefaultSubtitle string
	Codecs          []string
	Extensions      []string
}

func (r *Runner) collectMuxerDefaults(ctx context.Context, opts Options, format string) muxerDefaults {
	collector := r.Collector
	if collector == nil {
		collector = capabilities.New()
	}
	help, err := collector.CollectHelp(ctx, capabilities.Options{
		Installation: opts.Installation,
		NoCache:      opts.NoCache,
		Refresh:      opts.Refresh,
		CacheDir:     opts.CacheDir,
	}, "muxer="+format)
	if err != nil || !help.Found {
		return muxerDefaults{}
	}
	var out muxerDefaults
	if help.MuxerDefaults != nil {
		out.MimeType = strings.ToLower(strings.TrimSpace(help.MuxerDefaults.MimeType))
		cleanCodec := func(v string) string {
			v = strings.ToLower(strings.TrimSpace(v))
			if v == "" || v == "none" {
				return ""
			}
			return v
		}
		out.DefaultVideo = cleanCodec(help.MuxerDefaults.DefaultVideoCodec)
		out.DefaultAudio = cleanCodec(help.MuxerDefaults.DefaultAudioCodec)
		out.DefaultSubtitle = cleanCodec(help.MuxerDefaults.DefaultSubtitleCodec)
		for _, c := range []string{out.DefaultVideo, out.DefaultAudio, out.DefaultSubtitle} {
			if c != "" {
				out.Codecs = appendUnique(out.Codecs, c)
			}
		}
		for _, ext := range help.MuxerDefaults.CommonExtensions {
			if e := strings.ToLower(strings.TrimSpace(ext)); e != "" {
				out.Extensions = appendUnique(out.Extensions, e)
			}
		}
	}
	if len(out.Codecs) == 0 && len(out.Extensions) == 0 && out.MimeType == "" {
		out = parseMuxerDefaults(help.Summary + "\n" + help.Raw)
	}
	return out
}

func parseMuxerDefaults(summary string) muxerDefaults {
	var out muxerDefaults
	for line := range strings.SplitSeq(strings.ReplaceAll(summary, "\r\n", "\n"), "\n") {
		trimmed := strings.TrimSpace(line)
		lower := strings.ToLower(trimmed)
		switch {
		case strings.HasPrefix(lower, "mime type:"):
			out.MimeType = strings.ToLower(strings.TrimSuffix(strings.TrimSpace(trimmed[len("mime type:"):]), "."))
		case strings.HasPrefix(lower, "default video codec:"):
			val := strings.ToLower(strings.TrimSuffix(strings.TrimSpace(trimmed[len("default video codec:"):]), "."))
			if val != "" && val != "none" {
				out.DefaultVideo = val
				out.Codecs = appendUnique(out.Codecs, val)
			}
		case strings.HasPrefix(lower, "default audio codec:"):
			val := strings.ToLower(strings.TrimSuffix(strings.TrimSpace(trimmed[len("default audio codec:"):]), "."))
			if val != "" && val != "none" {
				out.DefaultAudio = val
				out.Codecs = appendUnique(out.Codecs, val)
			}
		case strings.HasPrefix(lower, "default subtitle codec:"):
			val := strings.ToLower(strings.TrimSuffix(strings.TrimSpace(trimmed[len("default subtitle codec:"):]), "."))
			if val != "" && val != "none" {
				out.DefaultSubtitle = val
				out.Codecs = appendUnique(out.Codecs, val)
			}
		case strings.HasPrefix(lower, "common extensions:"):
			raw := strings.TrimSuffix(strings.TrimSpace(trimmed[len("common extensions:"):]), ".")
			for ext := range strings.SplitSeq(raw, ",") {
				if e := strings.ToLower(strings.TrimSpace(ext)); e != "" {
					out.Extensions = appendUnique(out.Extensions, e)
				}
			}
		}
	}
	return out
}

func isHardwareEncoder(name string) bool {
	lower := strings.ToLower(name)
	for _, suf := range []string{"_nvenc", "_amf", "_qsv", "_vaapi", "_vulkan", "_mf", "_d3d12va", "_videotoolbox", "_omx", "_v4l2m2m", "_rkmpp"} {
		if strings.HasSuffix(lower, suf) {
			return true
		}
	}
	return false
}

func inferBackend(name string) string {
	lower := strings.ToLower(name)
	switch {
	case strings.HasSuffix(lower, "_nvenc"):
		return "nvenc"
	case strings.HasSuffix(lower, "_cuvid") || strings.HasSuffix(lower, "_cuda") || strings.HasSuffix(lower, "_npp") || lower == "cuda":
		return "cuda"
	case strings.HasSuffix(lower, "_amf") || lower == "amf":
		return "amf"
	case strings.HasSuffix(lower, "_qsv") || lower == "qsv":
		return "qsv"
	case strings.HasSuffix(lower, "_vaapi") || lower == "vaapi":
		return "vaapi"
	case strings.HasSuffix(lower, "_vulkan") || lower == "vulkan" || lower == "libplacebo":
		return "vulkan"
	case strings.HasSuffix(lower, "_d3d12va") || lower == "d3d12va":
		return "d3d12va"
	case strings.HasSuffix(lower, "_mf"):
		return "mf"
	case strings.HasSuffix(lower, "_videotoolbox") || lower == "videotoolbox":
		return "videotoolbox"
	case lower == "d3d11va" || lower == "dxva2" || lower == "opencl" || lower == "vdpau":
		return lower
	default:
		return "cpu"
	}
}
