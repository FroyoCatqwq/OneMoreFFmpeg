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

	if scope == "targeted" {
		for _, hwName := range opts.HWAccels {
			add(probeTask{Kind: "hwaccel", Name: hwName, MediaType: "hardware", Backend: hwName})
		}
		for _, enc := range expandRequestedEncoders(requestedEncoders(opts), declared) {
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
	}

	// 1. HWAccels derived from FFmpeg's declared hwaccels.
	switch scope {
	case "auto":
		for _, hwName := range autoCandidateHWAccels(hw, declared) {
			add(probeTask{Kind: "hwaccel", Name: hwName, MediaType: "hardware", Backend: hwName})
		}
	case "hardware", "all":
		for _, hwName := range sortedKeys(declared.hwaccels) {
			add(probeTask{Kind: "hwaccel", Name: hwName, MediaType: "hardware", Backend: hwName})
		}
	}

	// 2. Hardware encoders discovered dynamically from FFmpeg's declared encoders.
	switch scope {
	case "auto":
		for _, enc := range autoCandidateHWEncoders(hw, declared) {
			add(probeTask{
				Kind:        "encoder",
				Name:        enc,
				MediaType:   declared.encoderMediaType(enc),
				CodecFamily: declared.encoderCodecFamily(enc),
				Backend:     inferBackend(enc),
			})
		}
	case "hardware", "all":
		for _, enc := range allDeclaredHWEncoders(declared) {
			add(probeTask{
				Kind:        "encoder",
				Name:        enc,
				MediaType:   declared.encoderMediaType(enc),
				CodecFamily: declared.encoderCodecFamily(enc),
				Backend:     inferBackend(enc),
			})
		}
	}

	// 3. Software encoders discovered dynamically from FFmpeg's declared encoders.
	if scope == "auto" {
		for _, enc := range dynamicBaselineSWEncoders(declared, 4, 2) {
			add(probeTask{
				Kind:        "encoder",
				Name:        enc,
				MediaType:   declared.encoderMediaType(enc),
				CodecFamily: declared.encoderCodecFamily(enc),
				Backend:     "cpu",
			})
		}
	}
	if scope == "all" {
		for _, enc := range dynamicBaselineSWEncoders(declared, 8, 4) {
			add(probeTask{
				Kind:        "encoder",
				Name:        enc,
				MediaType:   declared.encoderMediaType(enc),
				CodecFamily: declared.encoderCodecFamily(enc),
				Backend:     "cpu",
			})
		}
		for _, flt := range dynamicSampleFilters(declared) {
			add(probeTask{
				Kind:      "filter",
				Name:      flt,
				MediaType: declared.filterMediaType(flt),
				Backend:   inferBackend(flt),
			})
		}
	}

	return tasks
}

func expandRequestedEncoders(tokens []string, declared declaredCatalog) []string {
	var out []string
	for _, tok := range tokens {
		if strings.EqualFold(tok, "all") {
			for _, name := range sortedKeys(declared.encoders) {
				if !declared.isExperimentalEncoder(name) {
					out = appendUnique(out, name)
				}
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

func autoCandidateHWAccels(hw *model.HardwareData, declared declaredCatalog) []string {
	var candidates []string
	if hw != nil && len(hw.CandidateBackends) > 0 {
		for _, b := range hw.CandidateBackends {
			if b == "nvenc" {
				b = "cuda"
			}
			if declared.hasHWAccel(b) && !slices.Contains(candidates, b) {
				candidates = append(candidates, b)
			}
		}
	}
	if len(candidates) == 0 {
		for _, name := range sortedKeys(declared.hwaccels) {
			candidates = append(candidates, name)
			if len(candidates) >= 5 {
				break
			}
		}
	}
	return candidates
}

// autoCandidateHWEncoders scans ALL declared hardware encoders in this FFmpeg
// build whose backend matches the host's candidate hardware backends.
func autoCandidateHWEncoders(hw *model.HardwareData, declared declaredCatalog) []string {
	allowedBackends := map[string]bool{}
	if hw != nil {
		for _, b := range hw.CandidateBackends {
			switch b {
			case "nvenc", "cuda":
				allowedBackends["nvenc"] = true
			case "amf":
				allowedBackends["amf"] = true
			case "qsv":
				allowedBackends["qsv"] = true
			case "vaapi":
				allowedBackends["vaapi"] = true
			case "vulkan":
				allowedBackends["vulkan"] = true
			}
		}
		if hw.Host.OS == "windows" && len(allowedBackends) == 0 {
			allowedBackends["mf"] = true
		}
	}
	var out []string
	for _, name := range sortedKeys(declared.encoders) {
		if !isHardwareEncoder(name) || declared.isExperimentalEncoder(name) {
			continue
		}
		if allowedBackends[inferBackend(name)] {
			out = append(out, name)
		}
	}
	return out
}

func allDeclaredHWEncoders(declared declaredCatalog) []string {
	var out []string
	for _, name := range sortedKeys(declared.encoders) {
		if isHardwareEncoder(name) {
			out = append(out, name)
		}
	}
	return out
}

// dynamicBaselineSWEncoders selects representative non-experimental software
// video and audio encoders directly from the active FFmpeg build's declared
// catalog (deduplicated by codec family).
func dynamicBaselineSWEncoders(declared declaredCatalog, maxVideo, maxAudio int) []string {
	var videoAll, audioAll []string
	seenFamily := map[string]bool{}
	// Prefer external/library encoders (lib*) before legacy built-in encoders,
	// falling back seamlessly to whatever this FFmpeg build declares.
	names := sortedKeys(declared.encoders)
	ordered := make([]string, 0, len(names))
	for _, n := range names {
		if strings.HasPrefix(n, "lib") {
			ordered = append(ordered, n)
		}
	}
	for _, n := range names {
		if !strings.HasPrefix(n, "lib") {
			ordered = append(ordered, n)
		}
	}
	for _, name := range ordered {
		if isHardwareEncoder(name) || declared.isExperimentalEncoder(name) {
			continue
		}
		media := declared.encoderMediaType(name)
		fam := declared.encoderCodecFamily(name)
		if seenFamily[media+":"+fam] {
			continue
		}
		switch media {
		case "video":
			if len(videoAll) < maxVideo {
				seenFamily[media+":"+fam] = true
				videoAll = append(videoAll, name)
			}
		case "audio":
			if len(audioAll) < maxAudio {
				seenFamily[media+":"+fam] = true
				audioAll = append(audioAll, name)
			}
		}
		if len(videoAll) >= maxVideo && len(audioAll) >= maxAudio {
			break
		}
	}
	return append(videoAll, audioAll...)
}

// dynamicSampleFilters selects declared hardware-accelerated filters plus a few
// common CPU filters present in this FFmpeg build for `--scope all`.
func dynamicSampleFilters(declared declaredCatalog) []string {
	var out []string
	for _, name := range sortedKeys(declared.filters) {
		backend := inferBackend(name)
		if backend != "cpu" && (strings.HasPrefix(name, "scale_") || strings.HasPrefix(name, "yadif_") || strings.HasPrefix(name, "bwdif_")) {
			out = append(out, name)
		}
	}
	for _, name := range sortedKeys(declared.filters) {
		if name == "yadif" || name == "bwdif" || name == "scale" {
			out = appendUnique(out, name)
		}
	}
	return out
}
