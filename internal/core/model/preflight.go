package model

import "encoding/json/v2"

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

// PreflightVerifyStep records one verification command executed after the
// primary encode probe (e.g. ffprobe, decode, subtitle_soft, subtitle_burn, ffplay).
type PreflightVerifyStep struct {
	Tool        string `json:"tool"`
	Phase       string `json:"phase"`
	CommandLine string `json:"command_line"`
}

// PreflightCheck records one declared-vs-runnable short-chain FFmpeg probe.
type PreflightCheck struct {
	Kind              string                `json:"kind"`
	Name              string                `json:"name"`
	MediaType         string                `json:"media_type,omitempty"`
	CodecFamily       string                `json:"codec_family,omitempty"`
	Backend           string                `json:"backend,omitempty"`
	Declared          bool                  `json:"declared"`
	Status            string                `json:"status"`
	VerificationStage string                `json:"verification_stage,omitempty"`
	Verified          bool                  `json:"verified,omitempty"`
	VerifyStages      []string              `json:"verify_stages,omitempty"`
	VerifyCommands    []PreflightVerifyStep `json:"verify_commands,omitempty"`
	FailureReason     string                `json:"failure_reason,omitempty"`
	Hint              string                `json:"hint,omitempty"`
	CommandLine       string                `json:"command_line,omitempty"`
	ExitCode          int                   `json:"exit_code,omitempty"`
	DurationMs        int64                 `json:"duration_ms"`
	StderrSummary     string                `json:"stderr_summary,omitempty"`
	RawStderr         string                `json:"raw_stderr,omitempty"`
}

// PreflightEncoderDetail pairs an encoder name with its media type and codec
// family for structured JSON output and formatted human display.
type PreflightEncoderDetail struct {
	Name        string `json:"name"`
	MediaType   string `json:"media_type"`
	CodecFamily string `json:"codec_family,omitempty"`
}

// PreflightFormatProbe records one output format x encoder(s) compatibility probe.
// Encoders may contain one encoder (video, audio, image, or subtitle) or multiple
// encoders combined via '+' in the same container (e.g. flv+aac).
type PreflightFormatProbe struct {
	Format            string                   `json:"format"`
	Encoders          []string                 `json:"encoders"`
	MediaTypes        []string                 `json:"media_types,omitempty"`
	EncoderDetails    []PreflightEncoderDetail `json:"encoder_details,omitempty"`
	CodecKey          string                   `json:"codec_key,omitempty"`
	Declared          bool                     `json:"declared"`
	Status            string                   `json:"status"`
	VerificationStage string                   `json:"verification_stage,omitempty"`
	Verified          bool                     `json:"verified,omitempty"`
	VerifyStages      []string                 `json:"verify_stages,omitempty"`
	VerifyCommands    []PreflightVerifyStep    `json:"verify_commands,omitempty"`
	FailureReason     string                   `json:"failure_reason,omitempty"`
	Hint              string                   `json:"hint,omitempty"`
	CommandLine       string                   `json:"command_line,omitempty"`
	ExitCode          int                      `json:"exit_code,omitempty"`
	DurationMs        int64                    `json:"duration_ms"`
	StderrSummary     string                   `json:"stderr_summary,omitempty"`
	RawStderr         string                   `json:"raw_stderr,omitempty"`
}

// PreflightSummary aggregates four-state probe counts across checks and format probes.
type PreflightSummary struct {
	Total             int `json:"total"`
	Supported         int `json:"supported"`
	Verified          int `json:"verified,omitempty"`
	DeclaredButFailed int `json:"declared_but_failed"`
	NotDeclared       int `json:"not_declared"`
	Skipped           int `json:"skipped"`
}

