//go:build darwin

package hardware

import (
	"context"
	"os/exec"
	"strings"
	"time"

	"github.com/ebitengine/purego"
	"github.com/shirou/gopsutil/v4/mem"
	"golang.org/x/sys/unix"

	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/core/model"
	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/infra/logging"
)

func probePlatform(ctx context.Context, _ Options) platformProbeResult {
	var totalMB uint64
	if vm, err := mem.VirtualMemoryWithContext(ctx); err == nil && vm != nil {
		totalMB = vm.Total / (1024 * 1024)
	}

	probeCtx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()
	if out, err := exec.CommandContext(probeCtx, "system_profiler", "SPDisplaysDataType", "-json").Output(); err == nil && len(out) > 0 {
		gpus := ParseDarwinDisplaysJSON(out, totalMB)
		logging.LogProbe(ctx, "hardware probe", "tool", "system", "phase", "hardware", "probe", "system_profiler:SPDisplaysDataType", "adapters", len(gpus))
		if len(gpus) > 0 {
			return platformProbeResult{GPUs: gpus}
		}
	}

	// Fallback to Apple Silicon SoC CPU brand via sysctl when system_profiler
	// is unavailable or returns no display entries (e.g. headless CI/sandbox).
	if brand, err := unix.Sysctl("machdep.cpu.brand_string"); err == nil {
		brand = strings.TrimSpace(brand)
		if brand != "" && strings.Contains(strings.ToLower(brand), "apple") {
			logging.LogProbe(ctx, "hardware probe", "tool", "system", "phase", "hardware", "probe", "sysctl:machdep.cpu.brand_string", "brand", brand)
			return platformProbeResult{
				GPUs: []model.GPUAdapter{{
					Name:        brand + " GPU",
					Vendor:      "apple",
					Kind:        "integrated",
					Confidence:  "medium",
					Evidence:    "apple_silicon_sysctl_brand",
					Source:      "sysctl",
					SharedMemMB: totalMB,
				}},
			}
		}
	}
	return platformProbeResult{}
}

func probeRuntimes(ctx context.Context, _ Options) runtimeProbeResult {
	runtimes := []model.RuntimeProbe{
		probeDarwinVideoToolbox(ctx),
		probeDarwinVulkan(ctx),
	}
	return runtimeProbeResult{Runtimes: runtimes}
}

func probeDarwinVideoToolbox(ctx context.Context) model.RuntimeProbe {
	const fw = "/System/Library/Frameworks/VideoToolbox.framework/VideoToolbox"
	probe := model.RuntimeProbe{Name: "videotoolbox", Library: fw}
	lib, err := purego.Dlopen(fw, purego.RTLD_LAZY|purego.RTLD_LOCAL)
	if err != nil || lib == 0 {
		probe.Detail = "VideoToolbox.framework not available"
		logging.LogProbe(ctx, "hardware runtime probe", "tool", "system", "phase", "hardware", "probe", "dlopen:"+fw, "runtime", "videotoolbox", "available", false)
		return probe
	}
	_ = purego.Dlclose(lib)
	probe.Available = true
	probe.Detail = "Apple VideoToolbox framework loaded"
	logging.LogProbe(ctx, "hardware runtime probe", "tool", "system", "phase", "hardware", "probe", "dlopen:"+fw, "runtime", "videotoolbox", "available", true)
	return probe
}

func probeDarwinVulkan(ctx context.Context) model.RuntimeProbe {
	probe := model.RuntimeProbe{Name: "vulkan", Library: "libvulkan.1.dylib"}
	for _, candidate := range []string{
		"libvulkan.1.dylib",
		"/usr/local/lib/libvulkan.1.dylib",
		"/opt/homebrew/lib/libvulkan.1.dylib",
		"libMoltenVK.dylib",
		"/opt/homebrew/lib/libMoltenVK.dylib",
	} {
		lib, err := purego.Dlopen(candidate, purego.RTLD_LAZY|purego.RTLD_LOCAL)
		if err == nil && lib != 0 {
			_ = purego.Dlclose(lib)
			probe.Library = candidate
			probe.Available = true
			probe.Detail = "Vulkan/MoltenVK dynamic library loaded"
			logging.LogProbe(ctx, "hardware runtime probe", "tool", "system", "phase", "hardware", "probe", "dlopen:"+candidate, "runtime", "vulkan", "available", true)
			return probe
		}
	}
	probe.Detail = "Vulkan/MoltenVK library not found"
	logging.LogProbe(ctx, "hardware runtime probe", "tool", "system", "phase", "hardware", "probe", "dlopen:libvulkan.1.dylib", "runtime", "vulkan", "available", false)
	return probe
}
