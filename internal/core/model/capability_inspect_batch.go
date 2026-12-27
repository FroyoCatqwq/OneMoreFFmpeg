package model

import "encoding/json/v2"

// InspectFilterParam describes a single parameter passed to a filter node in an
// inspected FFmpeg filtergraph (e.g. `crop=640:480` or `fps=15:round=down`).
type InspectFilterParam struct {
	Raw      string      `json:"raw"`
	Key      string      `json:"key,omitempty"`
	Value    string      `json:"value,omitempty"`
	Position int         `json:"position,omitempty"`
	Matched  bool        `json:"matched"`
	Option   *HelpOption `json:"option,omitempty"`
	Note     string      `json:"note,omitempty"`
}

// InspectFilterNode describes one filter inside an inspected filtergraph chain.
type InspectFilterNode struct {
	ChainIndex   int                  `json:"chain_index"`
	Index        int                  `json:"index"`
	Raw          string               `json:"raw"`
	Inputs       []string             `json:"inputs,omitempty"`
	Outputs      []string             `json:"outputs,omitempty"`
	Name         string               `json:"name"`
	Found        bool                 `json:"found"`
	Summary      string               `json:"summary,omitempty"`
	DocsURL      string               `json:"docs_url,omitempty"`
	Params       []InspectFilterParam `json:"params,omitempty"`
	OptionsCount int                  `json:"options_count,omitempty"`
	Hint         string               `json:"hint,omitempty"`
	Help         *CapabilityHelpData  `json:"help,omitempty"`
}

// StripRaw clears raw FFmpeg output from embedded Help data.
func (n InspectFilterNode) StripRaw() InspectFilterNode {
	if n.Help != nil {
		stripped := n.Help.StripRaw()
		n.Help = &stripped
	}
	return n
}

// InspectItem describes one parsed FFmpeg flag/value or filtergraph item in
// `capabilities inspect`.
type InspectItem struct {
	Kind            string              `json:"kind"`
	Raw             string              `json:"raw"`
	Flag            string              `json:"flag,omitempty"`
	BaseFlag        string              `json:"base_flag,omitempty"`
	StreamSpecifier string              `json:"stream_specifier,omitempty"`
	StreamTarget    string              `json:"stream_target,omitempty"`
	Value           string              `json:"value,omitempty"`
	Found           bool                `json:"found"`
	Summary         string              `json:"summary,omitempty"`
	DocsURL         string              `json:"docs_url,omitempty"`
	FlagHelp        *CapabilityHelpData `json:"flag_help,omitempty"`
	ComponentTopic  string              `json:"component_topic,omitempty"`
	ComponentHelp   *CapabilityHelpData `json:"component_help,omitempty"`
	ListKind        string              `json:"list_kind,omitempty"`
	ListEntry       *CapabilityEntry    `json:"list_entry,omitempty"`
	Filters         []InspectFilterNode `json:"filters,omitempty"`
	Warnings        []Warning           `json:"warnings,omitempty"`
}

// StripRaw returns a copy with raw FFmpeg text removed from nested payloads.
func (it InspectItem) StripRaw() InspectItem {
	if it.FlagHelp != nil {
		stripped := it.FlagHelp.StripRaw()
		it.FlagHelp = &stripped
	}
	if it.ComponentHelp != nil {
		stripped := it.ComponentHelp.StripRaw()
		it.ComponentHelp = &stripped
	}
	if it.ListEntry != nil {
		entry := *it.ListEntry
		entry.Raw = ""
		it.ListEntry = &entry
	}
	if len(it.Filters) > 0 {
		out := make([]InspectFilterNode, len(it.Filters))
		for i, node := range it.Filters {
			out[i] = node.StripRaw()
		}
		it.Filters = out
	}
	return it
}

// CapabilityInspectData is the result payload for `capabilities inspect <expr>`.
type CapabilityInspectData struct {
	Schema         string        `json:"schema"`
	InstallationID string        `json:"installation_id"`
	Fingerprint    string        `json:"fingerprint"`
	Expression     string        `json:"expression"`
	Found          bool          `json:"found"`
	DocsURL        string        `json:"docs_url,omitempty"`
	Items          []InspectItem `json:"items"`
	CacheHit       bool          `json:"cache_hit,omitempty"`
	Warnings       []Warning     `json:"warnings"`
}

