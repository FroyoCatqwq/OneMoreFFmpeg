// Package model contains internal JSON contract models.
package model

import (
	"encoding/json"
	"maps"
)

const (
	ResultSchema              = "onemoreffmpeg.result/v1"
	ErrorSchema               = "onemoreffmpeg.error/v1"
	VersionSchema             = "onemoreffmpeg.version/v1"
	DetectSchema              = "onemoreffmpeg.detect/v1"
	ValidateSchema            = "onemoreffmpeg.validate/v1"
	CapabilitiesSchema        = "onemoreffmpeg.capabilities/v1"
	ProviderListSchema        = "onemoreffmpeg.provider-list/v1"
	ProviderAddSchema         = "onemoreffmpeg.provider-add/v1"
	ReleaseSchema             = "onemoreffmpeg.release/v1"
	ArtifactSchema            = "onemoreffmpeg.artifact/v1"
	InstallSchema             = "onemoreffmpeg.install/v1"
	EnvStatusSchema           = "onemoreffmpeg.env-status/v1"
	EnvSetSchema              = "onemoreffmpeg.env-set/v1"
	DoctorSchema              = "onemoreffmpeg.doctor/v1"
	UninstallSchema           = "onemoreffmpeg.uninstall/v1"
	JournalListSchema         = "onemoreffmpeg.journal-list/v1"
	JournalActionSchema       = "onemoreffmpeg.journal-action/v1"
	CapabilityListSchema      = "onemoreffmpeg.capability-list/v1"
	CapabilityHelpSchema      = "onemoreffmpeg.capability-help/v1"
	CapabilityInspectSchema   = "onemoreffmpeg.capability-inspect/v1"
	CapabilityBatchSchema     = "onemoreffmpeg.capability-batch/v1"
	CapabilityCheckArgsSchema = "onemoreffmpeg.capability-check-args/v1"
	UpdateSchema              = "onemoreffmpeg.update/v1"
	UpgradeSchema             = "onemoreffmpeg.upgrade/v1"
	HardwareSchema            = "onemoreffmpeg.hardware/v1"
	PreflightSchema           = "onemoreffmpeg.preflight/v1"
)

var knownDataSchemas = map[string]struct{}{
	VersionSchema:             {},
	DetectSchema:              {},
	ValidateSchema:            {},
	CapabilitiesSchema:        {},
	ProviderListSchema:        {},
	ProviderAddSchema:         {},
	ReleaseSchema:             {},
	ArtifactSchema:            {},
	InstallSchema:             {},
	EnvStatusSchema:           {},
	EnvSetSchema:              {},
	DoctorSchema:              {},
	UninstallSchema:           {},
	JournalListSchema:         {},
	JournalActionSchema:       {},
	CapabilityListSchema:      {},
	CapabilityHelpSchema:      {},
	CapabilityInspectSchema:   {},
	CapabilityBatchSchema:     {},
	CapabilityCheckArgsSchema: {},
	UpdateSchema:              {},
	UpgradeSchema:             {},
	HardwareSchema:            {},
	PreflightSchema:           {},
}

// IsKnownDataSchema reports whether schema is in the published v1 data schema set.
func IsKnownDataSchema(schema string) bool {
	_, ok := knownDataSchemas[schema]
	return ok
}

// KnownDataSchemas returns a defensive copy of the known data schema set.
func KnownDataSchemas() map[string]struct{} {
	return maps.Clone(knownDataSchemas)
}

// UpdateData is the result payload for `update --json`.
type UpdateData struct {
	Schema          string   `json:"schema"`
	CurrentVersion  string   `json:"current_version"`
	LatestVersion   string   `json:"latest_version"`
	Channel         string   `json:"channel,omitempty"`
	Prerelease      bool     `json:"prerelease,omitempty"`
	UpdateAvailable bool     `json:"update_available"`
	AssetName       string   `json:"asset_name,omitempty"`
	ReleaseURL      string   `json:"release_url,omitempty"`
	ChangelogURL    string   `json:"changelog_url,omitempty"`
	Applied         bool     `json:"applied"`
	Recovered       string   `json:"recovered,omitempty"`
	Operations      []string `json:"operations,omitempty"`
}

type Result struct {
	Schema  string `json:"schema"`
	OK      bool   `json:"ok"`
	Command string `json:"command"`
	Data    any    `json:"data"`
}

type ErrorObject struct {
	Schema  string         `json:"schema"`
	OK      bool           `json:"ok"`
	Code    string         `json:"code"`
	Message string         `json:"message"`
	Details map[string]any `json:"details"`
	Cause   string         `json:"cause,omitempty"`
}

type VersionData struct {
	Schema    string `json:"schema"`
	Name      string `json:"name"`
	Version   string `json:"version"`
	GoVersion string `json:"go_version"`
	GitCommit string `json:"git_commit"`
	BuildTime string `json:"build_time"`
	OS        string `json:"os"`
	Arch      string `json:"arch"`
}

