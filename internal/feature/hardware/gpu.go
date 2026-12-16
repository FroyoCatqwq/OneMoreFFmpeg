package hardware

import (
	"slices"
	"strings"

	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/core/model"
)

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

// isVirtualVendorID identifies PCI vendor IDs belonging to hypervisor or
// software virtual display devices (QEMU/KVM VirtIO, Red Hat QXL, Bochs VGA,
// VMware, VirtualBox, Cirrus, Microsoft Basic Render).
func isVirtualVendorID(vendorID uint32) bool {
	switch vendorID {
	case 0x1AF4, // Red Hat / VirtIO (QEMU virtio-gpu)
		0x1B36, // Red Hat / QEMU (QXL / PCIe)
		0x1234, // Bochs / QEMU standard VGA
		0x15AD, // VMware SVGA
		0x80EE, // VirtualBox / InnoTek
		0x1013, // Cirrus Logic (QEMU emulated)
		0x1414: // Microsoft Basic Render / Hyper-V
		return true
	default:
		return false
	}
}

func isVirtualGPUName(lower string) bool {
	for _, marker := range []string{
		"basic render", "llvmpipe", "lavapipe", "swiftshader", "softpipe",
		"vmware", "virtualbox", "vbox", "hyper-v", "qxl", "virtio", "bochs",
		"cirrus", "qemu", "parsec virtual", "remote display", "iddcx",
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
				accessible = new(true)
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
