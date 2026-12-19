package contractv2

import (
	"fmt"
	"maps"
	"slices"
	"strconv"
	"strings"

	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/core/model"
)

const (
	// MaxFullRawStderrBytes caps raw diagnostic stderr embedded in full detail views.
	MaxFullRawStderrBytes = 4096
)

// VersionView is the v2 projected payload for `version`.
type VersionView struct {
	Name      string `json:"name" cbor:"name"`
	Version   string `json:"version" cbor:"version"`
	OS        string `json:"os" cbor:"os"`
	Arch      string `json:"arch" cbor:"arch"`
	GoVersion string `json:"go_version,omitzero" cbor:"go_version,omitempty"`
	GitCommit string `json:"git_commit,omitzero" cbor:"git_commit,omitempty"`
	BuildTime string `json:"build_time,omitzero" cbor:"build_time,omitempty"`
}

// ProjectVersion projects model.VersionData according to DetailLevel.
func ProjectVersion(src model.VersionData, level DetailLevel) VersionView {
	view := VersionView{
		Name:    src.Name,
		Version: src.Version,
		OS:      src.OS,
		Arch:    src.Arch,
	}
	if level == DetailCompact || level == "" {
		return view
	}
	view.GoVersion = src.GoVersion
	view.GitCommit = src.GitCommit
	if level == DetailStandard {
		return view
	}
	view.BuildTime = src.BuildTime
	return view
}

// InstallationView is the v2 projected view of one discovered FFmpeg installation.
type InstallationView struct {
	ID                  string            `json:"id" cbor:"id"`
	Version             string            `json:"version,omitzero" cbor:"version,omitempty"`
	Status              string            `json:"status" cbor:"status"`
	FFmpeg              string            `json:"ffmpeg,omitzero" cbor:"ffmpeg,omitempty"`
	RootDir             string            `json:"root_dir,omitzero" cbor:"root_dir,omitempty"`
	FFprobe             string            `json:"ffprobe,omitzero" cbor:"ffprobe,omitempty"`
	FFplay              string            `json:"ffplay,omitzero" cbor:"ffplay,omitempty"`
	Sources             []string          `json:"sources,omitzero" cbor:"sources,omitempty"`
	Fingerprint         string            `json:"fingerprint,omitzero" cbor:"fingerprint,omitempty"`
	VersionStdoutSHA256 string            `json:"version_stdout_sha256,omitzero" cbor:"version_stdout_sha256,omitempty"`
	LicenseStdoutSHA256 string            `json:"license_stdout_sha256,omitzero" cbor:"license_stdout_sha256,omitempty"`
	BinarySHA256        map[string]string `json:"binary_sha256,omitzero" cbor:"binary_sha256,omitempty"`
	Warnings            []Warning         `json:"warnings,omitzero" cbor:"warnings,omitempty"`
}

// FilterEnv exposes canonical wire field names for --where filtering on installations.
func (v InstallationView) FilterEnv() map[string]any {
	return map[string]any{
		"id":          v.ID,
		"version":     v.Version,
		"status":      v.Status,
		"ffmpeg":      v.FFmpeg,
		"ffprobe":     v.FFprobe,
		"ffplay":      v.FFplay,
		"root_dir":    v.RootDir,
		"sources":     v.Sources,
		"fingerprint": v.Fingerprint,
	}
}

// DetectView is the v2 projected payload for `detect`.
type DetectView struct {
	Found         bool               `json:"found" cbor:"found"`
	Count         int                `json:"count" cbor:"count"`
	Installations []InstallationView `json:"installations" cbor:"installations"`
	Errors        []ErrorPayload     `json:"errors,omitzero" cbor:"errors,omitempty"`
}

// ProjectInstallation projects a single FFmpeg installation record.
func ProjectInstallation(src model.Installation, level DetailLevel) InstallationView {
	view := InstallationView{
		ID:      src.ID,
		Version: src.Version,
		Status:  src.Status,
		FFmpeg:  src.FFmpeg,
	}
	if level == DetailCompact || level == "" {
		return view
	}
	view.RootDir = src.RootDir
	view.FFprobe = src.FFprobe
	view.FFplay = src.FFplay
	view.Sources = slices.Clone(src.Sources)
	view.Fingerprint = src.Fingerprint
	if level == DetailStandard {
		return view
	}
	view.VersionStdoutSHA256 = src.VersionStdoutSHA256
	view.LicenseStdoutSHA256 = src.LicenseStdoutSHA256
	if len(src.BinarySHA) > 0 {
		view.BinarySHA256 = maps.Clone(src.BinarySHA)
	}
	view.Warnings = convertWarnings(src.Warnings)
	return view
}

