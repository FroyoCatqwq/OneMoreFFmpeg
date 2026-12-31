package contractv2

import "strings"

// WhereGuide describes the canonical --where fields, typed schema, and example expr predicates for a command.
type WhereGuide struct {
	Fields    []string
	DocFields []string
	Examples  []string
	Schema    map[string]any
}

// WhereFieldGuide returns available --where fields and example expressions for a CLI command
// (used for shell completion suggestions and empty-collection fallbacks).
// Note: In v1.4.0-pre3+, experimental --where works dynamically on ALL v2 JSON/NDJSON commands,
// even those without a static guide entry here.
func WhereFieldGuide(command string) (WhereGuide, bool) {
	fields := strings.FieldsFunc(strings.TrimSpace(strings.ToLower(command)), func(r rune) bool {
		return r == ' ' || r == '.' || r == '\t'
	})
	if len(fields) == 0 {
		return WhereGuide{}, false
	}
	if fields[0] == "capabilities" {
		if len(fields) < 2 {
			return WhereGuide{}, false
		}
		return capabilitiesWhereFieldGuide(fields[1])
	}
	switch fields[0] {
	case "encoders", "decoders", "codecs", "filters", "formats",
		"muxers", "demuxers", "devices", "hwaccels", "protocols", "bsfs",
		"pix-fmts", "layouts", "sample-fmts", "buildconf":
		return capabilityListWhereGuide(), true
	case "provider":
		if len(fields) < 2 || fields[1] != "list" {
			return WhereGuide{}, false
		}
		return WhereGuide{
			Fields: []string{"id", "repository", "channels", "variants", "linkages", "redistributable"},
			Examples: []string{
				`id == 'official'`,
				`'stable' in channels`,
				`channels | len() >= 2`,
				`redistributable == true`,
			},
			Schema: map[string]any{
				"id":              "",
				"repository":      "",
				"channels":        []string{},
				"variants":        []string{},
				"linkages":        []string{},
				"redistributable": false,
			},
		}, true
	case "detect":
		return WhereGuide{
			Fields:    []string{"id", "version", "status", "usable", "ffmpeg", "ffprobe", "ffplay", "root_dir", "sources", "fingerprint"},
			DocFields: []string{"found", "count", "installations", "warnings"},
			Examples: []string{
				`usable == true`,
				`status == 'healthy'`,
				`'path' in sources`,
				`found && count >= 1`,
			},
			Schema: map[string]any{
				"id":          "",
				"version":     "",
				"status":      "",
				"usable":      false,
				"ffmpeg":      "",
				"ffprobe":     "",
				"ffplay":      "",
				"root_dir":    "",
				"sources":     []string{},
				"fingerprint": "",
			},
		}, true
	case "hardware":
		return WhereGuide{
			Fields:    []string{"index", "name", "vendor", "kind", "dedicated_vram_mib", "driver_version", "accessible"},
			DocFields: []string{"host", "cpu", "memory", "gpus", "candidate_backends", "runtimes", "collected_at"},
			Examples: []string{
				`any(gpus, .vendor == 'nvidia') && 'nvenc' in candidate_backends`,
				`cpu.physical_cores >= 8 && 'AVX2' in cpu.simd`,
				`vendor == 'nvidia' && dedicated_vram_mib >= 4096`,
			},
			Schema: map[string]any{
				"index":              0,
				"name":               "",
				"vendor":             "",
				"kind":               "",
				"dedicated_vram_mib": uint64(0),
				"driver_version":     "",
				"accessible":         any(nil),
			},
		}, true
	case "preflight":
		return WhereGuide{
			Fields:    []string{"kind", "name", "backend", "declared", "verified", "status", "failure_reason", "format", "encoders", "media_types", "codec_key", "verify_commands"},
			DocFields: []string{"installation_id", "scope", "summary", "checks", "format_probes"},
			Examples: []string{
				`status == 'supported'`,
				`verified == true && kind == 'encoder'`,
				`format == 'avi' && 'libx264' in encoders`,
				`verify_commands`,
				`any(verify_commands, .tool == 'ffprobe')`,
			},
			Schema: map[string]any{
				"kind":            "",
				"name":            "",
				"backend":         "",
				"declared":        false,
				"verified":        false,
				"status":          "",
				"failure_reason":  "",
				"format":          "",
				"encoders":        []string{},
				"media_types":     []string{},
				"codec_key":       "",
				"verify_commands": []any{},
			},
		}, true
	case "validate", "doctor":
		return WhereGuide{
			Fields:    []string{"name", "ok", "detail"},
			DocFields: []string{"healthy", "usable", "status", "check_count", "checks", "warnings"},
			Examples: []string{
				`!ok`,
				`name contains 'ffmpeg'`,
			},
			Schema: map[string]any{
				"name":   "",
				"ok":     false,
				"detail": "",
			},
		}, true
	case "journal":
		if len(fields) < 2 || fields[1] != "list" {
			return WhereGuide{}, false
		}
		return WhereGuide{
			Fields: []string{"id", "action", "status", "target", "created_at", "updated_at"},
			Examples: []string{
				`status == 'pending'`,
				`action == 'install'`,
			},
			Schema: map[string]any{
				"id":         "",
				"action":     "",
				"status":     "",
				"target":     "",
				"created_at": "",
				"updated_at": "",
			},
		}, true
	case "version":
		return WhereGuide{
			DocFields: []string{"version", "commit", "build_date", "go_version", "os", "arch"},
			Examples: []string{
				`os == 'windows'`,
				`version startsWith '1.4'`,
			},
		}, true
	default:
		return WhereGuide{}, false
	}
}

