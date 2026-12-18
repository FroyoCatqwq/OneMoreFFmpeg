package cli

import (
	"context"
	"fmt"
	"strings"

	urfave "github.com/urfave/cli/v3"

	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/app"
	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/core/model"
	apphw "github.com/FroyoCatqwq/OneMoreFFmpeg/internal/feature/hardware"
	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/infra/paths"
)

func hardwareCommand() *urfave.Command {
	return &urfave.Command{
		Name:  "hardware",
		Usage: "probe host CPU/SIMD, memory, GPUs (discrete vs integrated), and acceleration runtimes",
		Flags: []urfave.Flag{
			&urfave.BoolFlag{Name: "include-virtual", Usage: "include virtual/software renderers (e.g. Microsoft Basic Render Driver, llvmpipe)"},
			&urfave.BoolFlag{Name: "no-runtime-probe", Usage: "skip dynamic NVML/CUDA/VAAPI/Vulkan shared-library probes"},
		},
		Action: func(ctx context.Context, cmd *urfave.Command) error {
			if err := rejectExtraArgs(cmd); err != nil {
				return err
			}
			dataRoot, _ := paths.DataRoot()
			data, err := app.DefaultQueryService().Hardware(ctx, apphw.Options{
				IncludeVirtual:   cmd.Bool("include-virtual"),
				SkipRuntimeProbe: cmd.Bool("no-runtime-probe"),
				DataRoot:         dataRoot,
			})
			if err != nil {
				return err
			}
			return writeResult(cmd, "hardware", data, formatHardwareHuman(data))
		},
	}
}

func formatHardwareHuman(data model.HardwareData) string {
	var b strings.Builder
	prefix := ""
	if data.Experimental {
		prefix = "[experimental] "
	}
	fmt.Fprintf(&b, "%shardware profile (%s/%s)\n", prefix, data.Host.OS, data.Host.Arch)

	hostParts := []string{}
	if data.Host.Platform != "" {
		p := data.Host.Platform
		if data.Host.PlatformVersion != "" && !strings.Contains(p, data.Host.PlatformVersion) {
			p += " " + data.Host.PlatformVersion
		}
		hostParts = append(hostParts, p)
	}
	if data.Host.KernelVersion != "" {
		hostParts = append(hostParts, "kernel="+data.Host.KernelVersion)
	}
	if data.Host.X64Level > 0 {
		hostParts = append(hostParts, fmt.Sprintf("isa=x86-64-v%d", data.Host.X64Level))
	}
	if data.Host.GlibcVersion != "" {
		hostParts = append(hostParts, "glibc="+data.Host.GlibcVersion)
	}
	if data.Host.WindowsBuild > 0 {
		hostParts = append(hostParts, fmt.Sprintf("build=%d", data.Host.WindowsBuild))
	}
	if data.Host.MacOSVersion != "" && !strings.Contains(data.Host.PlatformVersion, data.Host.MacOSVersion) {
		hostParts = append(hostParts, "macos="+data.Host.MacOSVersion)
	}
	if data.Host.WSL {
		hostParts = append(hostParts, "wsl=true")
	}
	if data.Host.Container {
		hostParts = append(hostParts, "container=true")
	}
	if data.Host.MountFS != "" {
		mount := "mount=" + data.Host.MountFS
		if data.Host.MountNoExec {
			mount += "(noexec)"
		}
		hostParts = append(hostParts, mount)
	}
	if len(hostParts) > 0 {
		fmt.Fprintf(&b, "  host:     %s\n", strings.Join(hostParts, " · "))
	}

	cpuBrand := emptyAs(data.CPU.Brand, data.CPU.Vendor)
	fmt.Fprintf(&b, "  cpu:      %s (%d physical / %d logical cores)\n",
		emptyAs(cpuBrand, "unknown"), data.CPU.PhysicalCores, data.CPU.LogicalCores)
	if len(data.CPU.SIMD) > 0 {
		fmt.Fprintf(&b, "  simd:     %s\n", strings.Join(data.CPU.SIMD, ", "))
	}
	if data.Memory.TotalMB > 0 {
		fmt.Fprintf(&b, "  memory:   %d MiB total / %d MiB available\n", data.Memory.TotalMB, data.Memory.AvailableMB)
	}

	if len(data.GPUs) == 0 {
		b.WriteString("  gpus:     none detected\n")
	} else {
		fmt.Fprintf(&b, "  gpus (%d):\n", len(data.GPUs))
		for _, gpu := range data.GPUs {
			var extras []string
			if gpu.DedicatedVRAMMB > 0 {
				extras = append(extras, fmt.Sprintf("vram=%dMiB", gpu.DedicatedVRAMMB))
			}
			if gpu.SharedMemMB > 0 {
				extras = append(extras, fmt.Sprintf("shared=%dMiB", gpu.SharedMemMB))
			}
			if gpu.DriverVersion != "" {
				extras = append(extras, "driver="+gpu.DriverVersion)
			}
			if gpu.RenderNode != "" {
				node := gpu.RenderNode
				if gpu.Accessible != nil && !*gpu.Accessible {
					node += " (no-rw)"
				}
				extras = append(extras, "node="+node)
			}
			line := fmt.Sprintf("    [%d] %s [%s/%s]", gpu.Index, gpu.Name, gpu.Vendor, gpu.Kind)
			if len(extras) > 0 {
				line += "  " + strings.Join(extras, " ")
			}
			b.WriteString(line + "\n")
			if gpu.AccessNote != "" {
				fmt.Fprintf(&b, "        note: %s\n", gpu.AccessNote)
			}
		}
	}

	if len(data.Runtimes) > 0 {
		rtParts := make([]string, 0, len(data.Runtimes))
		for _, rt := range data.Runtimes {
			status := "missing"
			if rt.Available {
				status = "ok"
				if rt.Version != "" {
					status = rt.Version
				}
			}
			rtParts = append(rtParts, fmt.Sprintf("%s=%s", rt.Name, status))
		}
		fmt.Fprintf(&b, "  runtimes: %s\n", strings.Join(rtParts, ", "))
	}

	if len(data.CandidateBackends) > 0 {
		fmt.Fprintf(&b, "  backends: %s\n", strings.Join(data.CandidateBackends, ", "))
	} else {
		b.WriteString("  backends: none (CPU software fallback)\n")
	}

	for _, w := range data.Warnings {
		fmt.Fprintf(&b, "warning: %s: %s\n", w.Code, w.Message)
	}
	return b.String()
}