// ProjectDetect projects model.DetectData according to DetailLevel.
func ProjectDetect(src model.DetectData, level DetailLevel) DetectView {
	insts := make([]InstallationView, 0, len(src.Installations))
	for _, item := range src.Installations {
		insts = append(insts, ProjectInstallation(item, level))
	}
	view := DetectView{
		Found:         len(insts) > 0,
		Count:         len(insts),
		Installations: insts,
	}
	if len(src.Errors) > 0 {
		errs := make([]ErrorPayload, 0, len(src.Errors))
		for _, e := range src.Errors {
			ep := ErrorPayload{Code: e.Code, Message: e.Message}
			if level != DetailCompact && level != "" && len(e.Details) > 0 {
				ep.Details = maps.Clone(e.Details)
			}
			errs = append(errs, ep)
		}
		view.Errors = errs
	}
	return view
}

// GPUView is the v2 projected view of one graphics/compute adapter.
type GPUView struct {
	Index            int    `json:"index" cbor:"index"`
	Name             string `json:"name" cbor:"name"`
	Vendor           string `json:"vendor" cbor:"vendor"`
	Kind             string `json:"kind" cbor:"kind"`
	DedicatedVRAMMiB uint64 `json:"dedicated_vram_mib,omitzero" cbor:"dedicated_vram_mib,omitempty"`
	DriverVersion    string `json:"driver_version,omitzero" cbor:"driver_version,omitempty"`
	SharedMemMiB     uint64 `json:"shared_mem_mib,omitzero" cbor:"shared_mem_mib,omitempty"`
	RenderNode       string `json:"render_node,omitzero" cbor:"render_node,omitempty"`
	Accessible       *bool  `json:"accessible,omitzero" cbor:"accessible,omitempty"`
	VendorID         string `json:"vendor_id,omitzero" cbor:"vendor_id,omitempty"`
	DeviceID         string `json:"device_id,omitzero" cbor:"device_id,omitempty"`
	BusInfo          string `json:"bus_info,omitzero" cbor:"bus_info,omitempty"`
	Confidence       string `json:"confidence,omitzero" cbor:"confidence,omitempty"`
	Evidence         string `json:"evidence,omitzero" cbor:"evidence,omitempty"`
	Source           string `json:"source,omitzero" cbor:"source,omitempty"`
	AccessNote       string `json:"access_note,omitzero" cbor:"access_note,omitempty"`
}

// FilterEnv exposes canonical wire field names for --where filtering on GPUs.
func (v GPUView) FilterEnv() map[string]any {
	var accessible any
	if v.Accessible != nil {
		accessible = *v.Accessible
	}
	return map[string]any{
		"index":              v.Index,
		"name":               v.Name,
		"vendor":             v.Vendor,
		"kind":               v.Kind,
		"dedicated_vram_mib": v.DedicatedVRAMMiB,
		"driver_version":     v.DriverVersion,
		"accessible":         accessible,
	}
}

// RuntimeProbeView is the v2 projected view of a dynamic acceleration runtime probe.
type RuntimeProbeView struct {
	Name    string     `json:"name" cbor:"name"`
	State   ProbeState `json:"state" cbor:"state"`
	Version string     `json:"version,omitzero" cbor:"version,omitempty"`
	Library string     `json:"library,omitzero" cbor:"library,omitempty"`
	Detail  string     `json:"detail,omitzero" cbor:"detail,omitempty"`
}

