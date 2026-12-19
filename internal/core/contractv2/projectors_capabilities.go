package contractv2

import (
	"strings"

	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/core/model"
)

// CapabilityListView is the v2 projected payload for single-kind `capabilities` list responses.
type CapabilityListView struct {
	InstallationID string           `json:"installation_id,omitzero" cbor:"installation_id,omitempty"`
	Kind           string           `json:"kind" cbor:"kind"`
	Count          int              `json:"count" cbor:"count"`
	Total          int              `json:"total,omitzero" cbor:"total,omitempty"`
	Items          []CapabilityView `json:"items" cbor:"items"`
	Fingerprint    string           `json:"fingerprint,omitzero" cbor:"fingerprint,omitempty"`
	CacheHit       *bool            `json:"cache_hit,omitzero" cbor:"cache_hit,omitempty"`
	CommandLine    string           `json:"command_line,omitzero" cbor:"command_line,omitempty"`
	DocsURL        string           `json:"docs_url,omitzero" cbor:"docs_url,omitempty"`
	Warnings       []Warning        `json:"warnings,omitzero" cbor:"warnings,omitempty"`
}

// ConvertCapabilityEntries converts v1 CapabilityEntry items into canonical CapabilityRecords.
func ConvertCapabilityEntries(kind string, entries []model.CapabilityEntry) []CapabilityRecord {
	out := make([]CapabilityRecord, 0, len(entries))
	for _, e := range entries {
		hw := inferCapabilityHardwareState(kind, e.Name, e.Flags)
		out = append(out, CapabilityRecord{
			Name:        e.Name,
			Kind:        kind,
			MediaType:   inferCapabilityMediaType(kind, e.Flags, e.Description),
			Hardware:    hw,
			Description: e.Description,
			Flags:       e.Flags,
			RawLine:     e.Raw,
		})
	}
	return out
}

// ProjectCapabilityList projects CapabilityListData with optional --where filter, --limit, and --cursor.
func ProjectCapabilityList(
	src model.CapabilityListData,
	level DetailLevel,
	filter *Filter,
	limit int,
	cursor string,
) (CapabilityListView, string, error) {
	records := ConvertCapabilityEntries(src.Kind, src.Entries)
	items, nextCursor, totalMatched, err := FilterAndPaginate(records, level, ProjectCapability, filter, limit, cursor)
	if err != nil {
		return CapabilityListView{}, "", err
	}

	total := src.TotalEntries
	if total == 0 || filter != nil {
		total = totalMatched
	}
	view := CapabilityListView{
		Kind:  src.Kind,
		Count: len(items),
		Total: total,
		Items: items,
	}
	if level != DetailCompact && level != "" {
		view.InstallationID = src.InstallationID
		view.Fingerprint = src.Fingerprint
		hit := src.CacheHit
		view.CacheHit = &hit
		view.Warnings = convertWarnings(src.Warnings)
	}
	if level == DetailFull {
		view.CommandLine = src.CommandLine
		view.DocsURL = src.DocsURL
	}
	return view, nextCursor, nil
}

func inferCapabilityMediaType(kind, flags, description string) string {
	lowerFlags := strings.ToLower(flags)
	switch kind {
	case "encoders", "decoders", "codecs":
		switch {
		case strings.Contains(lowerFlags, "video"):
			return "video"
		case strings.Contains(lowerFlags, "audio"):
			return "audio"
		case strings.Contains(lowerFlags, "subtitle"):
			return "subtitle"
		case strings.Contains(lowerFlags, "data codec"):
			return "data"
		}
		if flags != "" && !strings.Contains(flags, " ") {
			idx := 0
			if kind == "codecs" && len(flags) >= 3 {
				idx = 2
			}
			switch flags[idx] {
			case 'V':
				return "video"
			case 'A':
				return "audio"
			case 'S':
				return "subtitle"
			case 'D':
				return "data"
			}
		}
		return ""
	case "filters":
		lowerDesc := strings.ToLower(description)
		switch {
		case strings.Contains(lowerDesc, "video"):
			return "video"
		case strings.Contains(lowerDesc, "audio"):
			return "audio"
		}
		return ""
	default:
		return ""
	}
}

func inferCapabilityHardwareState(kind, name, flags string) ProbeState {
	lower := strings.ToLower(name)
	if kind == "hwaccels" {
		return ProbeSupported
	}
	for _, token := range []string{"_nvenc", "_cuvid", "_qsv", "_amf", "_vaapi", "_videotoolbox", "_vulkan", "_d3d11va", "_d3d12va", "_mediacodec", "_v4l2m2m", "_rkmpp"} {
		if strings.Contains(lower, token) {
			return ProbeSupported
		}
	}
	if strings.Contains(flags, "H") {
		return ProbeSupported
	}
	if kind == "encoders" || kind == "decoders" {
		return ProbeUnsupported
	}
	return ProbeUnknown
}

func truncateString(s string, maxBytes int) string {
	if maxBytes <= 0 || len(s) <= maxBytes {
		return s
	}
	return s[:maxBytes]
}
