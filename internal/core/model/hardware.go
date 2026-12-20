package model

import "encoding/json/v2"

// HardwareHost captures OS, kernel, virtualization, and mount-point metadata.
type HardwareHost struct {
	OS              string `json:"os"`
	Arch            string `json:"arch"`
	Platform        string `json:"platform,omitempty"`
	PlatformVersion string `json:"platform_version,omitempty"`
	KernelVersion   string `json:"kernel_version,omitempty"`
	X64Level        int    `json:"x64_level,omitempty"`
	GlibcVersion    string `json:"glibc_version,omitempty"`
	WindowsBuild    uint32 `json:"windows_build,omitempty"`
	MacOSVersion    string `json:"macos_version,omitempty"`
	WSL             bool   `json:"wsl,omitempty"`
	Container       bool   `json:"container,omitempty"`
	MountFS         string `json:"mount_fs,omitempty"`
	MountNoExec     bool   `json:"mount_noexec,omitempty"`
}

// HardwareCPU captures CPU topology, cache sizes, and SIMD capabilities used to
// evaluate software encoder performance (e.g. libx265 / libsvtav1 / libvvenc).
type HardwareCPU struct {
	Vendor        string   `json:"vendor,omitempty"`
	Brand         string   `json:"brand,omitempty"`
	PhysicalCores int      `json:"physical_cores"`
	LogicalCores  int      `json:"logical_cores"`
	CacheL2KB     int      `json:"cache_l2_kb,omitempty"`
	CacheL3KB     int      `json:"cache_l3_kb,omitempty"`
	Hybrid        bool     `json:"hybrid,omitempty"`
	SIMD          []string `json:"simd"`
}

// HardwareMemory captures physical host memory in MiB.
type HardwareMemory struct {
	TotalMB     uint64 `json:"total_mb"`
	AvailableMB uint64 `json:"available_mb"`
}

// GPUAdapter describes one detected graphics/compute adapter.
type GPUAdapter struct {
	Index           int    `json:"index"`
	Name            string `json:"name"`
	Vendor          string `json:"vendor"`
	VendorID        string `json:"vendor_id,omitempty"`
	DeviceID        string `json:"device_id,omitempty"`
	Kind            string `json:"kind"`
	Confidence      string `json:"confidence,omitempty"`
	Evidence        string `json:"evidence,omitempty"`
	Source          string `json:"source,omitempty"`
	DedicatedVRAMMB uint64 `json:"dedicated_vram_mb,omitempty"`
	SharedMemMB     uint64 `json:"shared_mem_mb,omitempty"`
	DriverVersion   string `json:"driver_version,omitempty"`
	RenderNode      string `json:"render_node,omitempty"`
	BusInfo         string `json:"bus_info,omitempty"`
	Accessible      *bool  `json:"accessible,omitempty"`
	AccessNote      string `json:"access_note,omitempty"`
}

// RuntimeProbe reports whether a GPU acceleration runtime shared library could
// be loaded dynamically (without CGO) and its reported version when available.
type RuntimeProbe struct {
	Name      string `json:"name"`
	Library   string `json:"library"`
	Available bool   `json:"available"`
	Version   string `json:"version,omitempty"`
	Detail    string `json:"detail,omitempty"`
}

// HardwareData is the data payload of `one-more-ffmpeg hardware --json`.
type HardwareData struct {
	Schema            string         `json:"schema"`
	Experimental      bool           `json:"experimental,omitempty"`
	CollectedAt       string         `json:"collected_at"`
	Host              HardwareHost   `json:"host"`
	CPU               HardwareCPU    `json:"cpu"`
	Memory            HardwareMemory `json:"memory"`
	GPUs              []GPUAdapter   `json:"gpus"`
	Runtimes          []RuntimeProbe `json:"runtimes"`
	CandidateBackends []string       `json:"candidate_backends"`
	Warnings          []Warning      `json:"warnings"`
}

// Normalize replaces nil slices with empty slices so JSON output is stable.
func (h HardwareData) Normalize() HardwareData {
	if h.CPU.SIMD == nil {
		h.CPU.SIMD = []string{}
	}
	if h.GPUs == nil {
		h.GPUs = []GPUAdapter{}
	}
	if h.Runtimes == nil {
		h.Runtimes = []RuntimeProbe{}
	}
	if h.CandidateBackends == nil {
		h.CandidateBackends = []string{}
	}
	if h.Warnings == nil {
		h.Warnings = []Warning{}
	}
	return h
}

func (h HardwareData) MarshalJSON() ([]byte, error) {
	type alias HardwareData
	return json.Marshal(alias(h.Normalize()))
}
