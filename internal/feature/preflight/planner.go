package preflight

import (
	"slices"
	"strings"

	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/core/model"
)

type probeTask struct {
	Kind        string // hwaccel | encoder | decoder | filter
	Name        string
	MediaType   string
	CodecFamily string
	Backend     string
}

func planProbeTasks(scope string, opts Options, declared declaredCatalog, hw *model.HardwareData) []probeTask {
	_ = hw
	var tasks []probeTask
	seen := map[string]bool{}
	add := func(t probeTask) {
		key := t.Kind + ":" + t.Name
		if t.Name == "" || seen[key] {
			return
		}
		seen[key] = true
		tasks = append(tasks, t)
	}

	allowedMedia := normalizeMediaTypes(opts.MediaTypes)

	switch scope {
	case "targeted":
		for _, hwName := range opts.HWAccels {
			add(probeTask{Kind: "hwaccel", Name: hwName, MediaType: "hardware", Backend: hwName})
		}
		for _, enc := range expandRequestedEncoders(requestedEncoders(opts), declared, allowedMedia) {
			add(probeTask{
				Kind:        "encoder",
				Name:        enc,
				MediaType:   declared.encoderMediaType(enc),
				CodecFamily: declared.encoderCodecFamily(enc),
				Backend:     inferBackend(enc),
			})
		}
		for _, dec := range opts.Decoders {
			add(probeTask{
				Kind:        "decoder",
				Name:        dec,
				MediaType:   declared.decoderMediaType(dec),
				CodecFamily: declared.decoderCodecFamily(dec),
				Backend:     inferBackend(dec),
			})
		}
		for _, flt := range opts.Filters {
			add(probeTask{
				Kind:      "filter",
				Name:      flt,
				MediaType: declared.filterMediaType(flt),
				Backend:   inferBackend(flt),
			})
		}
		return tasks

	case "auto":
		if len(allowedMedia) == 0 {
			for _, hwName := range sortedKeys(declared.hwaccels) {
				add(probeTask{Kind: "hwaccel", Name: hwName, MediaType: "hardware", Backend: hwName})
			}
		}
		for _, enc := range allDeclaredHWEncoders(declared, allowedMedia) {
			add(probeTask{
				Kind:        "encoder",
				Name:        enc,
				MediaType:   declared.encoderMediaType(enc),
				CodecFamily: declared.encoderCodecFamily(enc),
				Backend:     inferBackend(enc),
			})
		}
		for _, enc := range autoBaselineSoftwareEncoders(declared, allowedMedia) {
			add(probeTask{
				Kind:        "encoder",
				Name:        enc,
				MediaType:   declared.encoderMediaType(enc),
				CodecFamily: declared.encoderCodecFamily(enc),
				Backend:     inferBackend(enc),
			})
		}
		for _, enc := range expandRequestedEncoders(requestedEncoders(opts), declared, allowedMedia) {
			add(probeTask{
				Kind:        "encoder",
				Name:        enc,
				MediaType:   declared.encoderMediaType(enc),
				CodecFamily: declared.encoderCodecFamily(enc),
				Backend:     inferBackend(enc),
			})
		}
		for _, dec := range opts.Decoders {
			add(probeTask{
				Kind:        "decoder",
				Name:        dec,
				MediaType:   declared.decoderMediaType(dec),
				CodecFamily: declared.decoderCodecFamily(dec),
				Backend:     inferBackend(dec),
			})
		}
		for _, flt := range opts.Filters {
			add(probeTask{
				Kind:      "filter",
				Name:      flt,
				MediaType: declared.filterMediaType(flt),
				Backend:   inferBackend(flt),
			})
		}
		return tasks

	case "hardware":
		for _, hwName := range sortedKeys(declared.hwaccels) {
			add(probeTask{Kind: "hwaccel", Name: hwName, MediaType: "hardware", Backend: hwName})
		}
		for _, enc := range allDeclaredHWEncoders(declared, allowedMedia) {
			add(probeTask{
				Kind:        "encoder",
				Name:        enc,
				MediaType:   declared.encoderMediaType(enc),
				CodecFamily: declared.encoderCodecFamily(enc),
				Backend:     inferBackend(enc),
			})
		}
		return tasks

	case "all":
		// When no --media-type filter is supplied, probe all declared hwaccels
		// alongside every non-experimental encoder (video, audio, image, subtitle).
		if len(allowedMedia) == 0 {
			for _, hwName := range sortedKeys(declared.hwaccels) {
				add(probeTask{Kind: "hwaccel", Name: hwName, MediaType: "hardware", Backend: hwName})
			}
		}
		for _, enc := range allNonExperimentalEncoders(declared, allowedMedia) {
			add(probeTask{
				Kind:        "encoder",
				Name:        enc,
				MediaType:   declared.encoderMediaType(enc),
				CodecFamily: declared.encoderCodecFamily(enc),
				Backend:     inferBackend(enc),
			})
		}
		// Include any explicitly requested decoders or filters combined with --all.
		for _, dec := range opts.Decoders {
			add(probeTask{
				Kind:        "decoder",
				Name:        dec,
				MediaType:   declared.decoderMediaType(dec),
				CodecFamily: declared.decoderCodecFamily(dec),
				Backend:     inferBackend(dec),
			})
		}
		for _, flt := range opts.Filters {
			add(probeTask{
				Kind:      "filter",
				Name:      flt,
				MediaType: declared.filterMediaType(flt),
				Backend:   inferBackend(flt),
			})
		}
		return tasks
	}

	return tasks
}

