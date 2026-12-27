package contractv2

import (
	"maps"
	"slices"

	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/core/model"
)

// CapabilityProfileView is the v2 projected payload for `capabilities profile`.
type CapabilityProfileView struct {
	InstallationID string                        `json:"installation_id,omitzero" cbor:"installation_id,omitempty"`
	Fingerprint    string                        `json:"fingerprint,omitzero" cbor:"fingerprint,omitempty"`
	Version        string                        `json:"version,omitzero" cbor:"version,omitempty"`
	Status         string                        `json:"status,omitzero" cbor:"status,omitempty"`
	Usable         bool                          `json:"usable" cbor:"usable"`
	Counts         map[string]int                `json:"counts" cbor:"counts"`
	HasHWEncoders  bool                          `json:"has_hw_encoders" cbor:"has_hw_encoders"`
	HasHWDecoders  bool                          `json:"has_hw_decoders" cbor:"has_hw_decoders"`
	HasHWFilters   bool                          `json:"has_hw_filters" cbor:"has_hw_filters"`
	HWAccels       []string                      `json:"hwaccels" cbor:"hwaccels"`
	Kinds          []model.CapabilityKindSummary `json:"kinds,omitzero" cbor:"kinds,omitempty"`
	HWEncoders     []string                      `json:"hw_encoders,omitzero" cbor:"hw_encoders,omitempty"`
	HWDecoders     []string                      `json:"hw_decoders,omitzero" cbor:"hw_decoders,omitempty"`
	HWFilters      []string                      `json:"hw_filters,omitzero" cbor:"hw_filters,omitempty"`
	CacheHit       *bool                         `json:"cache_hit,omitzero" cbor:"cache_hit,omitempty"`
	Warnings       []Warning                     `json:"warnings,omitzero" cbor:"warnings,omitempty"`
}

// ProjectCapabilityProfile projects model.CapabilityProfileData according to DetailLevel:
//   - compact:  identity, version/status/usable, counts map, hardware presence booleans, hwaccels
//   - standard: compact + per-kind summaries (without samples) + hw_encoders/decoders/filters + cache_hit + warnings
//   - full:     standard + per-kind representative samples
func ProjectCapabilityProfile(src model.CapabilityProfileData, level DetailLevel) CapabilityProfileView {
	norm := src.Normalize()
	view := CapabilityProfileView{
		InstallationID: norm.InstallationID,
		Fingerprint:    norm.Fingerprint,
		Version:        norm.Version,
		Status:         norm.Status,
		Usable:         norm.Usable,
		Counts:         maps.Clone(norm.Counts),
		HasHWEncoders:  norm.HasHWEncoders,
		HasHWDecoders:  norm.HasHWDecoders,
		HasHWFilters:   norm.HasHWFilters,
		HWAccels:       slices.Clone(norm.HWAccels),
	}
	if level == DetailCompact || level == "" {
		return view
	}
	kinds := make([]model.CapabilityKindSummary, 0, len(norm.Kinds))
	for _, k := range norm.Kinds {
		item := k
		if level == DetailStandard {
			item.Samples = nil
		} else {
			item.Samples = slices.Clone(k.Samples)
		}
		kinds = append(kinds, item)
	}
	view.Kinds = kinds
	view.HWEncoders = slices.Clone(norm.HWEncoders)
	view.HWDecoders = slices.Clone(norm.HWDecoders)
	view.HWFilters = slices.Clone(norm.HWFilters)
	hit := norm.CacheHit
	view.CacheHit = &hit
	view.Warnings = convertWarnings(norm.Warnings)
	return view
}