// PreflightSMBHealth records pre-transfer SMB network quality metrics.
type PreflightSMBHealth struct {
	Samples        int     `json:"samples"`
	FailedSamples  int     `json:"failed_samples"`
	AvgRTTMs       float64 `json:"avg_rtt_ms"`
	P95RTTMs       float64 `json:"p95_rtt_ms"`
	JitterMs       float64 `json:"jitter_ms"`
	ThroughputMBps float64 `json:"throughput_mbps"`
	Healthy        bool    `json:"healthy"`
}

// PreflightInputInfo describes an optional user-supplied local or authenticated
// SMB2/SMB3 input file inspected and staged for preflight testing.
type PreflightInputInfo struct {
	Path            string              `json:"path"`
	SourceType      string              `json:"source_type"` // local | smb
	SizeBytes       int64               `json:"size_bytes"`
	SMBDialect      string              `json:"smb_dialect,omitempty"`
	RemoteShare     string              `json:"remote_share,omitempty"`
	MountPoint      string              `json:"mount_point,omitempty"`
	Authenticated   bool                `json:"authenticated,omitempty"`
	TransferMode    string              `json:"transfer_mode"` // direct_local | chunked_copy | chunked_clip_extract
	ChunkSizeBytes  int64               `json:"chunk_size_bytes,omitempty"`
	ChunksRead      int                 `json:"chunks_read,omitempty"`
	StagedBytes     int64               `json:"staged_bytes,omitempty"`
	TransferMs      int64               `json:"transfer_ms,omitempty"`
	DetectedStreams []string            `json:"detected_streams,omitempty"`
	VideoDecodeOK   *bool               `json:"video_decode_ok,omitempty"`
	AudioDecodeOK   *bool               `json:"audio_decode_ok,omitempty"`
	DecodeReason    string              `json:"decode_reason,omitempty"`
	DecodeError     string              `json:"decode_error,omitempty"`
	DecodeHint      string              `json:"decode_hint,omitempty"`
	SMBHealth       *PreflightSMBHealth `json:"smb_health,omitempty"`
}

// PreflightData is the data payload of `one-more-ffmpeg preflight --json`.
type PreflightData struct {
	Schema              string                 `json:"schema"`
	Experimental        bool                   `json:"experimental,omitempty"`
	InstallationID      string                 `json:"installation_id"`
	Fingerprint         string                 `json:"fingerprint"`
	FingerprintStrength string                 `json:"fingerprint_strength,omitempty"`
	Scope               string                 `json:"scope"`
	SubtitleMode        string                 `json:"subtitle_mode,omitempty"`
	SubtitleFormat      string                 `json:"subtitle_format,omitempty"`
	InputSource         *PreflightInputInfo    `json:"input_source,omitempty"`
	StatusFilter        []string               `json:"status_filter,omitempty"`
	TagFilter           []string               `json:"tag_filter,omitempty"`
	UnfilteredTotal     int                    `json:"unfiltered_total,omitempty"`
	CollectedAt         string                 `json:"collected_at"`
	CacheHit            bool                   `json:"cache_hit,omitempty"`
	HardwareSummary     *HardwareSummary       `json:"hardware_summary,omitempty"`
	Summary             PreflightSummary       `json:"summary"`
	Checks              []PreflightCheck       `json:"checks"`
	FormatProbes        []PreflightFormatProbe `json:"format_probes"`
	Warnings            []Warning              `json:"warnings"`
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
	if p.FormatProbes == nil {
		p.FormatProbes = []PreflightFormatProbe{}
	} else {
		for i := range p.FormatProbes {
			if p.FormatProbes[i].Encoders == nil {
				p.FormatProbes[i].Encoders = []string{}
			}
		}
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
	if len(p.FormatProbes) > 0 {
		formats := make([]PreflightFormatProbe, len(p.FormatProbes))
		for i, f := range p.FormatProbes {
			f.RawStderr = ""
			formats[i] = f
		}
		p.FormatProbes = formats
	}
	return p
}

func (p PreflightData) MarshalJSON() ([]byte, error) {
	type alias PreflightData
	return json.Marshal(alias(p.Normalize()))
}
