package preflight

import (
	"strings"

	apperrors "github.com/FroyoCatqwq/OneMoreFFmpeg/internal/core/errors"
	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/core/model"
)

const (
	ReasonNoDevice                   = "no_device"
	ReasonPermissionDenied           = "permission_denied"
	ReasonDriverVersionUnsupported   = "driver_version_unsupported"
	ReasonMissingRuntime             = "missing_runtime"
	ReasonHardwareFeatureUnsupported = "hardware_feature_unsupported"
	ReasonPixelFormatMismatch        = "pixel_format_mismatch"
	ReasonFilterInitFailed           = "filter_init_failed"
	ReasonFormatIncompatible         = "format_incompatible"
	ReasonInputDecodeFailed          = "input_decode_failed"
	ReasonDecoderBitdepthUnsupported = "decoder_bitdepth_unsupported"
	ReasonTimeout                    = "timeout"
	ReasonUnknownError               = "unknown_error"
)

// ClassifyFailure maps a failed short-chain FFmpeg run (stderr, error, backend,
// kind) together with host hardware probe evidence into a structured
// failure_reason and concise user-actionable hint.
func ClassifyFailure(kind, name, backend, stderr string, runErr error, hw *model.HardwareData) (reason, hint string) {
	if runErr != nil {
		if typed, ok := apperrors.As(runErr); ok && typed.Code == apperrors.E1006 {
			return ReasonTimeout, "Probe exceeded timeout; retry with a larger --probe-timeout or verify GPU driver responsiveness."
		}
		if strings.Contains(strings.ToLower(runErr.Error()), "timeout") || strings.Contains(strings.ToLower(runErr.Error()), "deadline exceeded") {
			return ReasonTimeout, "Probe exceeded timeout; retry with a larger --probe-timeout or verify GPU driver responsiveness."
		}
	}

	lower := strings.ToLower(stderr)

	// 1. Container / format incompatibility (for format probes or muxing errors).
	if (kind == "format_codec" || kind == "muxer_codec") && matchesAny(lower,
		"could not find tag for codec",
		"not currently supported in container",
		"only vp8 or vp9",
		"only vp8, vp9",
		"could not write header",
		"codec not currently supported",
		"unsupported codec",
		"invalid codec",
		"incompatible with output",
		"muxer does not support",
		"muxer supports only codec",
	) {
		return ReasonFormatIncompatible, "Selected encoder/codec is incompatible with this output format; choose a compatible encoder or format (e.g. matroska/mp4)."
	}

	// 1b. Decoder bit-depth / profile unsupported (e.g. 8-bit libdavs2 attempting
	// to decode a 10-bit AVS2 stream: "Un-supported bit-depth 10 in this version").
	if matchesAny(lower,
		"un-supported bit-depth",
		"unsupported bit-depth",
		"unsupported bit depth",
		"bit-depth 10 in this version",
		"10-bit is not supported",
		"only 8-bit",
		"only 8 bit",
	) {
		return ReasonDecoderBitdepthUnsupported, "Active FFmpeg decoder does not support this stream's bit depth (e.g. 8-bit libdavs2 cannot decode 10-bit AVS2); use an FFmpeg build compiled with 10-bit decoder support."
	}

	// 2. Explicit missing runtime / dynamic library checks run BEFORE generic
	// permission_denied so FFmpeg's AVERROR(EPERM) ("Operation not permitted")
	// after dlopen("libcuda.so.1") failure on hosts without NVIDIA drivers is
	// never misclassified as a render-node permission error.
	if matchesAny(lower,
		"cannot load libcuda",
		"cannot load nvcuda",
		"cannot load libnvidia-encode",
		"cannot load nvencodeapi",
		"could not dynamically load cuda",
		"cannot open shared object file",
		"implib-gen:",
		"cannot load",
		"failed to load",
		"library not found",
		"failed to open",
		"libva",
		"amfrt64",
		"libmfx",
		"libvpl",
	) && !strings.Contains(lower, "failed to initialise vaapi connection") {
		if missingRT := missingRuntimeHint(backend, hw); missingRT != "" {
			return ReasonMissingRuntime, missingRT
		}
		return ReasonMissingRuntime, "Required hardware acceleration runtime library could not be loaded."
	}

	// 3. Permission denied (Linux /dev/dri/renderD* or /dev/dxg access issues).
	// Note: bare "operation not permitted" (AVERROR(EPERM)) is only treated as
	// permission_denied when tied to an inaccessible render node or explicit
	// device path, avoiding false positives on unrelated init failures.
	if matchesAny(lower, "permission denied", "eacces") ||
		(strings.Contains(lower, "operation not permitted") && (hasInaccessibleRenderNode(hw) || matchesAny(lower, "/dev/", "render", "drm"))) ||
		(backend == "vaapi" && hasInaccessibleRenderNode(hw)) {
		if note := inaccessibleRenderNodeNote(hw); note != "" {
			return ReasonPermissionDenied, note
		}
		return ReasonPermissionDenied, "Insufficient permissions to access hardware render node (e.g. add current user to video/render groups)."
	}

	// 4. Driver version unsupported (e.g. NVENC API version mismatch).
	if matchesAny(lower,
		"driver does not support the required nvenc api version",
		"minimum required nvidia driver",
		"nvenc api version",
		"unsupported driver",
		"driver version",
		"older driver",
	) {
		return ReasonDriverVersionUnsupported, "Installed GPU driver is too old for this FFmpeg build's hardware SDK API; update the GPU driver."
	}

	// 4a. Fallback missing runtime for generic "no such file or directory" errors.
	if strings.Contains(lower, "no such file or directory") && !strings.Contains(lower, "failed to initialise vaapi connection") {
		if missingRT := missingRuntimeHint(backend, hw); missingRT != "" {
			return ReasonMissingRuntime, missingRT
		}
		return ReasonMissingRuntime, "Required hardware acceleration runtime library could not be loaded."
	}

	// 4b. Software Vulkan / lavapipe or hardware filter/upload not implemented.
	// On VMs without GPU passthrough, Mesa lavapipe exposes Vulkan 1.2 without
	// VK_KHR_video_encode_queue, causing `hwupload` to fail with
	// "Impossible to convert between the formats ... Function not implemented".
	// Classify this before generic pixel_format_mismatch so callers get an
	// accurate hardware_feature_unsupported diagnosis.
	if backend == "vulkan" && matchesAny(lower, "lavapipe", "not a conformant vulkan implementation") {
		return ReasonHardwareFeatureUnsupported, "Software Vulkan device (lavapipe) does not support Vulkan Video hardware encoding; a physical GPU with VK_KHR_video_encode_queue is required."
	}
	if backend != "" && backend != "cpu" &&
		matchesAny(lower, "function not implemented", "vk_khr_video", "does not support video encode") &&
		matchesAny(lower, "hwupload", "vulkan", "vaapi", "d3d12", "could not open encoder") {
		return ReasonHardwareFeatureUnsupported, "Active hardware backend/driver does not implement this hardware acceleration feature; use a verified encoder or software fallback."
	}

	// 5. Pixel format mismatch.
	if matchesAny(lower,
		"incompatible pixel format",
		"unsupported pixel format",
		"impossible to convert between the formats",
		"not supported by the encoder",
		"invalid pixel format",
		"pixel format",
	) && !strings.Contains(lower, "createcomponent") {
		return ReasonPixelFormatMismatch, "Input pixel format is not accepted by this encoder or filter; convert explicitly with -pix_fmt (e.g. nv12 or yuv420p)."
	}

	// 6. Hardware feature unsupported (GPU exists, but lacks specific codec/profile/B-frame feature, e.g. av1_amf on RDNA2).
	if matchesAny(lower,
		"createcomponent(",
		"does not support",
		"not supported by device",
		"unsupported codec",
		"codec not supported",
		"profile not supported",
		"b-frames are not supported",
		"no encode profile",
		"av1 encode is not supported",
		"hevc encode is not supported",
		"encoder not found",
	) && backend != "cpu" && hasMatchingVendorGPU(backend, hw) {
		return ReasonHardwareFeatureUnsupported, "Active GPU does not support this hardware codec/feature (e.g. GPU generation lacks AV1/HEVC hardware encode); use a verified encoder or software fallback."
	}

	// 7. No device / hardware init failure.
	if matchesAny(lower,
		"no capable devices found",
		"no cuda-capable device",
		"cuda_error_no_device",
		"device creation failed",
		"failed to find d3d11va adapter",
		"failed to initialise vaapi connection",
		"no va display",
		"cannot open display",
		"could not find any vulkan devices",
		"error creating a mfx session",
		"current mfx implementation is not supported",
		"failed to create direct3d",
		"no compatible gpu",
		"no device available",
		"could not find a valid device",
		"failed to open v4l2",
		"amf failed to initialise",
		"dll amfrt",
	) {
		if backend == "cuda" || backend == "nvenc" {
			if !hasMatchingVendorGPU("nvidia", hw) {
				return ReasonNoDevice, "No active NVIDIA GPU detected (check discrete GPU power/Eco mode or host GPU passthrough)."
			}
			if missingRT := missingRuntimeHint(backend, hw); missingRT != "" {
				return ReasonMissingRuntime, missingRT
			}
		}
		if backend == "qsv" && !hasMatchingVendorGPU("intel", hw) {
			return ReasonNoDevice, "No Intel GPU detected for Quick Sync Video (QSV)."
		}
		if backend == "amf" && !hasMatchingVendorGPU("amd", hw) {
			return ReasonNoDevice, "No AMD GPU detected for AMF acceleration."
		}
		if backend == "vaapi" && hasInaccessibleRenderNode(hw) {
			return ReasonPermissionDenied, inaccessibleRenderNodeNote(hw)
		}
		return ReasonNoDevice, "No usable hardware device was initialized for this acceleration backend."
	}

	// 8. Filter initialization failure.
	if kind == "filter" || matchesAny(lower,
		"no such filter",
		"error initializing filter",
		"error reinitializing filters",
		"filtergraph",
		"failed to configure input pad",
		"failed to configure output pad",
	) {
		return ReasonFilterInitFailed, "Filter failed to initialize in the test filtergraph; check hardware frame upload/download or required filter options."
	}

	// 9. Hardware runtime correlation fallback.
	if backend != "" && backend != "cpu" {
		if !hasMatchingVendorGPU(backend, hw) && (backend == "cuda" || backend == "nvenc" || backend == "qsv" || backend == "amf") {
			return ReasonNoDevice, "Host hardware profile shows no active GPU matching this acceleration backend."
		}
		if missingRT := missingRuntimeHint(backend, hw); missingRT != "" {
			return ReasonMissingRuntime, missingRT
		}
	}

	if kind == "format_codec" || kind == "muxer_codec" {
		return ReasonFormatIncompatible, "Output format rejected the selected encoder combination during short-chain write."
	}

	return ReasonUnknownError, "FFmpeg short-chain probe failed; inspect stderr_summary or rerun with --raw for full FFmpeg stderr."
}