// HardwareHostView is the v2 projected host metadata.
type HardwareHostView struct {
	OS              string `json:"os" cbor:"os"`
	Arch            string `json:"arch" cbor:"arch"`
	Platform        string `json:"platform,omitzero" cbor:"platform,omitempty"`
	PlatformVersion string `json:"platform_version,omitzero" cbor:"platform_version,omitempty"`
	KernelVersion   string `json:"kernel_version,omitzero" cbor:"kernel_version,omitempty"`
	X64Level        int    `json:"x64_level,omitzero" cbor:"x64_level,omitempty"`
	GlibcVersion    string `json:"glibc_version,omitzero" cbor:"glibc_version,omitempty"`
	WindowsBuild    uint32 `json:"windows_build,omitzero" cbor:"windows_build,omitempty"`
	MacOSVersion    string `json:"macos_version,omitzero" cbor:"macos_version,omitempty"`
	WSL             bool   `json:"wsl,omitzero" cbor:"wsl,omitempty"`
	Container       bool   `json:"container,omitzero" cbor:"container,omitempty"`
	MountFS         string `json:"mount_fs,omitzero" cbor:"mount_fs,omitempty"`
	MountNoExec     bool   `json:"mount_noexec,omitzero" cbor:"mount_noexec,omitempty"`
}

// HardwareCPUView is the v2 projected CPU metadata.
type HardwareCPUView struct {
	PhysicalCores int      `json:"physical_cores" cbor:"physical_cores"`
	LogicalCores  int      `json:"logical_cores" cbor:"logical_cores"`
	Brand         string   `json:"brand,omitzero" cbor:"brand,omitempty"`
	Vendor        string   `json:"vendor,omitzero" cbor:"vendor,omitempty"`
	SIMD          []string `json:"simd,omitzero" cbor:"simd,omitempty"`
	CacheL2KB     int      `json:"cache_l2_kb,omitzero" cbor:"cache_l2_kb,omitempty"`
	CacheL3KB     int      `json:"cache_l3_kb,omitzero" cbor:"cache_l3_kb,omitempty"`
	Hybrid        bool     `json:"hybrid,omitzero" cbor:"hybrid,omitempty"`
}

// HardwareMemoryView is the v2 projected memory metadata in MiB.
type HardwareMemoryView struct {
	TotalMiB     uint64 `json:"total_mib" cbor:"total_mib"`
	AvailableMiB uint64 `json:"available_mib" cbor:"available_mib"`
}

// HardwareView is the v2 projected payload for `hardware`.
type HardwareView struct {
	Host              HardwareHostView   `json:"host" cbor:"host"`
	CPU               HardwareCPUView    `json:"cpu" cbor:"cpu"`
	Memory            HardwareMemoryView `json:"memory" cbor:"memory"`
	GPUs              []GPUView          `json:"gpus" cbor:"gpus"`
	CandidateBackends []string           `json:"candidate_backends,omitzero" cbor:"candidate_backends,omitempty"`
	Runtimes          []RuntimeProbeView `json:"runtimes,omitzero" cbor:"runtimes,omitempty"`
	CollectedAt       string             `json:"collected_at,omitzero" cbor:"collected_at,omitempty"`
	Warnings          []Warning          `json:"warnings,omitzero" cbor:"warnings,omitempty"`
}

// ProjectGPU projects a single GPUAdapter into a GPUView.
func ProjectGPU(g model.GPUAdapter, level DetailLevel) GPUView {
	view := GPUView{
		Index:            g.Index,
		Name:             g.Name,
		Vendor:           g.Vendor,
		Kind:             g.Kind,
		DedicatedVRAMMiB: g.DedicatedVRAMMB,
		DriverVersion:    g.DriverVersion,
	}
	if level == DetailCompact || level == "" {
		return view
	}
	view.SharedMemMiB = g.SharedMemMB
	view.RenderNode = g.RenderNode
	view.Accessible = g.Accessible
	if level == DetailStandard {
		return view
	}
	view.VendorID = g.VendorID
	view.DeviceID = g.DeviceID
	view.BusInfo = g.BusInfo
	view.Confidence = g.Confidence
	view.Evidence = g.Evidence
	view.Source = g.Source
	view.AccessNote = g.AccessNote
	return view
}

