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
	case strings.Contains(lower, "apple"):
		return "apple"
	case strings.Contains(lower, "microsoft") || strings.Contains(lower, "basic render") || strings.Contains(lower, "basic display"):
		return "microsoft"
	default:
		return "other"
	}
}

// ClassifyGPUKind distinguishes discrete, integrated, virtual, and unknown adapters.
func ClassifyGPUKind(vendor, name string, dedicatedVRAMMB uint64, softwareFlag bool) string {
	kind, _, _ := ClassifyGPUKindWithEvidence(vendor, name, dedicatedVRAMMB, softwareFlag)
	return kind
}

// ClassifyGPUKindWithEvidence returns the GPU adapter classification together
// with a confidence level ("high" | "medium" | "low") and the primary evidence
// tag used to make the determination.
func ClassifyGPUKindWithEvidence(vendor, name string, dedicatedVRAMMB uint64, softwareFlag bool) (kind, confidence, evidence string) {
	lower := strings.ToLower(name)
	if softwareFlag {
		return "virtual", "high", "software_or_virtual_pci_flag"
	}
	if vendor == "microsoft" {
		return "virtual", "high", "microsoft_software_vendor"
	}
	if isVirtualGPUName(lower) {
		return "virtual", "high", "virtual_adapter_name"
	}
	switch vendor {
	case "nvidia":
		if dedicatedVRAMMB > 0 {
			return "discrete", "high", "nvidia_vendor_and_vram"
		}
		return "discrete", "medium", "nvidia_vendor_default"
	case "apple":
		return "integrated", "high", "apple_silicon_unified_memory"
	case "intel":
		if strings.Contains(lower, "arc") {
			return "discrete", "high", "intel_arc_name"
		}
		if dedicatedVRAMMB >= 2048 {
			return "discrete", "medium", "vram_threshold_2gib"
		}
		return "integrated", "medium", "intel_integrated_default"
	case "amd":
		if isAMDIntegratedName(lower) {
			return "integrated", "high", "amd_apu_name"
		}
		if dedicatedVRAMMB >= 2048 {
			return "discrete", "medium", "vram_threshold_2gib"
		}
		if dedicatedVRAMMB > 0 {
			return "integrated", "medium", "amd_low_vram_heuristic"
		}
		return "unknown", "low", "insufficient_amd_metadata"
	default:
		if dedicatedVRAMMB >= 2048 {
			return "discrete", "low", "unknown_vendor_vram_heuristic"
		}
		return "unknown", "low", "insufficient_adapter_metadata"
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
		"basic render", "basic display", "llvmpipe", "lavapipe", "swiftshader", "softpipe",
		"vmware", "virtualbox", "vbox", "hyper-v", "qxl", "virtio", "bochs",
		"cirrus", "qemu", "parsec virtual", "remote display", "virtual display",
		"iddcx", "gameviewer", "spacedesk", "todesk", "sunlogin", "rustdesk",
		"oray", "sunshine", "dummy", "evdi", "vkms", "simple-framebuffer", "simpledrm",
	} {
		if strings.Contains(lower, marker) {
			return true
		}
	}
	return false
}

func isAMDIntegratedName(lower string) bool {
	for _, marker := range []string{
		"radeon(tm) graphics", "radeon graphics",
		"610m", "660m", "680m", "740m", "760m", "780m",
		"840m", "860m", "880m", "890m", "8040s", "8050s", "8060s",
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
			if out[i].Vendor == "nvidia" && out[i].Kind != "virtual" && out[i].DriverVersion == "" {
				out[i].DriverVersion = nvmlDriver
			}
		}
	}
	if len(nvmlDevices) == 0 {
		return out
	}

	hasNVIDIA := false
	for i := range out {
		if out[i].Vendor == "nvidia" && out[i].Kind != "virtual" {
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
				Confidence:      "high",
				Evidence:        "nvml_runtime_device",
				Source:          "nvml",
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

// deduplicateGPUs collapses duplicate GPU entries that refer to the same
// physical hardware bus address (PCI BDF or DXGI LUID) or duplicate integrated
// adapters mirrored by indirect display drivers, while preserving genuinely
// distinct multi-GPU discrete adapters (different PCI slots / render LUIDs).
func deduplicateGPUs(gpus []model.GPUAdapter) []model.GPUAdapter {
	out := make([]model.GPUAdapter, 0, len(gpus))
	byBus := make(map[string]int, len(gpus))
	seenIntegrated := make(map[string]struct{}, len(gpus))

	for _, g := range gpus {
		if busKey := canonicalBusDedupKey(g.BusInfo); busKey != "" {
			if prevIdx, dup := byBus[busKey]; dup {
				if gpuAdapterRank(g) > gpuAdapterRank(out[prevIdx]) {
					out[prevIdx] = g
				}
				continue
			}
			byBus[busKey] = len(out)
		}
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

// deduplicateIntegratedGPUs is retained for existing unit tests and delegates
// to deduplicateGPUs.
func deduplicateIntegratedGPUs(gpus []model.GPUAdapter) []model.GPUAdapter {
	return deduplicateGPUs(gpus)
}

func canonicalBusDedupKey(busInfo string) string {
	lower := strings.ToLower(strings.TrimSpace(busInfo))
	if lower == "" {
		return ""
	}
	if strings.HasPrefix(lower, "pci:") || strings.HasPrefix(lower, "luid:") {
		return lower
	}
	// Linux PCI slot format: DDDD:BB:DD.F (e.g. 0000:01:00.0)
	if isPCIBDF(lower) {
		return "pci:" + lower
	}
	return ""
}

func isPCIBDF(s string) bool {
	// Expect at least two colons and a dot in the final segment (e.g. 0000:01:00.0).
	parts := strings.Split(s, ":")
	if len(parts) != 3 {
		return false
	}
	devFn := strings.Split(parts[2], ".")
	if len(devFn) != 2 {
		return false
	}
	for _, seg := range []string{parts[0], parts[1], devFn[0], devFn[1]} {
		if len(seg) == 0 {
			return false
		}
		for i := 0; i < len(seg); i++ {
			c := seg[i]
			if (c < '0' || c > '9') && (c < 'a' || c > 'f') {
				return false
			}
		}
	}
	return true
}

func gpuAdapterRank(g model.GPUAdapter) int {
	score := 0
	if g.Kind != "virtual" && g.Kind != "unknown" {
		score += 10
	}
	if g.DedicatedVRAMMB > 0 {
		score += 4
	}
	if g.DriverVersion != "" {
		score += 2
	}
	if g.RenderNode != "" {
		score += 2
	}
	return score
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
		case "apple":
			if goos == "darwin" {
				add("videotoolbox")
			}
		}
	}

	if rtAvail["videotoolbox"] && goos == "darwin" {
		add("videotoolbox")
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