type Installation struct {
	ID                  string            `json:"id"`
	RootDir             string            `json:"root_dir"`
	FFmpeg              string            `json:"ffmpeg"`
	FFprobe             string            `json:"ffprobe"`
	FFplay              string            `json:"ffplay"`
	Sources             []string          `json:"sources"`
	Status              string            `json:"status"`
	Version             string            `json:"version,omitempty"`
	Fingerprint         string            `json:"fingerprint,omitempty"`
	VersionStdoutSHA256 string            `json:"version_stdout_sha256,omitempty"`
	LicenseStdoutSHA256 string            `json:"license_stdout_sha256,omitempty"`
	Warnings            []Warning         `json:"warnings"`
	BinarySHA           map[string]string `json:"binary_sha256,omitempty"`
}

type Warning struct {
	Code    string         `json:"code"`
	Message string         `json:"message"`
	Details map[string]any `json:"details,omitempty"`
}

type DetectError struct {
	Code    string         `json:"code"`
	Message string         `json:"message"`
	Details map[string]any `json:"details,omitempty"`
}

type DetectData struct {
	Schema        string         `json:"schema"`
	Placeholder   bool           `json:"placeholder,omitempty"`
	Installations []Installation `json:"installations"`
	Errors        []DetectError  `json:"errors"`
}

type Check struct {
	Name   string `json:"name"`
	OK     bool   `json:"ok"`
	Detail string `json:"detail"`
}

type ValidateData struct {
	Schema         string    `json:"schema"`
	InstallationID string    `json:"installation_id"`
	Status         string    `json:"status"`
	Checks         []Check   `json:"checks"`
	Warnings       []Warning `json:"warnings"`
}

func (v ValidateData) MarshalJSON() ([]byte, error) {
	if v.Checks == nil {
		v.Checks = []Check{}
	}
	if v.Warnings == nil {
		v.Warnings = []Warning{}
	}
	type alias ValidateData
	return json.Marshal(alias(v))
}

func (i Installation) MarshalJSON() ([]byte, error) {
	if i.Sources == nil {
		i.Sources = []string{}
	}
	if i.Warnings == nil {
		i.Warnings = []Warning{}
	}
	type alias Installation
	return json.Marshal(alias(i))
}

func (d DetectData) MarshalJSON() ([]byte, error) {
	if d.Installations == nil {
		d.Installations = []Installation{}
	}
	if d.Errors == nil {
		d.Errors = []DetectError{}
	}
	type alias DetectData
	return json.Marshal(alias(d))
}

type CapabilityCommand struct {
	OK            bool   `json:"ok"`
	ExitCode      int    `json:"exit_code"`
	CommandLine   string `json:"command_line,omitempty"`
	StdoutSHA256  string `json:"stdout_sha256"`
	StderrSHA256  string `json:"stderr_sha256"`
	DurationMs    int64  `json:"duration_ms"`
	StdoutBytes   int64  `json:"stdout_bytes,omitempty"`
	StderrBytes   int64  `json:"stderr_bytes,omitempty"`
	Truncated     bool   `json:"truncated,omitempty"`
	StderrSummary string `json:"stderr_summary,omitempty"`
	Error         string `json:"error,omitempty"`
}

type CapabilityEntry struct {
	Name        string `json:"name"`
	Flags       string `json:"flags,omitempty"`
	Description string `json:"description,omitempty"`
	Raw         string `json:"raw,omitempty"`
}

type VersionInfo struct {
	Raw           string `json:"raw,omitempty"`
	Version       string `json:"version,omitempty"`
	Configuration string `json:"configuration,omitempty"`
}

type LicenseInfo struct {
	Raw     string `json:"raw,omitempty"`
	Summary string `json:"summary,omitempty"`
}

type HelpOptionValue struct {
	Name        string `json:"name"`
	Value       string `json:"value,omitempty"`
	Flags       string `json:"flags,omitempty"`
	Description string `json:"description,omitempty"`
}

type MuxerDefaults struct {
	CommonExtensions     []string `json:"common_extensions,omitempty"`
	MimeType             string   `json:"mime_type,omitempty"`
	DefaultVideoCodec    string   `json:"default_video_codec,omitempty"`
	DefaultAudioCodec    string   `json:"default_audio_codec,omitempty"`
	DefaultSubtitleCodec string   `json:"default_subtitle_codec,omitempty"`
}

type HelpOption struct {
	Section     string            `json:"section,omitempty"`
	Name        string            `json:"name"`
	Type        string            `json:"type,omitempty"`
	Flags       string            `json:"flags,omitempty"`
	Description string            `json:"description,omitempty"`
	Default     string            `json:"default,omitempty"`
	Min         string            `json:"min,omitempty"`
	Max         string            `json:"max,omitempty"`
	Values      []HelpOptionValue `json:"values,omitempty"`
}