func capabilitiesWhereFieldGuide(sub string) (WhereGuide, bool) {
	switch sub {
	case "profile":
		return WhereGuide{
			DocFields: []string{
				"installation_id", "fingerprint", "version", "status", "usable",
				"counts", "has_hw_encoders", "has_hw_decoders", "has_hw_filters",
				"hwaccels", "kinds", "hw_encoders", "hw_decoders", "hw_filters",
			},
			Examples: []string{
				`usable == true`,
				`has_hw_encoders == true`,
				`'cuda' in hwaccels`,
				`counts.encoders > 0`,
			},
		}, true
	case "check-args", "check_args":
		return WhereGuide{
			Fields: []string{"index", "command", "valid", "static_valid", "probe_status", "probe_input_mode", "decode_status", "mode", "probe_duration_ms", "decode_duration_ms"},
			Examples: []string{
				`valid == false`,
				`probe_status == 'failed'`,
				`probe_input_mode == 'synthetic'`,
				`decode_status == 'failed'`,
				`command contains 'libx264'`,
				`probe_duration_ms > 0`,
			},
			Schema: map[string]any{
				"index":              0,
				"command":            "",
				"valid":              false,
				"static_valid":       false,
				"probe_status":       "",
				"probe_input_mode":   "",
				"decode_status":      "",
				"mode":               "",
				"probe_duration_ms":  int64(0),
				"decode_duration_ms": int64(0),
			},
		}, true
	case "list", "encoders", "decoders", "codecs", "filters", "formats",
		"muxers", "demuxers", "devices", "hwaccels", "protocols", "bsfs",
		"pix-fmts", "layouts", "sample-fmts", "buildconf":
		return capabilityListWhereGuide(), true
	default:
		return WhereGuide{}, false
	}
}

func capabilityListWhereGuide() WhereGuide {
	return WhereGuide{
		Fields: []string{"name", "kind", "media_type", "hardware", "hwaccel", "description", "explained", "attributes", "flags", "raw_line"},
		Examples: []string{
			`media_type == 'audio'`,
			`media_type == 'video' && hwaccel == true`,
			`hardware == 'hardware'`,
			`name contains '264'`,
			`name | lower() startsWith 'lib'`,
		},
		Schema: map[string]any{
			"name":        "",
			"kind":        "",
			"media_type":  "",
			"hardware":    "",
			"hwaccel":     any(nil),
			"description": "",
			"explained":   "",
			"attributes":  any(nil),
			"flags":       "",
			"raw_line":    "",
		},
	}
}

// FormatWhereHint formats a concise human-readable hint listing available --where fields and examples.
func FormatWhereHint(command string) string {
	guide, ok := WhereFieldGuide(command)
	if !ok {
		return "experimental --where evaluates expr-lang dynamically against the active JSON/NDJSON output fields (supported across compact, standard, and full detail levels)"
	}
	var listFields []string
	for _, field := range guide.Fields {
		if _, isSlice := guide.Schema[field].([]string); isSlice {
			listFields = append(listFields, field)
		} else if _, isAnySlice := guide.Schema[field].([]any); isAnySlice {
			listFields = append(listFields, field)
		}
	}
	var parts []string
	if len(guide.Fields) > 0 {
		parts = append(parts, "available fields: "+strings.Join(guide.Fields, ", "))
	}
	if len(guide.DocFields) > 0 {
		parts = append(parts, "document fields: "+strings.Join(guide.DocFields, ", "))
	}
	if len(listFields) > 0 {
		parts = append(parts, "list fields ("+strings.Join(listFields, ", ")+") support `'val' in field`, `any(field, .k == 'v')`, or truthy `field`")
	}
	hint := strings.Join(parts, "; ")
	if len(guide.Examples) > 0 {
		hint += " (e.g. " + strings.Join(guide.Examples, " | ") + ")"
	}
	return hint
}
