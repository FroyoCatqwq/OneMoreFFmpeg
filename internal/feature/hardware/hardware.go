// Package hardware probes host CPU/SIMD, memory, GPU adapters (distinguishing
// discrete, integrated, and virtual adapters), and acceleration runtimes
// without CGO or mandatory external CLI tools.
package hardware

import (
	"context"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"time"

	"github.com/klauspost/cpuid/v2"
	"github.com/moby/sys/mountinfo"
	"github.com/shirou/gopsutil/v4/cpu"
	"github.com/shirou/gopsutil/v4/host"
	"github.com/shirou/gopsutil/v4/mem"

	apperrors "github.com/FroyoCatqwq/OneMoreFFmpeg/internal/core/errors"
	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/core/model"
)

// Options configures a hardware probe run.
type Options struct {
	IncludeVirtual   bool
	SkipRuntimeProbe bool
	DataRoot         string
	Now              func() time.Time
}

type platformProbeResult struct {
	GPUs          []model.GPUAdapter
	WSL           bool
	Container     bool
	KernelVersion string
	Warnings      []model.Warning
}

type nvmlDeviceInfo struct {
	Name          string
	VRAMMB        uint64
	DriverVersion string
}

type runtimeProbeResult struct {
	Runtimes    []model.RuntimeProbe
	NVMLDriver  string
	NVMLDevices []nvmlDeviceInfo
	Warnings    []model.Warning
}

// Collect probes CPU/SIMD, host OS/memory/mount, GPU adapters, and optional
// acceleration runtimes, returning a normalized HardwareData payload.
func Collect(ctx context.Context, opts Options) (model.HardwareData, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	if err := ctx.Err(); err != nil {
		return model.HardwareData{}, apperrors.ContextError(err, apperrors.E1006, apperrors.E9004, "hardware probe timed out", "context canceled")
	}

	nowFn := opts.Now
	if nowFn == nil {
		nowFn = time.Now
	}

	hostInfo := collectHost(ctx, opts.DataRoot)
	cpuInfo := collectCPU(ctx)
	memInfo := collectMemory(ctx)

	plat := probePlatform(ctx, opts)
	if plat.WSL {
		hostInfo.WSL = true
	}
	if plat.Container {
		hostInfo.Container = true
	}
	if hostInfo.KernelVersion == "" && plat.KernelVersion != "" {
		hostInfo.KernelVersion = plat.KernelVersion
	}

	var rt runtimeProbeResult
	if !opts.SkipRuntimeProbe {
		rt = probeRuntimes(ctx, opts)
	}

	gpus := mergeGPUsWithNVML(plat.GPUs, rt.NVMLDriver, rt.NVMLDevices, hostInfo.WSL)
	gpus = deduplicateIntegratedGPUs(gpus)
	if !opts.IncludeVirtual {
		gpus = filterVirtualGPUs(gpus)
	}
	for i := range gpus {
		gpus[i].Index = i
	}

	warnings := make([]model.Warning, 0, len(plat.Warnings)+len(rt.Warnings))
	warnings = append(warnings, plat.Warnings...)
	warnings = append(warnings, rt.Warnings...)

	backends := deriveCandidateBackends(hostInfo.OS, gpus, rt.Runtimes)

	return model.HardwareData{
		Schema:            model.HardwareSchema,
		Experimental:      true,
		CollectedAt:       nowFn().UTC().Format(time.RFC3339),
		Host:              hostInfo,
		CPU:               cpuInfo,
		Memory:            memInfo,
		GPUs:              gpus,
		Runtimes:          rt.Runtimes,
		CandidateBackends: backends,
		Warnings:          warnings,
	}.Normalize(), nil
}

