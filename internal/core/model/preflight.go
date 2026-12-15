package model

import "encoding/json"

const (
	PreflightStatusSupported         = "supported"
	PreflightStatusDeclaredButFailed = "declared_but_failed"
	PreflightStatusNotDeclared       = "not_declared"
	PreflightStatusSkipped           = "skipped"
)

// HardwareSummary is a compact digest of host CPU/GPU/backend state embedded in
// preflight results so callers can correlate probe outcomes with host hardware.
type HardwareSummary struct {
	OS                string   `json:"os"`
	Arch              string   `json:"arch"`
	WSL               bool     `json:"wsl,omitempty"`
	PhysicalCores     int      `json:"physical_cores"`
	LogicalCores      int      `json:"logical_cores"`
	SIMD              []string `json:"simd"`
	GPUVendors        []string `json:"gpu_vendors"`
	DiscreteGPUs      []string `json:"discrete_gpus"`
	IntegratedGPUs    []string `json:"integrated_gpus"`
	CandidateBackends []string `json:"candidate_backends"`
}

func (h HardwareSummary) Normalize() HardwareSummary {
	if h.SIMD == nil {
		h.SIMD = []string{}
	}
	if h.GPUVendors == nil {
		h.GPUVendors = []string{}
	}
	if h.DiscreteGPUs == nil {
		h.DiscreteGPUs = []string{}
	}
	if h.IntegratedGPUs == nil {
		h.IntegratedGPUs = []string{}
	}
	if h.CandidateBackends == nil {
		h.CandidateBackends = []string{}
	}
	return h
}

// PreflightCheck records one declared-vs-runnable short-chain FFmpeg probe.
type PreflightCheck struct {
	Kind          string `json:"kind"`
	Name          string `json:"name"`
	MediaType     string `json:"media_type,omitempty"`
	CodecFamily   string `json:"codec_family,omitempty"`
	Backend       string `json:"backend,omitempty"`
	Declared      bool   `json:"declared"`
	Status        string `json:"status"`
	FailureReason string `json:"failure_reason,omitempty"`
	Hint          string `json:"hint,omitempty"`
	CommandLine   string `json:"command_line,omitempty"`
	ExitCode      int    `json:"exit_code,omitempty"`
	DurationMs    int64  `json:"duration_ms"`
	StderrSummary string `json:"stderr_summary,omitempty"`
	RawStderr     string `json:"raw_stderr,omitempty"`
}

// PreflightMuxerProbe records one container x codec compatibility probe.
type PreflightMuxerProbe struct {
	Muxer         string `json:"muxer"`
	VideoEncoder  string `json:"video_encoder,omitempty"`
	AudioEncoder  string `json:"audio_encoder,omitempty"`
	CodecKey      string `json:"codec_key,omitempty"`
	Declared      bool   `json:"declared"`
	Status        string `json:"status"`
	FailureReason string `json:"failure_reason,omitempty"`
	Hint          string `json:"hint,omitempty"`
	CommandLine   string `json:"command_line,omitempty"`
	ExitCode      int    `json:"exit_code,omitempty"`
	DurationMs    int64  `json:"duration_ms"`
	StderrSummary string `json:"stderr_summary,omitempty"`
	RawStderr     string `json:"raw_stderr,omitempty"`
}

// PreflightCodecRecommendation is produced by the declarative expr-lang/expr
// hardware acceleration rule engine for one target codec family.
type PreflightCodecRecommendation struct {
	Codec            string   `json:"codec"`
	RuleID           string   `json:"rule_id"`
	DecodeHWAccel    string   `json:"decode_hwaccel,omitempty"`
	VideoEncoder     string   `json:"video_encoder"`
	SoftwareFallback string   `json:"software_fallback,omitempty"`
	FilterChainHint  string   `json:"filter_chain_hint,omitempty"`
	Reason           string   `json:"reason"`
	LowBitrateNote   string   `json:"low_bitrate_note,omitempty"`
	Alternatives     []string `json:"alternatives,omitempty"`
}

// PreflightSummary aggregates four-state probe counts across checks and muxer probes.
type PreflightSummary struct {
	Total             int `json:"total"`
	Supported         int `json:"supported"`
	DeclaredButFailed int `json:"declared_but_failed"`
	NotDeclared       int `json:"not_declared"`
	Skipped           int `json:"skipped"`
}

// PreflightData is the data payload of `one-more-ffmpeg preflight --json`.
type PreflightData struct {
	Schema          string                         `json:"schema"`
	Experimental    bool                           `json:"experimental,omitempty"`
	InstallationID  string                         `json:"installation_id"`
	Fingerprint     string                         `json:"fingerprint"`
	Scope           string                         `json:"scope"`
	Prefer          string                         `json:"prefer,omitempty"`
	CollectedAt     string                         `json:"collected_at"`
	CacheHit        bool                           `json:"cache_hit,omitempty"`
	HardwareSummary *HardwareSummary               `json:"hardware_summary,omitempty"`
	Summary         PreflightSummary               `json:"summary"`
	Checks          []PreflightCheck               `json:"checks"`
	MuxerProbes     []PreflightMuxerProbe          `json:"muxer_probes"`
	Recommendations []PreflightCodecRecommendation `json:"recommendations"`
	Warnings        []Warning                      `json:"warnings"`
}

// Normalize replaces nil slices with empty slices so JSON output is stable.
func (p PreflightData) Normalize() PreflightData {
	if p.HardwareSummary != nil {
		norm := p.HardwareSummary.Normalize()
		p.HardwareSummary = &norm
	}
	if p.Checks == nil {
		p.Checks = []PreflightCheck{}
	}
	if p.MuxerProbes == nil {
		p.MuxerProbes = []PreflightMuxerProbe{}
	}
	if p.Recommendations == nil {
		p.Recommendations = []PreflightCodecRecommendation{}
	}
	if p.Warnings == nil {
		p.Warnings = []Warning{}
	}
	return p
}

// StripRaw returns a copy with raw stderr payloads cleared.
func (p PreflightData) StripRaw() PreflightData {
	p = p.Normalize()
	if len(p.Checks) > 0 {
		checks := make([]PreflightCheck, len(p.Checks))
		for i, c := range p.Checks {
			c.RawStderr = ""
			checks[i] = c
		}
		p.Checks = checks
	}
	if len(p.MuxerProbes) > 0 {
		muxers := make([]PreflightMuxerProbe, len(p.MuxerProbes))
		for i, m := range p.MuxerProbes {
			m.RawStderr = ""
			muxers[i] = m
		}
		p.MuxerProbes = muxers
	}
	return p
}

func (p PreflightData) MarshalJSON() ([]byte, error) {
	type alias PreflightData
	return json.Marshal(alias(p.Normalize()))
}