// ProjectHardware projects model.HardwareData according to DetailLevel.
func ProjectHardware(src model.HardwareData, level DetailLevel) HardwareView {
	gpus := make([]GPUView, 0, len(src.GPUs))
	for _, g := range src.GPUs {
		gpus = append(gpus, ProjectGPU(g, level))
	}
	view := HardwareView{
		Host: HardwareHostView{
			OS:   src.Host.OS,
			Arch: src.Host.Arch,
		},
		CPU: HardwareCPUView{
			PhysicalCores: src.CPU.PhysicalCores,
			LogicalCores:  src.CPU.LogicalCores,
		},
		Memory: HardwareMemoryView{
			TotalMiB:     src.Memory.TotalMB,
			AvailableMiB: src.Memory.AvailableMB,
		},
		GPUs:              gpus,
		CandidateBackends: slices.Clone(src.CandidateBackends),
	}
	if level == DetailCompact || level == "" {
		return view
	}
	view.Host.Platform = src.Host.Platform
	view.Host.PlatformVersion = src.Host.PlatformVersion
	view.Host.KernelVersion = src.Host.KernelVersion
	view.Host.X64Level = src.Host.X64Level
	view.Host.GlibcVersion = src.Host.GlibcVersion
	view.Host.WindowsBuild = src.Host.WindowsBuild
	view.Host.MacOSVersion = src.Host.MacOSVersion
	view.Host.WSL = src.Host.WSL
	view.Host.Container = src.Host.Container

	view.CPU.Brand = src.CPU.Brand
	view.CPU.Vendor = src.CPU.Vendor
	view.CPU.SIMD = slices.Clone(src.CPU.SIMD)

	if len(src.Runtimes) > 0 {
		runtimes := make([]RuntimeProbeView, 0, len(src.Runtimes))
		for _, rt := range src.Runtimes {
			state := ProbeUnsupported
			if rt.Available {
				state = ProbeSupported
			}
			rv := RuntimeProbeView{
				Name:    rt.Name,
				State:   state,
				Version: rt.Version,
			}
			if level == DetailFull {
				rv.Library = rt.Library
				rv.Detail = rt.Detail
			}
			runtimes = append(runtimes, rv)
		}
		view.Runtimes = runtimes
	}
	view.Warnings = convertWarnings(src.Warnings)
	if level == DetailStandard {
		return view
	}

	view.CollectedAt = src.CollectedAt
	view.Host.MountFS = src.Host.MountFS
	view.Host.MountNoExec = src.Host.MountNoExec
	view.CPU.CacheL2KB = src.CPU.CacheL2KB
	view.CPU.CacheL3KB = src.CPU.CacheL3KB
	view.CPU.Hybrid = src.CPU.Hybrid
	return view
}

// CapabilityListView is the v2 projected payload for single-kind `capabilities` list responses.
type CapabilityListView struct {
	InstallationID string           `json:"installation_id,omitzero" cbor:"installation_id,omitempty"`
	Kind           string           `json:"kind" cbor:"kind"`
	Count          int              `json:"count" cbor:"count"`
	Total          int              `json:"total,omitzero" cbor:"total,omitempty"`
	Items          []CapabilityView `json:"items" cbor:"items"`
	Fingerprint    string           `json:"fingerprint,omitzero" cbor:"fingerprint,omitempty"`
	CacheHit       *bool            `json:"cache_hit,omitzero" cbor:"cache_hit,omitempty"`
	CommandLine    string           `json:"command_line,omitzero" cbor:"command_line,omitempty"`
	DocsURL        string           `json:"docs_url,omitzero" cbor:"docs_url,omitempty"`
	Warnings       []Warning        `json:"warnings,omitzero" cbor:"warnings,omitempty"`
}

// ConvertCapabilityEntries converts v1 CapabilityEntry items into canonical CapabilityRecords.
func ConvertCapabilityEntries(kind string, entries []model.CapabilityEntry) []CapabilityRecord {
	out := make([]CapabilityRecord, 0, len(entries))
	for _, e := range entries {
		hw := inferCapabilityHardwareState(kind, e.Name, e.Flags)
		out = append(out, CapabilityRecord{
			Name:        e.Name,
			Kind:        kind,
			MediaType:   inferCapabilityMediaType(kind, e.Flags, e.Description),
			Hardware:    hw,
			Description: e.Description,
			Flags:       e.Flags,
			RawLine:     e.Raw,
		})
	}
	return out
}

