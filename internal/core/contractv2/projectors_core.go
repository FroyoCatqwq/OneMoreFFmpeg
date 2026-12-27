package contractv2

import (
	"maps"
	"slices"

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
	Usable              bool              `json:"usable" cbor:"usable"`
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
		"usable":      v.Usable,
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
		Usable:  model.IsUsableStatus(src.Status),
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
