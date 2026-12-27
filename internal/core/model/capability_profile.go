package model

import (
	"encoding/json/v2"
)

// CapabilityKindSummary summarizes one FFmpeg capability list kind inside a
// lightweight build profile without transferring thousands of individual rows.
type CapabilityKindSummary struct {
	Kind          string   `json:"kind" cbor:"kind"`
	Count         int      `json:"count" cbor:"count"`
	HardwareCount int      `json:"hardware_count,omitzero" cbor:"hardware_count,omitempty"`
	Available     bool     `json:"available" cbor:"available"`
	Samples       []string `json:"samples,omitzero" cbor:"samples,omitempty"`
}

// CapabilityProfileData is the lightweight aggregated build profile returned by
// `capabilities profile` / `/omf.v2.Service/CapabilitiesProfile` /
// `ffmpeg_capabilities_profile`, consolidating FFmpeg identity, all 15
// capability list counts, hardware presence flags, and representative samples
// into a single call.
type CapabilityProfileData struct {
	InstallationID string                  `json:"installation_id"`
	Fingerprint    string                  `json:"fingerprint"`
	Version        string                  `json:"version,omitempty"`
	Status         string                  `json:"status,omitempty"`
	Usable         bool                    `json:"usable"`
	Kinds          []CapabilityKindSummary `json:"kinds"`
	Counts         map[string]int          `json:"counts"`
	HasHWEncoders  bool                    `json:"has_hw_encoders"`
	HasHWDecoders  bool                    `json:"has_hw_decoders"`
	HasHWFilters   bool                    `json:"has_hw_filters"`
	HWAccels       []string                `json:"hwaccels"`
	HWEncoders     []string                `json:"hw_encoders,omitempty"`
	HWDecoders     []string                `json:"hw_decoders,omitempty"`
	HWFilters      []string                `json:"hw_filters,omitempty"`
	CacheHit       bool                    `json:"cache_hit,omitempty"`
	Warnings       []Warning               `json:"warnings"`
}

// Normalize replaces nil collections with empty collections for stable JSON.
func (p CapabilityProfileData) Normalize() CapabilityProfileData {
	if p.Kinds == nil {
		p.Kinds = []CapabilityKindSummary{}
	}
	if p.Counts == nil {
		p.Counts = map[string]int{}
	}
	if p.HWAccels == nil {
		p.HWAccels = []string{}
	}
	if p.Warnings == nil {
		p.Warnings = []Warning{}
	}
	return p
}

func (p CapabilityProfileData) MarshalJSON() ([]byte, error) {
	type alias CapabilityProfileData
	return json.Marshal(alias(p.Normalize()))
}