// ProjectCapabilityList projects CapabilityListData with optional --where filter, --limit, and --cursor.
func ProjectCapabilityList(
	src model.CapabilityListData,
	level DetailLevel,
	filter *Filter,
	limit int,
	cursor string,
) (CapabilityListView, string, error) {
	records := ConvertCapabilityEntries(src.Kind, src.Entries)
	items, nextCursor, totalMatched, err := FilterAndPaginate(records, level, ProjectCapability, filter, limit, cursor)
	if err != nil {
		return CapabilityListView{}, "", err
	}

	total := src.TotalEntries
	if total == 0 || filter != nil {
		total = totalMatched
	}
	view := CapabilityListView{
		Kind:  src.Kind,
		Count: len(items),
		Total: total,
		Items: items,
	}
	if level != DetailCompact && level != "" {
		view.InstallationID = src.InstallationID
		view.Fingerprint = src.Fingerprint
		hit := src.CacheHit
		view.CacheHit = &hit
		view.Warnings = convertWarnings(src.Warnings)
	}
	if level == DetailFull {
		view.CommandLine = src.CommandLine
		view.DocsURL = src.DocsURL
	}
	return view, nextCursor, nil
}

// PreflightCheckView is the v2 projected view of a single preflight check.
// Preserves declared/verified/status distinctions and omits heavy diagnostics by default.
type PreflightCheckView struct {
	Kind              string                      `json:"kind" cbor:"kind"`
	Name              string                      `json:"name" cbor:"name"`
	Backend           string                      `json:"backend,omitzero" cbor:"backend,omitempty"`
	Declared          bool                        `json:"declared" cbor:"declared"`
	Verified          bool                        `json:"verified" cbor:"verified"`
	Status            string                      `json:"status" cbor:"status"`
	FailureReason     string                      `json:"failure_reason,omitzero" cbor:"failure_reason,omitempty"`
	VerificationStage string                      `json:"verification_stage,omitzero" cbor:"verification_stage,omitempty"`
	VerifyStages      []string                    `json:"verify_stages,omitzero" cbor:"verify_stages,omitempty"`
	ExitCode          *int                        `json:"exit_code,omitzero" cbor:"exit_code,omitempty"`
	DurationMs        int64                       `json:"duration_ms,omitzero" cbor:"duration_ms,omitempty"`
	StderrSummary     string                      `json:"stderr_summary,omitzero" cbor:"stderr_summary,omitempty"`
	Hint              string                      `json:"hint,omitzero" cbor:"hint,omitempty"`
	CommandLine       string                      `json:"command_line,omitzero" cbor:"command_line,omitempty"`
	VerifyCommands    []model.PreflightVerifyStep `json:"verify_commands,omitzero" cbor:"verify_commands,omitempty"`
	RawStderr         string                      `json:"raw_stderr,omitzero" cbor:"raw_stderr,omitempty"`
}

// FilterEnv exposes canonical wire field names for --where filtering on preflight checks.
func (v PreflightCheckView) FilterEnv() map[string]any {
	return map[string]any{
		"kind":           v.Kind,
		"name":           v.Name,
		"backend":        v.Backend,
		"declared":       v.Declared,
		"verified":       v.Verified,
		"status":         v.Status,
		"failure_reason": v.FailureReason,
		"format":         "",
		"encoders":       []string{},
		"media_types":    []string{},
		"codec_key":      "",
	}
}

// PreflightFormatProbeView is the v2 projected item for a single format probe.
type PreflightFormatProbeView struct {
	Format            string                      `json:"format" cbor:"format"`
	Encoders          []string                    `json:"encoders" cbor:"encoders"`
	MediaTypes        []string                    `json:"media_types,omitzero" cbor:"media_types,omitempty"`
	CodecKey          string                      `json:"codec_key,omitzero" cbor:"codec_key,omitempty"`
	Declared          bool                        `json:"declared" cbor:"declared"`
	Verified          bool                        `json:"verified" cbor:"verified"`
	Status            string                      `json:"status" cbor:"status"`
	VerificationStage string                      `json:"verification_stage,omitzero" cbor:"verification_stage,omitempty"`
	VerifyStages      []string                    `json:"verify_stages,omitzero" cbor:"verify_stages,omitempty"`
	FailureReason     string                      `json:"failure_reason,omitzero" cbor:"failure_reason,omitempty"`
	Hint              string                      `json:"hint,omitzero" cbor:"hint,omitempty"`
	DurationMs        int64                       `json:"duration_ms,omitzero" cbor:"duration_ms,omitempty"`
	ExitCode          *int                        `json:"exit_code,omitzero" cbor:"exit_code,omitempty"`
	StderrSummary     string                      `json:"stderr_summary,omitzero" cbor:"stderr_summary,omitempty"`
	CommandLine       string                      `json:"command_line,omitzero" cbor:"command_line,omitempty"`
	VerifyCommands    []model.PreflightVerifyStep `json:"verify_commands,omitzero" cbor:"verify_commands,omitempty"`
	RawStderr         string                      `json:"raw_stderr,omitzero" cbor:"raw_stderr,omitempty"`
}

