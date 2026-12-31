package rpcclient

// DetectParams are parameters for /omf.v2.Service/Detect.
type DetectParams struct {
	Dir          string `json:"dir,omitempty"`
	NoPath       bool   `json:"no_path,omitempty"`
	NoEnv        bool   `json:"no_env,omitempty"`
	NoCommon     bool   `json:"no_common,omitempty"`
	NoManaged    bool   `json:"no_managed,omitempty"`
	Isolated     bool   `json:"isolated,omitempty"`
	NoValidate   bool   `json:"no_validate,omitempty"`
	NoCache      bool   `json:"no_cache,omitempty"`
	OutputFormat string `json:"output_format,omitempty"` // "json" (default) or "ndjson"
	Detail       string `json:"detail,omitempty"`
	Where        string `json:"where,omitempty"`
	Limit        int    `json:"limit,omitempty"`
	Cursor       string `json:"cursor,omitempty"`
}

// ValidateParams are parameters for /omf.v2.Service/Validate.
type ValidateParams struct {
	InstallationID string `json:"installation_id,omitempty"`
	Dir            string `json:"dir,omitempty"`
	FFmpeg         string `json:"ffmpeg,omitempty"`
	OutputFormat   string `json:"output_format,omitempty"` // "json" (default) or "ndjson"
	Detail         string `json:"detail,omitempty"`
	Where          string `json:"where,omitempty"`
	Limit          int    `json:"limit,omitempty"`
	Cursor         string `json:"cursor,omitempty"`
}

// CapabilitiesTopicParams are parameters for /omf.v2.Service/CapabilitiesTopic.
type CapabilitiesTopicParams struct {
	Topic          string `json:"topic"`
	Match          string `json:"match,omitempty"`
	InstallationID string `json:"installation_id,omitempty"`
	Dir            string `json:"dir,omitempty"`
	FFmpeg         string `json:"ffmpeg,omitempty"`
	OutputFormat   string `json:"output_format,omitempty"` // "json" (default) or "ndjson"
	Detail         string `json:"detail,omitempty"`
	Where          string `json:"where,omitempty"`
	Refresh        bool   `json:"refresh,omitempty"`
	NoCache        bool   `json:"no_cache,omitempty"`
}

// CapabilitiesOptionsParams are parameters for /omf.v2.Service/CapabilitiesOptions.
type CapabilitiesOptionsParams struct {
	Scope          string `json:"scope,omitempty"` // "basic", "long" (default), or "full"
	Match          string `json:"match,omitempty"`
	InstallationID string `json:"installation_id,omitempty"`
	Dir            string `json:"dir,omitempty"`
	FFmpeg         string `json:"ffmpeg,omitempty"`
	OutputFormat   string `json:"output_format,omitempty"` // "json" (default) or "ndjson"
	Detail         string `json:"detail,omitempty"`
	Where          string `json:"where,omitempty"`
	Refresh        bool   `json:"refresh,omitempty"`
	NoCache        bool   `json:"no_cache,omitempty"`
}

// CapabilitiesProfileParams are parameters for /omf.v2.Service/CapabilitiesProfile.
type CapabilitiesProfileParams struct {
	InstallationID string `json:"installation_id,omitempty"`
	Dir            string `json:"dir,omitempty"`
	FFmpeg         string `json:"ffmpeg,omitempty"`
	OutputFormat   string `json:"output_format,omitempty"` // "json" (default) or "ndjson"
	Detail         string `json:"detail,omitempty"`
	Where          string `json:"where,omitempty"`
	Refresh        bool   `json:"refresh,omitempty"`
	NoCache        bool   `json:"no_cache,omitempty"`
}

// CapabilitiesCommonArgsParams are parameters for /omf.v2.Service/CapabilitiesCommonArgs.
type CapabilitiesCommonArgsParams struct {
	Arg            string `json:"arg,omitempty"`
	ScopeTopic     string `json:"scope_topic,omitempty"`
	InstallationID string `json:"installation_id,omitempty"`
	Dir            string `json:"dir,omitempty"`
	FFmpeg         string `json:"ffmpeg,omitempty"`
	OutputFormat   string `json:"output_format,omitempty"` // "json" (default) or "ndjson"
	Detail         string `json:"detail,omitempty"`
	Where          string `json:"where,omitempty"`
	Refresh        bool   `json:"refresh,omitempty"`
	NoCache        bool   `json:"no_cache,omitempty"`
}

// CapabilitiesInspectParams are parameters for /omf.v2.Service/CapabilitiesInspect.
type CapabilitiesInspectParams struct {
	Args           []string `json:"args"`
	InstallationID string   `json:"installation_id,omitempty"`
	Dir            string   `json:"dir,omitempty"`
	FFmpeg         string   `json:"ffmpeg,omitempty"`
	OutputFormat   string   `json:"output_format,omitempty"` // "json" (default) or "ndjson"
	Detail         string   `json:"detail,omitempty"`
	Where          string   `json:"where,omitempty"`
	Refresh        bool     `json:"refresh,omitempty"`
	NoCache        bool     `json:"no_cache,omitempty"`
}

// CapabilitiesBatchParams are parameters for /omf.v2.Service/CapabilitiesBatch.
type CapabilitiesBatchParams struct {
	Queries        []string `json:"queries,omitempty"`
	Lists          []string `json:"lists,omitempty"`
	Topics         []string `json:"topics,omitempty"`
	Options        []string `json:"options,omitempty"`
	CommonArgs     []string `json:"common_args,omitempty"`
	Inspect        []string `json:"inspect,omitempty"`
	All            bool     `json:"all,omitempty"`
	Match          string   `json:"match,omitempty"`
	Flags          string   `json:"flags,omitempty"`
	FailFast       bool     `json:"fail_fast,omitempty"`
	CountOnly      bool     `json:"count_only,omitempty"`
	InstallationID string   `json:"installation_id,omitempty"`
	Dir            string   `json:"dir,omitempty"`
	FFmpeg         string   `json:"ffmpeg,omitempty"`
	OutputFormat   string   `json:"output_format,omitempty"` // "json" (default) or "ndjson"
	Detail         string   `json:"detail,omitempty"`
	Where          string   `json:"where,omitempty"`
	Refresh        bool     `json:"refresh,omitempty"`
	NoCache        bool     `json:"no_cache,omitempty"`
}

// CapabilitiesCheckArgsParams are parameters for /omf.v2.Service/CapabilitiesCheckArgs.
type CapabilitiesCheckArgsParams struct {
	Commands       []string `json:"commands"`
	StaticOnly     bool     `json:"static_only,omitempty"`
	VerifyDecode   bool     `json:"verify_decode,omitempty"`
	ProbeSubtitle  string   `json:"probe_subtitle,omitempty"` // auto | none | text | bitmap
	Concurrency    int      `json:"concurrency,omitempty"`
	InstallationID string   `json:"installation_id,omitempty"`
	Dir            string   `json:"dir,omitempty"`
	FFmpeg         string   `json:"ffmpeg,omitempty"`
	OutputFormat   string   `json:"output_format,omitempty"` // "json" (default) or "ndjson"
	Detail         string   `json:"detail,omitempty"`
	Where          string   `json:"where,omitempty"`
	Limit          int      `json:"limit,omitempty"`
	Cursor         string   `json:"cursor,omitempty"`
	Refresh        bool     `json:"refresh,omitempty"`
	NoCache        bool     `json:"no_cache,omitempty"`
}