func expandRequestedEncoders(tokens []string, declared declaredCatalog, allowedMedia []string) []string {
	var out []string
	for _, tok := range tokens {
		if strings.EqualFold(tok, "all") {
			for _, name := range allNonExperimentalEncoders(declared, allowedMedia) {
				out = appendUnique(out, name)
			}
			continue
		}
		if strings.Contains(tok, "+") {
			for part := range strings.SplitSeq(tok, "+") {
				if p := strings.TrimSpace(part); p != "" {
					out = appendUnique(out, p)
				}
			}
			continue
		}
		out = appendUnique(out, tok)
	}
	return out
}

var defaultAutoSoftwareBaselineEncoders = []string{
	"libx264",
	"libx265",
	"libvpx-vp9",
	"libsvtav1",
	"mjpeg",
	"aac",
	"libmp3lame",
	"libopus",
	"flac",
	"png",
}

func autoBaselineSoftwareEncoders(declared declaredCatalog, allowedMedia []string) []string {
	var out []string
	for _, name := range defaultAutoSoftwareBaselineEncoders {
		if _, ok := declared.encoders[name]; !ok {
			continue
		}
		if declared.isExperimentalEncoder(name) {
			continue
		}
		if len(allowedMedia) > 0 && !slices.Contains(allowedMedia, declared.encoderMediaType(name)) {
			continue
		}
		out = appendUnique(out, name)
	}
	if len(out) == 0 && len(allDeclaredHWEncoders(declared, allowedMedia)) == 0 {
		for _, name := range allNonExperimentalEncoders(declared, allowedMedia) {
			out = appendUnique(out, name)
			if len(out) >= 4 {
				break
			}
		}
	}
	return out
}

func allDeclaredHWEncoders(declared declaredCatalog, allowedMedia []string) []string {
	var out []string
	for _, name := range sortedKeys(declared.encoders) {
		if !isHardwareEncoder(name) {
			continue
		}
		if len(allowedMedia) > 0 && !slices.Contains(allowedMedia, declared.encoderMediaType(name)) {
			continue
		}
		out = append(out, name)
	}
	return out
}

func allNonExperimentalEncoders(declared declaredCatalog, allowedMedia []string) []string {
	var out []string
	for _, name := range sortedKeys(declared.encoders) {
		if declared.isExperimentalEncoder(name) {
			continue
		}
		if len(allowedMedia) > 0 && !slices.Contains(allowedMedia, declared.encoderMediaType(name)) {
			continue
		}
		out = append(out, name)
	}
	return out
}
