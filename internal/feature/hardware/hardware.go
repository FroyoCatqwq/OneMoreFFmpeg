// Package hardware probes host CPU/SIMD, memory, GPU adapters (distinguishing
// discrete, integrated, and virtual adapters), and acceleration runtimes
// without CGO or mandatory external CLI tools.
package hardware

import (
	"context"
	"time"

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
	defaultSource := "platform"
	switch hostInfo.OS {
	case "windows":
		defaultSource = "dxgi"
	case "linux":
		defaultSource = "drm_sysfs"
	case "darwin":
		defaultSource = "system_profiler"
	}
	for i := range gpus {
		gpus[i].Index = i
		if gpus[i].Source == "" {
			gpus[i].Source = defaultSource
		}
		if gpus[i].Confidence == "" || gpus[i].Evidence == "" {
			_, conf, ev := ClassifyGPUKindWithEvidence(gpus[i].Vendor, gpus[i].Name, gpus[i].DedicatedVRAMMB, gpus[i].Kind == "virtual")
			if gpus[i].Confidence == "" {
				gpus[i].Confidence = conf
			}
			if gpus[i].Evidence == "" {
				gpus[i].Evidence = ev
			}
		}
	}

	warnings := make([]model.Warning, 0, len(plat.Warnings)+len(rt.Warnings))
	warnings = append(warnings, plat.Warnings...)
	warnings = append(warnings, rt.Warnings...)

	backends := deriveCandidateBackends(hostInfo.OS, gpus, rt.Runtimes)

	return model.HardwareData{
		Schema:            model.HardwareSchema,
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