type HelpInfo struct {
	Topic                   string         `json:"topic,omitempty"`
	DocsURL                 string         `json:"docs_url,omitempty"`
	Raw                     string         `json:"raw,omitempty"`
	StdoutSHA256            string         `json:"stdout_sha256,omitempty"`
	Found                   bool           `json:"found"`
	Summary                 string         `json:"summary,omitempty"`
	Capabilities            []string       `json:"capabilities,omitempty"`
	SupportedPixelFormats   []string       `json:"supported_pixel_formats,omitempty"`
	SupportedFramerates     []string       `json:"supported_framerates,omitempty"`
	SupportedHWDevices      []string       `json:"supported_hw_devices,omitempty"`
	SupportedSampleRates    []int          `json:"supported_sample_rates,omitempty"`
	SupportedSampleFormats  []string       `json:"supported_sample_formats,omitempty"`
	SupportedChannelLayouts []string       `json:"supported_channel_layouts,omitempty"`
	MuxerDefaults           *MuxerDefaults `json:"muxer_defaults,omitempty"`
	Options                 []HelpOption   `json:"options,omitempty"`
}

// CapabilityHelpData is the data object of `capabilities --help-topic <topic>`,
// `capabilities topic <topic>`, and `capabilities options`.
type CapabilityHelpData struct {
	Schema                  string         `json:"schema"`
	InstallationID          string         `json:"installation_id"`
	Fingerprint             string         `json:"fingerprint"`
	Topic                   string         `json:"topic"`
	Query                   string         `json:"query,omitempty"`
	Queries                 []string       `json:"queries,omitempty"`
	NormalizedArg           string         `json:"normalized_arg,omitempty"`
	StreamSpecifier         string         `json:"stream_specifier,omitempty"`
	StreamTarget            string         `json:"stream_target,omitempty"`
	Aliases                 []string       `json:"aliases,omitempty"`
	Command                 string         `json:"command"`
	CommandLine             string         `json:"command_line,omitempty"`
	DocsURL                 string         `json:"docs_url,omitempty"`
	Found                   bool           `json:"found"`
	StdoutSHA256            string         `json:"stdout_sha256,omitempty"`
	Summary                 string         `json:"summary,omitempty"`
	Capabilities            []string       `json:"capabilities,omitempty"`
	SupportedPixelFormats   []string       `json:"supported_pixel_formats,omitempty"`
	SupportedFramerates     []string       `json:"supported_framerates,omitempty"`
	SupportedHWDevices      []string       `json:"supported_hw_devices,omitempty"`
	SupportedSampleRates    []int          `json:"supported_sample_rates,omitempty"`
	SupportedSampleFormats  []string       `json:"supported_sample_formats,omitempty"`
	SupportedChannelLayouts []string       `json:"supported_channel_layouts,omitempty"`
	MuxerDefaults           *MuxerDefaults `json:"muxer_defaults,omitempty"`
	Match                   string         `json:"match,omitempty"`
	TotalOptions            int            `json:"total_options,omitempty"`
	Options                 []HelpOption   `json:"options"`
	Raw                     string         `json:"raw,omitempty"`
	CacheHit                bool           `json:"cache_hit,omitempty"`
	Warnings                []Warning      `json:"warnings"`
}

// Normalize replaces nil slices with empty slices so JSON output is stable.
func (h CapabilityHelpData) Normalize() CapabilityHelpData {
	if h.Options == nil {
		h.Options = []HelpOption{}
	}
	if h.Warnings == nil {
		h.Warnings = []Warning{}
	}
	return h
}

// StripRaw returns a copy with Raw cleared.
func (h CapabilityHelpData) StripRaw() CapabilityHelpData {
	h.Raw = ""
	return h.Normalize()
}

func (h CapabilityHelpData) MarshalJSON() ([]byte, error) {
	type alias CapabilityHelpData
	return json.Marshal(alias(h.Normalize()))
}

