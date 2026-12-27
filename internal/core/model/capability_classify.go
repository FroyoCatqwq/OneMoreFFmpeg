package model

import (
	"fmt"
	"strings"
)

// CapabilityHardwareClass classifies the static hardware-acceleration nature
// of an FFmpeg capability item (distinct from runtime preflight ProbeState).
type CapabilityHardwareClass string

const (
	// HardwareClassHardware indicates a GPU/VPU/accelerator-backed capability
	// (e.g. h264_nvenc, scale_cuda, vaapi, hardware pixel format).
	HardwareClassHardware CapabilityHardwareClass = "hardware"
	// HardwareClassSoftware indicates a CPU/software capability (e.g. libx264,
	// aac, scale, yuv420p).
	HardwareClassSoftware CapabilityHardwareClass = "software"
	// HardwareClassNone indicates a capability category where hardware vs
	// software acceleration does not apply (e.g. formats, protocols, bsfs,
	// sample_formats, channel_layouts, buildconf).
	HardwareClassNone CapabilityHardwareClass = "none"
)

// BoolPtr converts a CapabilityHardwareClass to a tri-state *bool where
// hardware -> true, software -> false, and none/empty -> nil (JSON/CBOR null).
func (c CapabilityHardwareClass) BoolPtr() *bool {
	switch c {
	case HardwareClassHardware:
		v := true
		return &v
	case HardwareClassSoftware:
		v := false
		return &v
	default:
		return nil
	}
}

// Validate checks that c is one of the canonical CapabilityHardwareClass values.
func (c CapabilityHardwareClass) Validate() error {
	switch c {
	case HardwareClassHardware, HardwareClassSoftware, HardwareClassNone:
		return nil
	default:
		return fmt.Errorf("invalid capability hardware class %q", c)
	}
}

var hardwareNameTokens = []string{
	"_nvenc",
	"_nvdec",
	"_cuvid",
	"_cuda",
	"_qsv",
	"_amf",
	"_vaapi",
	"_videotoolbox",
	"_vtb",
	"_vulkan",
	"_opencl",
	"_d3d11va",
	"_d3d12va",
	"_dxva2",
	"_vdpau",
	"_mediacodec",
	"_v4l2m2m",
	"_rkmpp",
	"_omx",
}

// ClassifyCapabilityHardware is the single source of truth for classifying an
// FFmpeg capability item into hardware, software, or none across CLI filters,
// MCP tools, and Data Contract v2 projections.
func ClassifyCapabilityHardware(kind, name, flags string) CapabilityHardwareClass {
	canonical := normalizeClassifyKind(kind)
	if canonical == "hwaccels" {
		return HardwareClassHardware
	}
	lowerName := strings.ToLower(strings.TrimSpace(name))
	if isHardwareCapabilityName(canonical, lowerName) || isHardwareCapabilityFlags(canonical, flags) {
		return HardwareClassHardware
	}
	switch canonical {
	case "encoders", "decoders", "filters", "pixel_formats":
		return HardwareClassSoftware
	default:
		return HardwareClassNone
	}
}

// IsCapabilityHardware reports whether the given FFmpeg capability entry is
// classified as hardware-accelerated.
func IsCapabilityHardware(kind, name, flags string) bool {
	return ClassifyCapabilityHardware(kind, name, flags) == HardwareClassHardware
}

// IsUsableStatus reports whether a detect/validate installation status
// represents a usable FFmpeg installation (healthy or degraded).
func IsUsableStatus(status string) bool {
	switch strings.ToLower(strings.TrimSpace(status)) {
	case "", "unusable", "unknown":
		return false
	default:
		return true
	}
}

func normalizeClassifyKind(raw string) string {
	if canonical, ok := ResolveCapabilityKind(raw); ok {
		return canonical
	}
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "encoder":
		return "encoders"
	case "decoder":
		return "decoders"
	case "filter":
		return "filters"
	case "hwaccel":
		return "hwaccels"
	case "pixel_format", "pix_fmt", "pix-fmt":
		return "pixel_formats"
	default:
		return strings.ToLower(strings.TrimSpace(raw))
	}
}

func isHardwareCapabilityName(canonical, lowerName string) bool {
	if lowerName == "" {
		return false
	}
	for _, tok := range hardwareNameTokens {
		if strings.Contains(lowerName, tok) {
			return true
		}
	}
	if (canonical == "encoders" || canonical == "decoders") && strings.HasSuffix(lowerName, "_mf") {
		return true
	}
	if canonical == "filters" {
		switch lowerName {
		case "hwupload", "hwdownload", "hwmap":
			return true
		}
		if strings.HasPrefix(lowerName, "hwupload_") ||
			strings.HasPrefix(lowerName, "hwdownload_") ||
			strings.HasPrefix(lowerName, "hwmap_") {
			return true
		}
	}
	return false
}

func isHardwareCapabilityFlags(canonical, flags string) bool {
	trimmed := strings.TrimSpace(flags)
	if trimmed == "" {
		return false
	}
	if strings.Contains(strings.ToLower(trimmed), "hardware accelerated") {
		return true
	}
	// Support raw 5-char FFmpeg pixel format flags (e.g. "..H..", "IOH..").
	if canonical == "pixel_formats" && len(trimmed) == 5 && trimmed[2] == 'H' {
		for i := range len(trimmed) {
			switch trimmed[i] {
			case 'I', 'O', 'H', 'P', 'B', '.':
			default:
				return false
			}
		}
		return true
	}
	return false
}