func collectHost(ctx context.Context, dataRoot string) model.HardwareHost {
	h := model.HardwareHost{
		OS:   runtime.GOOS,
		Arch: runtime.GOARCH,
	}
	if info, err := host.InfoWithContext(ctx); err == nil && info != nil {
		h.Platform = strings.TrimSpace(info.Platform)
		h.PlatformVersion = strings.TrimSpace(info.PlatformVersion)
		h.KernelVersion = strings.TrimSpace(info.KernelVersion)
		lowerKernel := strings.ToLower(h.KernelVersion)
		if strings.Contains(lowerKernel, "microsoft") || strings.Contains(lowerKernel, "wsl") {
			h.WSL = true
		}
		if info.VirtualizationRole == "guest" {
			switch strings.ToLower(info.VirtualizationSystem) {
			case "docker", "lxc", "podman", "containerd", "kubepods":
				h.Container = true
			}
		}
	}
	if runtime.GOOS == "linux" {
		if _, err := os.Stat("/.dockerenv"); err == nil {
			h.Container = true
		}
		if _, err := os.Stat("/run/.containerenv"); err == nil {
			h.Container = true
		}
	}
	target := strings.TrimSpace(dataRoot)
	if target == "" {
		if wd, err := os.Getwd(); err == nil {
			target = wd
		}
	}
	if target != "" {
		if fsType, noExec := inspectMount(target); fsType != "" || noExec {
			h.MountFS = fsType
			h.MountNoExec = noExec
		}
	}
	return h
}

func inspectMount(path string) (fsType string, noExec bool) {
	mounts, err := mountinfo.GetMounts(nil)
	if err != nil || len(mounts) == 0 {
		return "", false
	}
	absPath, err := filepath.Abs(path)
	if err != nil {
		return "", false
	}
	clean := filepath.Clean(absPath)
	var best *mountinfo.Info
	for _, m := range mounts {
		mp := filepath.Clean(m.Mountpoint)
		if clean == mp || strings.HasPrefix(clean, mp+string(filepath.Separator)) || mp == string(filepath.Separator) {
			if best == nil || len(mp) > len(best.Mountpoint) {
				best = m
			}
		}
	}
	if best == nil {
		return "", false
	}
	return best.FSType, slices.Contains(strings.Split(best.Options, ","), "noexec")
}

func collectCPU(ctx context.Context) model.HardwareCPU {
	info := model.HardwareCPU{
		Vendor:        strings.TrimSpace(cpuid.CPU.VendorString),
		Brand:         strings.TrimSpace(cpuid.CPU.BrandName),
		PhysicalCores: cpuid.CPU.PhysicalCores,
		LogicalCores:  cpuid.CPU.LogicalCores,
		Hybrid:        cpuid.CPU.Has(cpuid.HYBRID_CPU),
		SIMD:          collectSIMDFeatures(),
	}
	if cpuid.CPU.Cache.L2 > 0 {
		info.CacheL2KB = cpuid.CPU.Cache.L2 / 1024
	}
	if cpuid.CPU.Cache.L3 > 0 {
		info.CacheL3KB = cpuid.CPU.Cache.L3 / 1024
	}
	if info.LogicalCores <= 0 {
		if n, err := cpu.CountsWithContext(ctx, true); err == nil && n > 0 {
			info.LogicalCores = n
		} else {
			info.LogicalCores = runtime.NumCPU()
		}
	}
	if info.PhysicalCores <= 0 {
		if n, err := cpu.CountsWithContext(ctx, false); err == nil && n > 0 {
			info.PhysicalCores = n
		} else {
			info.PhysicalCores = info.LogicalCores
		}
	}
	return info
}

func collectSIMDFeatures() []string {
	type featSpec struct {
		id   cpuid.FeatureID
		name string
	}
	specs := []featSpec{
		{cpuid.SSE42, "SSE4.2"},
		{cpuid.AVX, "AVX"},
		{cpuid.AVX2, "AVX2"},
		{cpuid.FMA3, "FMA3"},
		{cpuid.AVX512F, "AVX-512F"},
		{cpuid.AVX512VL, "AVX-512VL"},
		{cpuid.AVX512BW, "AVX-512BW"},
		{cpuid.AESNI, "AES-NI"},
		{cpuid.SHA, "SHA"},
		{cpuid.VPCLMULQDQ, "VPCLMULQDQ"},
		{cpuid.ASIMD, "NEON"},
	}
	out := make([]string, 0, len(specs))
	for _, spec := range specs {
		if cpuid.CPU.Has(spec.id) {
			out = append(out, spec.name)
		}
	}
	return out
}