type CapabilitySet struct {
	Schema                  string                       `json:"schema"`
	InstallationID          string                       `json:"installation_id"`
	Fingerprint             string                       `json:"fingerprint"`
	InstallationFingerprint string                       `json:"installation_fingerprint,omitempty"`
	CreatedAt               string                       `json:"created_at,omitempty"`
	CacheHit                bool                         `json:"cache_hit,omitempty"`
	Commands                map[string]CapabilityCommand `json:"commands"`
	Version                 VersionInfo                  `json:"version"`
	License                 LicenseInfo                  `json:"license"`
	Formats                 []CapabilityEntry            `json:"formats"`
	Muxers                  []CapabilityEntry            `json:"muxers"`
	Demuxers                []CapabilityEntry            `json:"demuxers"`
	Devices                 []CapabilityEntry            `json:"devices"`
	Decoders                []CapabilityEntry            `json:"decoders"`
	Encoders                []CapabilityEntry            `json:"encoders"`
	Codecs                  []CapabilityEntry            `json:"codecs"`
	Filters                 []CapabilityEntry            `json:"filters"`
	HWAccels                []CapabilityEntry            `json:"hwaccels"`
	Protocols               []CapabilityEntry            `json:"protocols"`
	BSFs                    []CapabilityEntry            `json:"bsfs"`
	PixelFormats            []CapabilityEntry            `json:"pixel_formats"`
	ChannelLayouts          []CapabilityEntry            `json:"channel_layouts"`
	SampleFormats           []CapabilityEntry            `json:"sample_formats"`
	BuildConf               []CapabilityEntry            `json:"buildconf"`
	Help                    map[string]HelpInfo          `json:"help"`
	Warnings                []Warning                    `json:"warnings"`
}

// Normalize replaces nil collections with empty ones so JSON output is
// stable (`[]` / `{}` instead of `null`).
func (c CapabilitySet) Normalize() CapabilitySet {
	if c.Commands == nil {
		c.Commands = map[string]CapabilityCommand{}
	}
	if c.Help == nil {
		c.Help = map[string]HelpInfo{}
	}
	if c.Formats == nil {
		c.Formats = []CapabilityEntry{}
	}
	if c.Muxers == nil {
		c.Muxers = []CapabilityEntry{}
	}
	if c.Demuxers == nil {
		c.Demuxers = []CapabilityEntry{}
	}
	if c.Devices == nil {
		c.Devices = []CapabilityEntry{}
	}
	if c.Decoders == nil {
		c.Decoders = []CapabilityEntry{}
	}
	if c.Encoders == nil {
		c.Encoders = []CapabilityEntry{}
	}
	if c.Codecs == nil {
		c.Codecs = []CapabilityEntry{}
	}
	if c.Filters == nil {
		c.Filters = []CapabilityEntry{}
	}
	if c.HWAccels == nil {
		c.HWAccels = []CapabilityEntry{}
	}
	if c.Protocols == nil {
		c.Protocols = []CapabilityEntry{}
	}
	if c.BSFs == nil {
		c.BSFs = []CapabilityEntry{}
	}
	if c.PixelFormats == nil {
		c.PixelFormats = []CapabilityEntry{}
	}
	if c.ChannelLayouts == nil {
		c.ChannelLayouts = []CapabilityEntry{}
	}
	if c.SampleFormats == nil {
		c.SampleFormats = []CapabilityEntry{}
	}
	if c.BuildConf == nil {
		c.BuildConf = []CapabilityEntry{}
	}
	if c.Warnings == nil {
		c.Warnings = []Warning{}
	}
	return c
}

// StripRaw returns a copy with all raw FFmpeg output strings cleared.
func (c CapabilitySet) StripRaw() CapabilitySet {
	c = c.Normalize()
	c.Version.Raw = ""
	c.License.Raw = ""
	c.Formats = stripEntriesRaw(c.Formats)
	c.Muxers = stripEntriesRaw(c.Muxers)
	c.Demuxers = stripEntriesRaw(c.Demuxers)
	c.Devices = stripEntriesRaw(c.Devices)
	c.Decoders = stripEntriesRaw(c.Decoders)
	c.Encoders = stripEntriesRaw(c.Encoders)
	c.Codecs = stripEntriesRaw(c.Codecs)
	c.Filters = stripEntriesRaw(c.Filters)
	c.HWAccels = stripEntriesRaw(c.HWAccels)
	c.Protocols = stripEntriesRaw(c.Protocols)
	c.BSFs = stripEntriesRaw(c.BSFs)
	c.PixelFormats = stripEntriesRaw(c.PixelFormats)
	c.ChannelLayouts = stripEntriesRaw(c.ChannelLayouts)
	c.SampleFormats = stripEntriesRaw(c.SampleFormats)
	c.BuildConf = stripEntriesRaw(c.BuildConf)
	if len(c.Help) > 0 {
		strippedHelp := make(map[string]HelpInfo, len(c.Help))
		for k, info := range c.Help {
			info.Raw = ""
			strippedHelp[k] = info
		}
		c.Help = strippedHelp
	}
	return c
}

func stripEntriesRaw(entries []CapabilityEntry) []CapabilityEntry {
	if len(entries) == 0 {
		return []CapabilityEntry{}
	}
	out := make([]CapabilityEntry, len(entries))
	for i, entry := range entries {
		entry.Raw = ""
		out[i] = entry
	}
	return out
}

func (c CapabilitySet) MarshalJSON() ([]byte, error) {
	type alias CapabilitySet
	return json.Marshal(alias(c.Normalize()))
}