func matchesAny(text string, needles ...string) bool {
	for _, needle := range needles {
		if strings.Contains(text, needle) {
			return true
		}
	}
	return false
}

func hasMatchingVendorGPU(backend string, hw *model.HardwareData) bool {
	if hw == nil {
		return true
	}
	wantVendor := ""
	switch backend {
	case "cuda", "nvenc", "nvidia":
		wantVendor = "nvidia"
	case "amf", "amd":
		wantVendor = "amd"
	case "qsv", "intel":
		wantVendor = "intel"
	default:
		for _, g := range hw.GPUs {
			if g.Kind != "virtual" {
				return true
			}
		}
		return false
	}
	for _, g := range hw.GPUs {
		if g.Kind != "virtual" && g.Vendor == wantVendor {
			return true
		}
	}
	return false
}

func hasInaccessibleRenderNode(hw *model.HardwareData) bool {
	if hw == nil {
		return false
	}
	for _, g := range hw.GPUs {
		if g.RenderNode != "" && g.Accessible != nil && !*g.Accessible {
			return true
		}
	}
	return false
}

func inaccessibleRenderNodeNote(hw *model.HardwareData) string {
	if hw == nil {
		return ""
	}
	for _, g := range hw.GPUs {
		if g.RenderNode != "" && g.Accessible != nil && !*g.Accessible {
			if g.AccessNote != "" {
				return g.AccessNote
			}
			return "Render node " + g.RenderNode + " is not readable/writable by the current user; add user to video/render group."
		}
	}
	return ""
}

func missingRuntimeHint(backend string, hw *model.HardwareData) string {
	if hw == nil {
		return ""
	}
	rtName := backend
	if backend == "nvenc" {
		rtName = "cuda"
	}
	for _, rt := range hw.Runtimes {
		if rt.Name == rtName && !rt.Available {
			return "Runtime library " + rt.Library + " (" + rt.Name + ") is unavailable on this host."
		}
	}
	return ""
}

func stderrSummary(stderr string) string {
	lines := strings.Split(strings.ReplaceAll(stderr, "\r\n", "\n"), "\n")
	var picked []string
	for _, line := range lines {
		trimmed := strings.TrimSpace(line)
		if trimmed == "" {
			continue
		}
		lower := strings.ToLower(trimmed)
		if strings.HasPrefix(lower, "ffmpeg version ") ||
			strings.HasPrefix(lower, "built with ") ||
			strings.HasPrefix(lower, "configuration:") ||
			strings.HasPrefix(lower, "lib") {
			continue
		}
		picked = append(picked, trimmed)
		if len(picked) >= 2 {
			break
		}
	}
	summary := strings.Join(picked, " | ")
	if len(summary) > 240 {
		summary = summary[:237] + "..."
	}
	return summary
}
