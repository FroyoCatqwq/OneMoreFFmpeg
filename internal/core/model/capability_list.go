package model

import "encoding/json/v2"

// CapabilityListData is the data object of `capabilities --only <kind>` and
// single-kind `capabilities <kind>` / `capabilities list <kind>` subcommands.
type CapabilityListData struct {
	Schema          string            `json:"schema"`
	InstallationID  string            `json:"installation_id"`
	Fingerprint     string            `json:"fingerprint"`
	Kind            string            `json:"kind"`
	Entries         []CapabilityEntry `json:"entries"`
	TotalEntries    int               `json:"total_entries,omitempty"`
	UnfilteredTotal int               `json:"unfiltered_total,omitempty"`
	HardwareCount   int               `json:"hardware_count,omitempty"`
	CountOnly       bool              `json:"count_only,omitempty"`
	Match           string            `json:"match,omitempty"`
	MatchHints      []string          `json:"match_hints,omitempty"`
	FlagsFilter     string            `json:"flags_filter,omitempty"`
	Command         string            `json:"command"`
	CommandLine     string            `json:"command_line,omitempty"`
	DocsURL         string            `json:"docs_url,omitempty"`
	CacheHit        bool              `json:"cache_hit,omitempty"`
	Warnings        []Warning         `json:"warnings"`

	// rawStdout is the full FFmpeg stdout captured for this list. It is kept
	// out of the public JSON contract and is only used by --raw human output.
	rawStdout string
}

// NativeRaw returns the full FFmpeg stdout captured for this list.
func (c CapabilityListData) NativeRaw() string { return c.rawStdout }

// SetNativeRaw stores the full FFmpeg stdout for --raw human rendering.
func (c *CapabilityListData) SetNativeRaw(raw string) { c.rawStdout = raw }

// Normalize replaces nil slices with empty slices.
func (c CapabilityListData) Normalize() CapabilityListData {
	if c.Entries == nil {
		c.Entries = []CapabilityEntry{}
	}
	if c.Warnings == nil {
		c.Warnings = []Warning{}
	}
	return c
}

// StripRaw returns a copy with Raw cleared on every entry.
func (c CapabilityListData) StripRaw() CapabilityListData {
	c = c.Normalize()
	c.rawStdout = ""
	c.Entries = stripEntriesRaw(c.Entries)
	return c
}

func (c CapabilityListData) MarshalJSON() ([]byte, error) {
	type alias CapabilityListData
	return json.Marshal(alias(c.Normalize()))
}