// FilterEnv exposes canonical wire-named fields for --where evaluation on format probes.
func (v PreflightFormatProbeView) FilterEnv() map[string]any {
	encoders := v.Encoders
	if encoders == nil {
		encoders = []string{}
	}
	mediaTypes := v.MediaTypes
	if mediaTypes == nil {
		mediaTypes = []string{}
	}
	return map[string]any{
		"kind":           "format",
		"name":           v.Format,
		"backend":        "",
		"declared":       v.Declared,
		"verified":       v.Verified,
		"status":         v.Status,
		"failure_reason": v.FailureReason,
		"format":         v.Format,
		"encoders":       encoders,
		"media_types":    mediaTypes,
		"codec_key":      v.CodecKey,
	}
}

// PreflightView is the v2 projected payload for `preflight`.
// Does NOT duplicate full hardware blobs; references installation_id / fingerprint instead.
type PreflightView struct {
	InstallationID string                     `json:"installation_id" cbor:"installation_id"`
	Scope          string                     `json:"scope" cbor:"scope"`
	Summary        model.PreflightSummary     `json:"summary" cbor:"summary"`
	Checks         []PreflightCheckView       `json:"checks" cbor:"checks"`
	FormatProbes   []PreflightFormatProbeView `json:"format_probes,omitzero" cbor:"format_probes,omitempty"`
	Fingerprint    string                     `json:"fingerprint,omitzero" cbor:"fingerprint,omitempty"`
	CollectedAt    string                     `json:"collected_at,omitzero" cbor:"collected_at,omitempty"`
	CacheHit       *bool                      `json:"cache_hit,omitzero" cbor:"cache_hit,omitempty"`
	Warnings       []Warning                  `json:"warnings,omitzero" cbor:"warnings,omitempty"`
}

// ProjectPreflightFormatProbe projects a single PreflightFormatProbe according to DetailLevel.
func ProjectPreflightFormatProbe(src model.PreflightFormatProbe, level DetailLevel) PreflightFormatProbeView {
	failed := src.Status != model.PreflightStatusSupported
	view := PreflightFormatProbeView{
		Format:     src.Format,
		Encoders:   slices.Clone(src.Encoders),
		MediaTypes: slices.Clone(src.MediaTypes),
		CodecKey:   src.CodecKey,
		Declared:   src.Declared,
		Verified:   src.Verified,
		Status:     src.Status,
	}
	if view.Encoders == nil {
		view.Encoders = []string{}
	}
	if failed {
		view.FailureReason = src.FailureReason
	}
	if level == DetailCompact || level == "" {
		return view
	}
	view.FailureReason = src.FailureReason
	view.VerificationStage = src.VerificationStage
	view.VerifyStages = slices.Clone(src.VerifyStages)
	view.DurationMs = src.DurationMs
	view.Hint = src.Hint
	if failed || src.ExitCode != 0 {
		code := src.ExitCode
		view.ExitCode = &code
		view.StderrSummary = src.StderrSummary
	}
	if level == DetailStandard {
		return view
	}
	code := src.ExitCode
	view.ExitCode = &code
	view.StderrSummary = src.StderrSummary
	view.CommandLine = src.CommandLine
	view.VerifyCommands = slices.Clone(src.VerifyCommands)
	view.RawStderr = truncateString(src.RawStderr, MaxFullRawStderrBytes)
	return view
}

