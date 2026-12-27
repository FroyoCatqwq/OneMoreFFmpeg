// Package model contains internal JSON contract models.
package model

import (
	"encoding/json/v2"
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
	Usable              bool              `json:"usable"`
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
	Usable         bool      `json:"usable"`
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