func collectMemory(ctx context.Context) model.HardwareMemory {
	vm, err := mem.VirtualMemoryWithContext(ctx)
	if err != nil || vm == nil {
		return model.HardwareMemory{}
	}
	const mib = 1024 * 1024
	return model.HardwareMemory{
		TotalMB:     vm.Total / mib,
		AvailableMB: vm.Available / mib,
	}
}

// ClassifyVendor maps PCI vendor IDs or adapter names to canonical vendor tags.
func ClassifyVendor(vendorID uint32, name string) string {
	switch vendorID {
	case 0x10DE:
		return "nvidia"
	case 0x8086:
		return "intel"
	case 0x1002, 0x1022:
		return "amd"
	case 0x1414:
		return "microsoft"
	}
	lower := strings.ToLower(name)
	switch {
	case strings.Contains(lower, "nvidia") || strings.Contains(lower, "geforce") || strings.Contains(lower, "quadro") || strings.Contains(lower, "tesla") || strings.Contains(lower, "rtx") || strings.Contains(lower, "gtx"):
		return "nvidia"
	case strings.Contains(lower, "intel"):
		return "intel"
	case strings.Contains(lower, "amd") || strings.Contains(lower, "radeon") || strings.Contains(lower, "advanced micro devices"):
		return "amd"
	case strings.Contains(lower, "microsoft") || strings.Contains(lower, "basic render"):
		return "microsoft"
	default:
		return "other"
	}
}

// ClassifyGPUKind distinguishes discrete, integrated, and virtual adapters.
func ClassifyGPUKind(vendor, name string, dedicatedVRAMMB uint64, softwareFlag bool) string {
	lower := strings.ToLower(name)
	if softwareFlag || vendor == "microsoft" || isVirtualGPUName(lower) {
		return "virtual"
	}
	switch vendor {
	case "nvidia":
		return "discrete"
	case "intel":
		if strings.Contains(lower, "arc") || dedicatedVRAMMB >= 2048 {
			return "discrete"
		}
		return "integrated"
	case "amd":
		if isAMDIntegratedName(lower) {
			return "integrated"
		}
		if dedicatedVRAMMB >= 2048 {
			return "discrete"
		}
		if dedicatedVRAMMB > 0 {
			return "integrated"
		}
		return "unknown"
	default:
		if dedicatedVRAMMB >= 2048 {
			return "discrete"
		}
		return "unknown"
	}
}

func isVirtualGPUName(lower string) bool {
	for _, marker := range []string{
		"basic render", "llvmpipe", "swiftshader", "softpipe",
		"vmware", "virtualbox", "vbox", "hyper-v", "qxl", "virtio", "bochs",
		"cirrus", "parsec virtual", "remote display", "iddcx",
	} {
		if strings.Contains(lower, marker) {
			return true
		}
	}
	return false
}

func isAMDIntegratedName(lower string) bool {
	for _, marker := range []string{
		"radeon(tm) graphics", "radeon graphics", "610m", "660m", "680m", "740m", "760m", "780m", "880m", "890m",
		"vega 3", "vega 6", "vega 7", "vega 8", "vega 10", "vega 11", "apu",
	} {
		if strings.Contains(lower, marker) {
			return true
		}
	}
	return false
}