// ProjectPreflightCheck projects a single PreflightCheck according to DetailLevel.
func ProjectPreflightCheck(src model.PreflightCheck, level DetailLevel) PreflightCheckView {
	failed := src.Status != model.PreflightStatusSupported
	view := PreflightCheckView{
		Kind:     src.Kind,
		Name:     src.Name,
		Backend:  src.Backend,
		Declared: src.Declared,
		Verified: src.Verified,
		Status:   src.Status,
	}
	if failed {
		view.FailureReason = src.FailureReason
	}
	if level == DetailCompact || level == "" {
		return view
	}
	view.FailureReason = src.FailureReason
	view.VerificationStage = src.VerificationStage
	view.VerifyStages = slices.Clone(src.VerifyStages)
	view.DurationMs = src.DurationMs
	view.Hint = src.Hint
	if failed || src.ExitCode != 0 {
		code := src.ExitCode
		view.ExitCode = &code
		view.StderrSummary = src.StderrSummary
	}
	if level == DetailStandard {
		return view
	}
	code := src.ExitCode
	view.ExitCode = &code
	view.StderrSummary = src.StderrSummary
	view.CommandLine = src.CommandLine
	view.VerifyCommands = slices.Clone(src.VerifyCommands)
	view.RawStderr = truncateString(src.RawStderr, MaxFullRawStderrBytes)
	return view
}

// ProjectPreflight projects model.PreflightData according to DetailLevel.
func ProjectPreflight(src model.PreflightData, level DetailLevel) PreflightView {
	checks := make([]PreflightCheckView, 0, len(src.Checks))
	for _, c := range src.Checks {
		checks = append(checks, ProjectPreflightCheck(c, level))
	}
	var formatProbes []PreflightFormatProbeView
	if len(src.FormatProbes) > 0 {
		formatProbes = make([]PreflightFormatProbeView, 0, len(src.FormatProbes))
		for _, p := range src.FormatProbes {
			formatProbes = append(formatProbes, ProjectPreflightFormatProbe(p, level))
		}
	}
	view := PreflightView{
		InstallationID: src.InstallationID,
		Scope:          src.Scope,
		Summary:        src.Summary,
		Checks:         checks,
		FormatProbes:   formatProbes,
	}
	if level == DetailCompact || level == "" {
		return view
	}
	view.Fingerprint = src.Fingerprint
	view.CollectedAt = src.CollectedAt
	hit := src.CacheHit
	view.CacheHit = &hit
	view.Warnings = convertWarnings(src.Warnings)
	return view
}

// DoctorView is the v2 projected payload for `doctor`.
type DoctorView struct {
	Healthy        bool          `json:"healthy" cbor:"healthy"`
	CheckCount     int           `json:"check_count" cbor:"check_count"`
	FailedChecks   []model.Check `json:"failed_checks,omitzero" cbor:"failed_checks,omitempty"`
	Checks         []model.Check `json:"checks,omitzero" cbor:"checks,omitempty"`
	Warnings       []Warning     `json:"warnings,omitzero" cbor:"warnings,omitempty"`
	JournalPending []string      `json:"journal_pending,omitzero" cbor:"journal_pending,omitempty"`
}

// ProjectDoctor projects model.DoctorData according to DetailLevel.
func ProjectDoctor(src model.DoctorData, level DetailLevel) DoctorView {
	view := DoctorView{
		Healthy:    src.Healthy,
		CheckCount: len(src.Checks),
	}
	for _, c := range src.Checks {
		if !c.OK {
			view.FailedChecks = append(view.FailedChecks, c)
		}
	}
	if len(src.JournalPending) > 0 {
		view.JournalPending = slices.Clone(src.JournalPending)
	}
	if level == DetailCompact || level == "" {
		return view
	}
	view.Checks = slices.Clone(src.Checks)
	view.Warnings = convertWarnings(src.Warnings)
	return view
}

// FilterAndPaginate projects items, applies an optional expr Filter, and slices by cursor/limit.
// Cursor is an opaque base-10 offset string ("0", "20", ...).
func FilterAndPaginate[T any, V any](
	items []T,
	level DetailLevel,
	projector Projector[T, V],
	filter *Filter,
	limit int,
	cursor string,
) ([]V, string, int, error) {
	offset := 0
	if strings.TrimSpace(cursor) != "" {
		parsed, err := strconv.Atoi(strings.TrimSpace(cursor))
		if err != nil || parsed < 0 {
			return nil, "", 0, fmt.Errorf("invalid cursor %q: expected non-negative integer offset", cursor)
		}
		offset = parsed
	}
	if limit < 0 {
		return nil, "", 0, fmt.Errorf("invalid limit %d: must be >= 0", limit)
	}

	matched := make([]V, 0, len(items))
	for view, err := range ProjectSlice(items, level, projector, filter) {
		if err != nil {
			return nil, "", 0, err
		}
		matched = append(matched, view)
	}
	totalMatched := len(matched)
	if offset >= totalMatched {
		return []V{}, "", totalMatched, nil
	}
	page := matched[offset:]
	nextCursor := ""
	if limit > 0 && len(page) > limit {
		page = page[:limit]
		nextCursor = strconv.Itoa(offset + limit)
	}
	return page, nextCursor, totalMatched, nil
}