// Normalize replaces nil slices with empty slices so JSON output is stable.
func (d CapabilityInspectData) Normalize() CapabilityInspectData {
	if d.Items == nil {
		d.Items = []InspectItem{}
	}
	if d.Warnings == nil {
		d.Warnings = []Warning{}
	}
	return d
}

// StripRaw returns a copy with nested raw FFmpeg text cleared.
func (d CapabilityInspectData) StripRaw() CapabilityInspectData {
	d = d.Normalize()
	if len(d.Items) > 0 {
		items := make([]InspectItem, len(d.Items))
		for i, item := range d.Items {
			items[i] = item.StripRaw()
		}
		d.Items = items
	}
	return d
}

func (d CapabilityInspectData) MarshalJSON() ([]byte, error) {
	type alias CapabilityInspectData
	return json.Marshal(alias(d.Normalize()))
}

// BatchItemError is a per-item error recorded inside `capabilities batch` when
// an individual query fails while other items still succeed.
type BatchItemError struct {
	Code    string         `json:"code"`
	Message string         `json:"message"`
	Details map[string]any `json:"details,omitempty"`
	Cause   string         `json:"cause,omitempty"`
}

// BatchItem holds the result of a single query inside `capabilities batch`.
type BatchItem struct {
	Index         int                    `json:"index"`
	Query         string                 `json:"query"`
	Kind          string                 `json:"kind"`
	Target        string                 `json:"target"`
	OK            bool                   `json:"ok"`
	CacheHit      bool                   `json:"cache_hit,omitempty"`
	Count         int                    `json:"count,omitempty"`
	HardwareCount int                    `json:"hardware_count,omitempty"`
	All           *CapabilitySet         `json:"all,omitempty"`
	List          *CapabilityListData    `json:"list,omitempty"`
	Help          *CapabilityHelpData    `json:"help,omitempty"`
	Inspect       *CapabilityInspectData `json:"inspect,omitempty"`
	Error         *BatchItemError        `json:"error,omitempty"`
}

// StripRaw returns a copy with raw FFmpeg text cleared from the active payload.
func (b BatchItem) StripRaw() BatchItem {
	if b.All != nil {
		stripped := b.All.StripRaw()
		b.All = &stripped
	}
	if b.List != nil {
		stripped := b.List.StripRaw()
		b.List = &stripped
	}
	if b.Help != nil {
		stripped := b.Help.StripRaw()
		b.Help = &stripped
	}
	if b.Inspect != nil {
		stripped := b.Inspect.StripRaw()
		b.Inspect = &stripped
	}
	return b
}

// CapabilityBatchData is the result payload for `capabilities batch`.
type CapabilityBatchData struct {
	Schema         string      `json:"schema"`
	InstallationID string      `json:"installation_id"`
	Fingerprint    string      `json:"fingerprint"`
	Total          int         `json:"total"`
	Succeeded      int         `json:"succeeded"`
	Failed         int         `json:"failed"`
	Items          []BatchItem `json:"items"`
	Warnings       []Warning   `json:"warnings"`
}

// Normalize replaces nil slices with empty slices so JSON output is stable.
func (d CapabilityBatchData) Normalize() CapabilityBatchData {
	if d.Items == nil {
		d.Items = []BatchItem{}
	}
	if d.Warnings == nil {
		d.Warnings = []Warning{}
	}
	return d
}

// StripRaw returns a copy with raw FFmpeg text cleared on every item.
func (d CapabilityBatchData) StripRaw() CapabilityBatchData {
	d = d.Normalize()
	if len(d.Items) > 0 {
		items := make([]BatchItem, len(d.Items))
		for i, item := range d.Items {
			items[i] = item.StripRaw()
		}
		d.Items = items
	}
	return d
}

func (d CapabilityBatchData) MarshalJSON() ([]byte, error) {
	type alias CapabilityBatchData
	return json.Marshal(alias(d.Normalize()))
}