func mergeGPUsWithNVML(gpus []model.GPUAdapter, nvmlDriver string, nvmlDevices []nvmlDeviceInfo, isWSL bool) []model.GPUAdapter {
	out := slices.Clone(gpus)
	if nvmlDriver != "" {
		for i := range out {
			if out[i].Vendor == "nvidia" && out[i].DriverVersion == "" {
				out[i].DriverVersion = nvmlDriver
			}
		}
	}
	if len(nvmlDevices) == 0 {
		return out
	}

	hasNVIDIA := false
	for i := range out {
		if out[i].Vendor == "nvidia" {
			hasNVIDIA = true
			if out[i].DedicatedVRAMMB == 0 && len(nvmlDevices) > 0 && nvmlDevices[0].VRAMMB > 0 {
				out[i].DedicatedVRAMMB = nvmlDevices[0].VRAMMB
			}
		}
	}
	if !hasNVIDIA {
		// Common on WSL2 GPU-PV (/dev/dxg) where /sys/class/drm has no PCI card
		// entries, yet NVML exposes the host NVIDIA GPU directly.
		for _, dev := range nvmlDevices {
			node := ""
			var accessible *bool
			if isWSL {
				node = "/dev/dxg"
				ok := true
				accessible = &ok
			}
			out = append(out, model.GPUAdapter{
				Name:            dev.Name,
				Vendor:          "nvidia",
				Kind:            "discrete",
				DedicatedVRAMMB: dev.VRAMMB,
				DriverVersion:   dev.DriverVersion,
				RenderNode:      node,
				Accessible:      accessible,
			})
		}
	}
	return out
}

func filterVirtualGPUs(gpus []model.GPUAdapter) []model.GPUAdapter {
	out := make([]model.GPUAdapter, 0, len(gpus))
	for _, g := range gpus {
		if g.Kind == "virtual" {
			continue
		}
		out = append(out, g)
	}
	return out
}

// deduplicateIntegratedGPUs collapses duplicate integrated-GPU entries emitted
// by Windows IDDCX indirect display drivers (e.g. GameViewer / remote display
// mirroring an iGPU under a second LUID), while preserving multiple discrete GPUs.
func deduplicateIntegratedGPUs(gpus []model.GPUAdapter) []model.GPUAdapter {
	out := make([]model.GPUAdapter, 0, len(gpus))
	seenIntegrated := make(map[string]struct{}, len(gpus))
	for _, g := range gpus {
		if g.Kind == "integrated" {
			key := strings.ToLower(g.Vendor + "|" + g.VendorID + "|" + g.DeviceID + "|" + g.Name)
			if _, dup := seenIntegrated[key]; dup {
				continue
			}
			seenIntegrated[key] = struct{}{}
		}
		out = append(out, g)
	}
	return out
}

func deriveCandidateBackends(goos string, gpus []model.GPUAdapter, runtimes []model.RuntimeProbe) []string {
	var out []string
	add := func(name string) {
		if !slices.Contains(out, name) {
			out = append(out, name)
		}
	}
	rtAvail := make(map[string]bool, len(runtimes))
	for _, r := range runtimes {
		if r.Available {
			rtAvail[r.Name] = true
		}
	}

	hasRealGPU := false
	hasNVIDIA := false
	for _, g := range gpus {
		if g.Kind == "virtual" {
			continue
		}
		hasRealGPU = true
		switch g.Vendor {
		case "nvidia":
			hasNVIDIA = true
			add("cuda")
			add("nvenc")
			if goos == "windows" {
				add("d3d11va")
			}
		case "intel":
			add("qsv")
			switch goos {
			case "windows":
				add("d3d11va")
			case "linux":
				add("vaapi")
			}
		case "amd":
			switch goos {
			case "windows":
				add("amf")
				add("d3d11va")
				add("dxva2")
			case "linux":
				add("vaapi")
			}
		}
	}

	if rtAvail["cuda"] && hasNVIDIA {
		add("cuda")
	}
	if rtAvail["vaapi"] && goos == "linux" && hasRealGPU {
		add("vaapi")
	}
	if rtAvail["vulkan"] && hasRealGPU {
		add("vulkan")
	}
	return out
}