// FilterSliceIndices returns the paginated original indices of items matching filter,
// always evaluating predicates against DetailFull views so compact projection never hides fields.
func FilterSliceIndices[T any, V any](
	items []T,
	projector Projector[T, V],
	filter *Filter,
	limit int,
	cursor string,
) ([]int, string, int, error) {
	offset := 0
	if strings.TrimSpace(cursor) != "" {
		parsed, err := strconv.Atoi(strings.TrimSpace(cursor))
		if err != nil || parsed < 0 {
			return nil, "", 0, fmt.Errorf("invalid cursor %q: expected non-negative integer offset", cursor)
		}
		offset = parsed
	}
	if limit < 0 {
		return nil, "", 0, fmt.Errorf("invalid limit %d: must be >= 0", limit)
	}

	matched := make([]int, 0, len(items))
	for i, item := range items {
		if filter != nil {
			ok, err := filter.Match(projector(item, DetailFull))
			if err != nil {
				return nil, "", 0, err
			}
			if !ok {
				continue
			}
		}
		matched = append(matched, i)
	}
	totalMatched := len(matched)
	if offset >= totalMatched {
		return []int{}, "", totalMatched, nil
	}
	page := matched[offset:]
	nextCursor := ""
	if limit > 0 && len(page) > limit {
		page = page[:limit]
		nextCursor = strconv.Itoa(offset + limit)
	}
	return page, nextCursor, totalMatched, nil
}

func convertWarnings(src []model.Warning) []Warning {
	if len(src) == 0 {
		return nil
	}
	out := make([]Warning, 0, len(src))
	for _, w := range src {
		out = append(out, Warning{
			Code:    w.Code,
			Message: w.Message,
			Details: maps.Clone(w.Details),
		})
	}
	return out
}

func inferCapabilityMediaType(kind, flags, description string) string {
	lowerFlags := strings.ToLower(flags)
	switch kind {
	case "encoders", "decoders", "codecs":
		switch {
		case strings.Contains(lowerFlags, "video"):
			return "video"
		case strings.Contains(lowerFlags, "audio"):
			return "audio"
		case strings.Contains(lowerFlags, "subtitle"):
			return "subtitle"
		case strings.Contains(lowerFlags, "data codec"):
			return "data"
		}
		if flags != "" && !strings.Contains(flags, " ") {
			idx := 0
			if kind == "codecs" && len(flags) >= 3 {
				idx = 2
			}
			switch flags[idx] {
			case 'V':
				return "video"
			case 'A':
				return "audio"
			case 'S':
				return "subtitle"
			case 'D':
				return "data"
			}
		}
		return ""
	case "filters":
		lowerDesc := strings.ToLower(description)
		switch {
		case strings.Contains(lowerDesc, "video"):
			return "video"
		case strings.Contains(lowerDesc, "audio"):
			return "audio"
		}
		return ""
	default:
		return ""
	}
}

func inferCapabilityHardwareState(kind, name, flags string) ProbeState {
	lower := strings.ToLower(name)
	if kind == "hwaccels" {
		return ProbeSupported
	}
	for _, token := range []string{"_nvenc", "_cuvid", "_qsv", "_amf", "_vaapi", "_videotoolbox", "_vulkan", "_d3d11va", "_d3d12va", "_mediacodec", "_v4l2m2m", "_rkmpp"} {
		if strings.Contains(lower, token) {
			return ProbeSupported
		}
	}
	if strings.Contains(flags, "H") {
		return ProbeSupported
	}
	if kind == "encoders" || kind == "decoders" {
		return ProbeUnsupported
	}
	return ProbeUnknown
}

func truncateString(s string, maxBytes int) string {
	if maxBytes <= 0 || len(s) <= maxBytes {
		return s
	}
	return s[:maxBytes]
}
