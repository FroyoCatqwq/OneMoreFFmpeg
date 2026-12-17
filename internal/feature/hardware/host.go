package hardware

import (
	"context"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"

	"github.com/klauspost/cpuid/v2"
	"github.com/moby/sys/mountinfo"
	"github.com/shirou/gopsutil/v4/cpu"
	"github.com/shirou/gopsutil/v4/host"
	"github.com/shirou/gopsutil/v4/mem"

	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/core/model"
	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/infra/logging"
	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/infra/platform"
)

func collectHost(ctx context.Context, dataRoot string) model.HardwareHost {
	baseline := platform.RuntimeBaseline()
	h := model.HardwareHost{
		OS:           runtime.GOOS,
		Arch:         runtime.GOARCH,
		X64Level:     baseline.X64Level,
		GlibcVersion: baseline.GlibcVersion,
		WindowsBuild: baseline.WindowsBuild,
		MacOSVersion: baseline.MacOSVersion,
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
		logging.LogProbe(ctx, "hardware probe", "tool", "system", "phase", "hardware", "probe", "gopsutil.host.Info", "platform", h.Platform, "version", h.PlatformVersion, "kernel", h.KernelVersion)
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
			logging.LogProbe(ctx, "hardware probe", "tool", "system", "phase", "hardware", "probe", "mountinfo.GetMounts", "path", target, "fs", fsType, "noexec", noExec)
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
	logging.LogProbe(ctx, "hardware probe", "tool", "system", "phase", "hardware", "probe", "cpuid+gopsutil.cpu", "brand", info.Brand, "physical", info.PhysicalCores, "logical", info.LogicalCores, "simd_count", len(info.SIMD))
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
	res := model.HardwareMemory{
		TotalMB:     vm.Total / mib,
		AvailableMB: vm.Available / mib,
	}
	logging.LogProbe(ctx, "hardware probe", "tool", "system", "phase", "hardware", "probe", "gopsutil.mem.VirtualMemory", "total_mb", res.TotalMB, "available_mb", res.AvailableMB)
	return res
}
