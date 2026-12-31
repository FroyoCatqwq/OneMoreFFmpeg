package model

import "encoding/json/v2"

// CheckArgsDiagnostic describes one issue, warning, or actionable fix found
// while checking an FFmpeg command via `capabilities check-args`.
type CheckArgsDiagnostic struct {
	Severity   string   `json:"severity"` // error | warning | info
	Code       string   `json:"code"`
	Token      string   `json:"token,omitempty"`
	Message    string   `json:"message"`
	Suggestion string   `json:"suggestion,omitempty"`
	Candidates []string `json:"candidates,omitempty"`
	DocsURL    string   `json:"docs_url,omitempty"`
}

// CheckArgsCommandResult holds the static + optional live-probe check result
// for one FFmpeg command or argument snippet.
type CheckArgsCommandResult struct {
	Index            int                   `json:"index"`
	Command          string                `json:"command"`
	Mode             string                `json:"mode"` // full | partial
	Valid            bool                  `json:"valid"`
	StaticValid      bool                  `json:"static_valid"`
	ProbeStatus      string                `json:"probe_status"`               // passed | failed | skipped
	ProbeInputMode   string                `json:"probe_input_mode,omitempty"` // real_input | synthetic | mixed | lavfi | none
	ProbeCommand     string                `json:"probe_command,omitempty"`
	ProbeDurationMs  int64                 `json:"probe_duration_ms,omitempty"`
	ProbeStderr      string                `json:"probe_stderr,omitempty"`
	RawProbeStderr   string                `json:"raw_probe_stderr,omitempty"`
	DecodeStatus     string                `json:"decode_status,omitempty"` // passed | failed | skipped
	DecodeCommand    string                `json:"decode_command,omitempty"`
	DecodeDurationMs int64                 `json:"decode_duration_ms,omitempty"`
	DecodeStderr     string                `json:"decode_stderr,omitempty"`
	RawDecodeStderr  string                `json:"raw_decode_stderr,omitempty"`
	Diagnostics      []CheckArgsDiagnostic `json:"diagnostics"`
	SuggestedCommand string                `json:"suggested_command,omitempty"`
	CacheHit         bool                  `json:"cache_hit,omitempty"`
}

// Normalize ensures slices are non-nil.
func (r CheckArgsCommandResult) Normalize() CheckArgsCommandResult {
	if r.Diagnostics == nil {
		r.Diagnostics = []CheckArgsDiagnostic{}
	}
	return r
}

// StripRaw clears raw probe stderr payloads.
func (r CheckArgsCommandResult) StripRaw() CheckArgsCommandResult {
	r = r.Normalize()
	r.RawProbeStderr = ""
	r.RawDecodeStderr = ""
	return r
}

// CapabilityCheckArgsData is the result payload for `capabilities check-args`.
type CapabilityCheckArgsData struct {
	Schema         string                   `json:"schema"`
	InstallationID string                   `json:"installation_id"`
	Fingerprint    string                   `json:"fingerprint"`
	StaticOnly     bool                     `json:"static_only,omitempty"`
	VerifyDecode   bool                     `json:"verify_decode,omitempty"`
	Concurrency    int                      `json:"concurrency"`
	Total          int                      `json:"total"`
	Valid          int                      `json:"valid"`
	Invalid        int                      `json:"invalid"`
	Results        []CheckArgsCommandResult `json:"results"`
	Warnings       []Warning                `json:"warnings"`
}

// Normalize ensures slices are non-nil so JSON serialization is deterministic.
func (d CapabilityCheckArgsData) Normalize() CapabilityCheckArgsData {
	if d.Results == nil {
		d.Results = []CheckArgsCommandResult{}
	} else {
		for i := range d.Results {
			d.Results[i] = d.Results[i].Normalize()
		}
	}
	if d.Warnings == nil {
		d.Warnings = []Warning{}
	}
	return d
}

// StripRaw returns a copy with raw FFmpeg stderr cleared on every command result.
func (d CapabilityCheckArgsData) StripRaw() CapabilityCheckArgsData {
	d = d.Normalize()
	if len(d.Results) > 0 {
		out := make([]CheckArgsCommandResult, len(d.Results))
		for i, r := range d.Results {
			out[i] = r.StripRaw()
		}
		d.Results = out
	}
	return d
}

func (d CapabilityCheckArgsData) MarshalJSON() ([]byte, error) {
	type alias CapabilityCheckArgsData
	return json.Marshal(alias(d.Normalize()))
}
