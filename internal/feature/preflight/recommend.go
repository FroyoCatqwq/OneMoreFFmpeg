package preflight

import (
	"slices"
	"strings"
	"sync"

	"github.com/expr-lang/expr"
	"github.com/expr-lang/expr/vm"

	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/core/model"
)

// ruleEnv is the strongly-typed evaluation environment passed to every compiled
// expr-lang/expr hardware acceleration recommendation rule.
type ruleEnv struct {
	OS                string
	WSL               bool
	Prefer            string
	Codec             string
	HasNVIDIA         bool
	HasAMD            bool
	HasIntel          bool
	HasDiscreteNVIDIA bool
	HasDiscreteAMD    bool
	HasDiscreteIntel  bool
	HasAVX2           bool
	HasAVX512         bool
	PhysicalCores     int
	LogicalCores      int
	EncSupported      func(string) bool
	HWAccelSupported  func(string) bool
	FilterSupported   func(string) bool
}

type ruleSpec struct {
	ID              string
	Condition       string
	VideoEncoder    string
	DecodePriority  []string
	SWFallback      string
	FilterChainHint string
	Reason          string
	LowBitrateNote  string
}

type compiledRule struct {
	spec    ruleSpec
	program *vm.Program
}

var recommendationRuleSpecs = []ruleSpec{
	// Quality-first CPU software encoders on capable multi-core / AVX2 CPUs.
	{
		ID:              "sw-quality-x264",
		Condition:       `Codec == "h264" && Prefer == "quality" && (LogicalCores >= 8 || HasAVX2) && EncSupported("libx264")`,
		VideoEncoder:    "libx264",
		DecodePriority:  []string{"cuda", "d3d11va", "vaapi", "qsv", "vulkan"},
		SWFallback:      "libx264",
		FilterChainHint: "Hardware decode can pair with CPU filters/libx264; FFmpeg auto-downloads frames to system memory.",
		Reason:          "Quality preference on a multi-core/SIMD CPU favors libx264 for highest compression efficiency per bit.",
	},
	{
		ID:              "sw-quality-x265",
		Condition:       `Codec == "hevc" && Prefer == "quality" && (LogicalCores >= 8 || HasAVX2) && EncSupported("libx265")`,
		VideoEncoder:    "libx265",
		DecodePriority:  []string{"cuda", "d3d11va", "vaapi", "qsv", "vulkan"},
		SWFallback:      "libx265",
		FilterChainHint: "Hardware decode pairs cleanly with CPU filters and libx265 software encode.",
		Reason:          "Quality preference on a multi-core/SIMD CPU favors libx265 for superior rate-distortion efficiency.",
	},
	{
		ID:              "sw-quality-svtav1",
		Condition:       `Codec == "av1" && Prefer == "quality" && (LogicalCores >= 8 || HasAVX2) && EncSupported("libsvtav1")`,
		VideoEncoder:    "libsvtav1",
		DecodePriority:  []string{"cuda", "d3d11va", "vaapi", "qsv", "vulkan"},
		SWFallback:      "libsvtav1",
		FilterChainHint: "Use -preset 4..6 with libsvtav1 for high efficiency; hardware decode offloads input decoding.",
		Reason:          "Quality preference on a multi-core/SIMD CPU favors libsvtav1 for top AV1 compression quality.",
	},
	{
		ID:              "sw-quality-vp9",
		Condition:       `Codec == "vp9" && Prefer == "quality" && EncSupported("libvpx-vp9")`,
		VideoEncoder:    "libvpx-vp9",
		DecodePriority:  []string{"cuda", "d3d11va", "vaapi", "qsv", "vulkan"},
		SWFallback:      "libvpx-vp9",
		FilterChainHint: "Use -row-mt 1 with libvpx-vp9 for multi-threaded software encoding.",
		Reason:          "Quality preference selects libvpx-vp9 software encoding with verified hardware decode when available.",
	},

	// Verified NVIDIA NVENC (discrete GPU first).
	{
		ID:              "hw-nvenc-h264",
		Condition:       `Codec == "h264" && EncSupported("h264_nvenc")`,
		VideoEncoder:    "h264_nvenc",
		DecodePriority:  []string{"cuda", "d3d11va", "vulkan"},
		SWFallback:      "libx264",
		FilterChainHint: "Keep decode/encode on CUDA or insert hwdownload,format=nv12 before CPU filters (e.g. subtitles/ass).",
		Reason:          "Verified NVIDIA NVENC H.264 hardware encoder passed live short-chain preflight.",
		LowBitrateNote:  "For extreme low-bitrate or strict size-cap targets (<=512 kbps), CPU software encoder libx264 typically achieves better rate-distortion quality.",
	},
	{
		ID:              "hw-nvenc-hevc",
		Condition:       `Codec == "hevc" && EncSupported("hevc_nvenc")`,
		VideoEncoder:    "hevc_nvenc",
		DecodePriority:  []string{"cuda", "d3d11va", "vulkan"},
		SWFallback:      "libx265",
		FilterChainHint: "Keep decode/encode on CUDA or insert hwdownload,format=nv12 before CPU filters (e.g. subtitles/ass).",
		Reason:          "Verified NVIDIA NVENC HEVC hardware encoder passed live short-chain preflight.",
		LowBitrateNote:  "For extreme low-bitrate or strict size-cap targets (<=512 kbps), CPU software encoder libx265 typically achieves better rate-distortion quality.",
	},
	{
		ID:              "hw-nvenc-av1",
		Condition:       `Codec == "av1" && EncSupported("av1_nvenc")`,
		VideoEncoder:    "av1_nvenc",
		DecodePriority:  []string{"cuda", "d3d11va", "vulkan"},
		SWFallback:      "libsvtav1",
		FilterChainHint: "Keep decode/encode on CUDA or insert hwdownload,format=nv12 before CPU filters.",
		Reason:          "Verified NVIDIA NVENC AV1 hardware encoder passed live short-chain preflight.",
		LowBitrateNote:  "For extreme low-bitrate or strict size-cap targets (<=512 kbps), CPU software encoder libsvtav1 typically achieves better rate-distortion quality.",
	},

	// Verified Intel QSV.
	{
		ID:              "hw-qsv-h264",
		Condition:       `Codec == "h264" && EncSupported("h264_qsv")`,
		VideoEncoder:    "h264_qsv",
		DecodePriority:  []string{"qsv", "d3d11va", "vaapi"},
		SWFallback:      "libx264",
		FilterChainHint: "Use -hwaccel qsv for Intel decode; convert with format=nv12 before QSV upload if using CPU filters.",
		Reason:          "Verified Intel Quick Sync Video H.264 hardware encoder passed live short-chain preflight.",
		LowBitrateNote:  "For extreme low-bitrate targets (<=512 kbps), CPU software encoder libx264 usually delivers cleaner quality.",
	},
	{
		ID:              "hw-qsv-hevc",
		Condition:       `Codec == "hevc" && EncSupported("hevc_qsv")`,
		VideoEncoder:    "hevc_qsv",
		DecodePriority:  []string{"qsv", "d3d11va", "vaapi"},
		SWFallback:      "libx265",
		FilterChainHint: "Use -hwaccel qsv for Intel decode; convert with format=nv12 before QSV upload if using CPU filters.",
		Reason:          "Verified Intel Quick Sync Video HEVC hardware encoder passed live short-chain preflight.",
		LowBitrateNote:  "For extreme low-bitrate targets (<=512 kbps), CPU software encoder libx265 usually delivers cleaner quality.",
	},
	{
		ID:              "hw-qsv-av1",
		Condition:       `Codec == "av1" && EncSupported("av1_qsv")`,
		VideoEncoder:    "av1_qsv",
		DecodePriority:  []string{"qsv", "d3d11va", "vaapi"},
		SWFallback:      "libsvtav1",
		FilterChainHint: "Use -hwaccel qsv for Intel decode; ensure nv12/p010 pixel format for AV1 QSV.",
		Reason:          "Verified Intel Quick Sync Video AV1 hardware encoder passed live short-chain preflight.",
		LowBitrateNote:  "For extreme low-bitrate targets (<=512 kbps), CPU software encoder libsvtav1 usually delivers cleaner quality.",
	},
	{
		ID:              "hw-qsv-vp9",
		Condition:       `Codec == "vp9" && EncSupported("vp9_qsv")`,
		VideoEncoder:    "vp9_qsv",
		DecodePriority:  []string{"qsv", "d3d11va", "vaapi"},
		SWFallback:      "libvpx-vp9",
		FilterChainHint: "Use -hwaccel qsv for Intel decode and format=nv12 for VP9 QSV.",
		Reason:          "Verified Intel Quick Sync Video VP9 hardware encoder passed live short-chain preflight.",
	},

	// Verified AMD AMF (Windows).
	{
		ID:              "hw-amf-h264",
		Condition:       `Codec == "h264" && EncSupported("h264_amf")`,
		VideoEncoder:    "h264_amf",
		DecodePriority:  []string{"d3d11va", "dxva2", "vulkan"},
		SWFallback:      "libx264",
		FilterChainHint: "Use -hwaccel d3d11va for Windows decode; pass -pix_fmt nv12 to h264_amf.",
		Reason:          "Verified AMD AMF H.264 hardware encoder passed live short-chain preflight.",
		LowBitrateNote:  "For extreme low-bitrate targets (<=512 kbps), CPU software encoder libx264 typically produces sharper detail than AMF.",
	},
	{
		ID:              "hw-amf-hevc",
		Condition:       `Codec == "hevc" && EncSupported("hevc_amf")`,
		VideoEncoder:    "hevc_amf",
		DecodePriority:  []string{"d3d11va", "dxva2", "vulkan"},
		SWFallback:      "libx265",
		FilterChainHint: "Use -hwaccel d3d11va for Windows decode; pass -pix_fmt nv12 to hevc_amf.",
		Reason:          "Verified AMD AMF HEVC hardware encoder passed live short-chain preflight.",
		LowBitrateNote:  "For extreme low-bitrate targets (<=512 kbps), CPU software encoder libx265 typically produces sharper detail than AMF.",
	},
	{
		ID:              "hw-amf-av1",
		Condition:       `Codec == "av1" && EncSupported("av1_amf")`,
		VideoEncoder:    "av1_amf",
		DecodePriority:  []string{"d3d11va", "dxva2", "vulkan"},
		SWFallback:      "libsvtav1",
		FilterChainHint: "Use -hwaccel d3d11va for Windows decode; pass -pix_fmt nv12 to av1_amf.",
		Reason:          "Verified AMD AMF AV1 hardware encoder passed live short-chain preflight.",
		LowBitrateNote:  "For extreme low-bitrate targets (<=512 kbps), CPU software encoder libsvtav1 typically produces sharper detail.",
	},

	// Verified Linux VAAPI.
	{
		ID:              "hw-vaapi-h264",
		Condition:       `Codec == "h264" && EncSupported("h264_vaapi")`,
		VideoEncoder:    "h264_vaapi",
		DecodePriority:  []string{"vaapi", "vulkan"},
		SWFallback:      "libx264",
		FilterChainHint: "Pass -vaapi_device /dev/dri/renderD128 and -vf format=nv12,hwupload when encoding from CPU filters.",
		Reason:          "Verified VAAPI H.264 hardware encoder passed live short-chain preflight.",
		LowBitrateNote:  "For extreme low-bitrate targets (<=512 kbps), CPU software encoder libx264 usually delivers better quality.",
	},
	{
		ID:              "hw-vaapi-hevc",
		Condition:       `Codec == "hevc" && EncSupported("hevc_vaapi")`,
		VideoEncoder:    "hevc_vaapi",
		DecodePriority:  []string{"vaapi", "vulkan"},
		SWFallback:      "libx265",
		FilterChainHint: "Pass -vaapi_device /dev/dri/renderD128 and -vf format=nv12,hwupload when encoding from CPU filters.",
		Reason:          "Verified VAAPI HEVC hardware encoder passed live short-chain preflight.",
		LowBitrateNote:  "For extreme low-bitrate targets (<=512 kbps), CPU software encoder libx265 usually delivers better quality.",
	},
	{
		ID:              "hw-vaapi-av1",
		Condition:       `Codec == "av1" && EncSupported("av1_vaapi")`,
		VideoEncoder:    "av1_vaapi",
		DecodePriority:  []string{"vaapi", "vulkan"},
		SWFallback:      "libsvtav1",
		FilterChainHint: "Pass -vaapi_device /dev/dri/renderD128 and -vf format=nv12,hwupload.",
		Reason:          "Verified VAAPI AV1 hardware encoder passed live short-chain preflight.",
	},
	{
		ID:              "hw-vaapi-vp9",
		Condition:       `Codec == "vp9" && EncSupported("vp9_vaapi")`,
		VideoEncoder:    "vp9_vaapi",
		DecodePriority:  []string{"vaapi", "vulkan"},
		SWFallback:      "libvpx-vp9",
		FilterChainHint: "Pass -vaapi_device /dev/dri/renderD128 and -vf format=nv12,hwupload.",
		Reason:          "Verified VAAPI VP9 hardware encoder passed live short-chain preflight.",
	},

	// Verified Vulkan Video / Windows MediaFoundation fallback hardware encoders.
	{
		ID:              "hw-vulkan-h264",
		Condition:       `Codec == "h264" && EncSupported("h264_vulkan")`,
		VideoEncoder:    "h264_vulkan",
		DecodePriority:  []string{"vulkan", "d3d11va", "vaapi"},
		SWFallback:      "libx264",
		FilterChainHint: "Initialize Vulkan device (-init_hw_device vulkan=vk:0 -filter_hw_device vk) and upload with format=nv12,hwupload.",
		Reason:          "Verified Vulkan Video H.264 hardware encoder passed live short-chain preflight.",
	},
	{
		ID:              "hw-vulkan-hevc",
		Condition:       `Codec == "hevc" && EncSupported("hevc_vulkan")`,
		VideoEncoder:    "hevc_vulkan",
		DecodePriority:  []string{"vulkan", "d3d11va", "vaapi"},
		SWFallback:      "libx265",
		FilterChainHint: "Initialize Vulkan device (-init_hw_device vulkan=vk:0 -filter_hw_device vk) and upload with format=nv12,hwupload.",
		Reason:          "Verified Vulkan Video HEVC hardware encoder passed live short-chain preflight.",
	},
	{
		ID:              "hw-vulkan-av1",
		Condition:       `Codec == "av1" && EncSupported("av1_vulkan")`,
		VideoEncoder:    "av1_vulkan",
		DecodePriority:  []string{"vulkan", "d3d11va", "vaapi"},
		SWFallback:      "libsvtav1",
		FilterChainHint: "Initialize Vulkan device (-init_hw_device vulkan=vk:0 -filter_hw_device vk) and upload with format=nv12,hwupload.",
		Reason:          "Verified Vulkan Video AV1 hardware encoder passed live short-chain preflight.",
	},
	{
		ID:              "hw-mf-h264",
		Condition:       `Codec == "h264" && OS == "windows" && EncSupported("h264_mf")`,
		VideoEncoder:    "h264_mf",
		DecodePriority:  []string{"d3d11va", "dxva2"},
		SWFallback:      "libx264",
		FilterChainHint: "Use -hwaccel d3d11va for decode and -pix_fmt nv12 for MediaFoundation encoding.",
		Reason:          "Verified Windows MediaFoundation H.264 encoder passed live short-chain preflight.",
	},
	{
		ID:              "hw-mf-hevc",
		Condition:       `Codec == "hevc" && OS == "windows" && EncSupported("hevc_mf")`,
		VideoEncoder:    "hevc_mf",
		DecodePriority:  []string{"d3d11va", "dxva2"},
		SWFallback:      "libx265",
		FilterChainHint: "Use -hwaccel d3d11va for decode and -pix_fmt nv12 for MediaFoundation encoding.",
		Reason:          "Verified Windows MediaFoundation HEVC encoder passed live short-chain preflight.",
	},

	// Verified CPU software fallbacks.
	{
		ID:             "sw-fallback-x264",
		Condition:      `Codec == "h264" && EncSupported("libx264")`,
		VideoEncoder:   "libx264",
		DecodePriority: []string{"cuda", "d3d11va", "vaapi", "qsv", "vulkan"},
		SWFallback:     "libx264",
		Reason:         "No verified H.264 hardware encoder available; falling back to verified libx264 CPU encoder.",
	},
	{
		ID:             "sw-fallback-openh264",
		Condition:      `Codec == "h264" && EncSupported("libopenh264")`,
		VideoEncoder:   "libopenh264",
		DecodePriority: []string{"cuda", "d3d11va", "vaapi", "qsv", "vulkan"},
		SWFallback:     "libopenh264",
		Reason:         "No verified H.264 hardware encoder or libx264 available; falling back to verified libopenh264 CPU encoder.",
	},
	{
		ID:             "sw-fallback-x265",
		Condition:      `Codec == "hevc" && EncSupported("libx265")`,
		VideoEncoder:   "libx265",
		DecodePriority: []string{"cuda", "d3d11va", "vaapi", "qsv", "vulkan"},
		SWFallback:     "libx265",
		Reason:         "No verified HEVC hardware encoder available; falling back to verified libx265 CPU encoder.",
	},
	{
		ID:             "sw-fallback-svtav1",
		Condition:      `Codec == "av1" && EncSupported("libsvtav1")`,
		VideoEncoder:   "libsvtav1",
		DecodePriority: []string{"cuda", "d3d11va", "vaapi", "qsv", "vulkan"},
		SWFallback:     "libsvtav1",
		Reason:         "No verified AV1 hardware encoder available; falling back to verified libsvtav1 CPU encoder.",
	},
	{
		ID:             "sw-fallback-aom-av1",
		Condition:      `Codec == "av1" && EncSupported("libaom-av1")`,
		VideoEncoder:   "libaom-av1",
		DecodePriority: []string{"cuda", "d3d11va", "vaapi", "qsv", "vulkan"},
		SWFallback:     "libaom-av1",
		Reason:         "No verified AV1 hardware encoder or libsvtav1 available; falling back to verified libaom-av1 CPU encoder.",
	},
	{
		ID:             "sw-fallback-vp9",
		Condition:      `Codec == "vp9" && EncSupported("libvpx-vp9")`,
		VideoEncoder:   "libvpx-vp9",
		DecodePriority: []string{"cuda", "d3d11va", "vaapi", "qsv", "vulkan"},
		SWFallback:     "libvpx-vp9",
		Reason:         "Verified libvpx-vp9 CPU software encoder selected for VP9.",
	},
}

var compileRulesOnce = sync.OnceValues(func() ([]compiledRule, error) {
	compiled := make([]compiledRule, 0, len(recommendationRuleSpecs))
	for _, spec := range recommendationRuleSpecs {
		prog, err := expr.Compile(spec.Condition, expr.Env(ruleEnv{}), expr.AsBool())
		if err != nil {
			return nil, err
		}
		compiled = append(compiled, compiledRule{spec: spec, program: prog})
	}
	return compiled, nil
})

// ValidateRecommendationRules verifies that every built-in expr-lang/expr rule
// compiles cleanly against the strongly-typed ruleEnv schema.
func ValidateRecommendationRules() error {
	_, err := compileRulesOnce()
	return err
}

func evaluateRecommendations(hw *model.HardwareData, checks []model.PreflightCheck, prefer string, codecs []string) ([]model.PreflightCodecRecommendation, error) {
	rules, err := compileRulesOnce()
	if err != nil {
		return nil, err
	}
	if prefer == "" {
		prefer = "balanced"
	}
	if len(codecs) == 0 {
		codecs = []string{"h264", "hevc", "av1"}
	}

	supportedEnc := map[string]bool{}
	supportedHW := map[string]bool{}
	supportedFilter := map[string]bool{}
	codecEncoders := map[string][]string{}
	for _, c := range checks {
		if c.Status != model.PreflightStatusSupported {
			continue
		}
		switch c.Kind {
		case "encoder":
			supportedEnc[c.Name] = true
			if c.CodecFamily != "" {
				codecEncoders[c.CodecFamily] = append(codecEncoders[c.CodecFamily], c.Name)
			}
		case "hwaccel":
			supportedHW[c.Name] = true
		case "filter":
			supportedFilter[c.Name] = true
		}
	}

	baseEnv := buildRuleEnv(hw, prefer, supportedEnc, supportedHW, supportedFilter)
	out := make([]model.PreflightCodecRecommendation, 0, len(codecs))

	for _, rawCodec := range codecs {
		codec := normalizeCodecFamily(rawCodec)
		if codec == "" {
			continue
		}
		env := baseEnv
		env.Codec = codec
		for _, rule := range rules {
			matched, err := expr.Run(rule.program, env)
			if err != nil {
				return nil, err
			}
			ok, _ := matched.(bool)
			if !ok {
				continue
			}
			decode := ""
			for _, candidate := range rule.spec.DecodePriority {
				if supportedHW[candidate] {
					decode = candidate
					break
				}
			}
			swFallback := rule.spec.SWFallback
			if swFallback != "" && !supportedEnc[swFallback] {
				swFallback = pickSupportedSoftwareFallback(codec, supportedEnc)
			}
			var alts []string
			for _, enc := range codecEncoders[codec] {
				if enc != rule.spec.VideoEncoder && !slices.Contains(alts, enc) {
					alts = append(alts, enc)
				}
			}
			out = append(out, model.PreflightCodecRecommendation{
				Codec:            codec,
				RuleID:           rule.spec.ID,
				DecodeHWAccel:    decode,
				VideoEncoder:     rule.spec.VideoEncoder,
				SoftwareFallback: swFallback,
				FilterChainHint:  rule.spec.FilterChainHint,
				Reason:           rule.spec.Reason,
				LowBitrateNote:   rule.spec.LowBitrateNote,
				Alternatives:     alts,
			})
			break
		}
	}
	return out, nil
}

func buildRuleEnv(hw *model.HardwareData, prefer string, encOK, hwOK, filterOK map[string]bool) ruleEnv {
	env := ruleEnv{
		Prefer:           prefer,
		EncSupported:     func(name string) bool { return encOK[name] },
		HWAccelSupported: func(name string) bool { return hwOK[name] },
		FilterSupported:  func(name string) bool { return filterOK[name] },
	}
	if hw == nil {
		return env
	}
	env.OS = hw.Host.OS
	env.WSL = hw.Host.WSL
	env.PhysicalCores = hw.CPU.PhysicalCores
	env.LogicalCores = hw.CPU.LogicalCores
	env.HasAVX2 = slices.Contains(hw.CPU.SIMD, "AVX2")
	env.HasAVX512 = slices.Contains(hw.CPU.SIMD, "AVX-512F")
	for _, gpu := range hw.GPUs {
		if gpu.Kind == "virtual" {
			continue
		}
		switch gpu.Vendor {
		case "nvidia":
			env.HasNVIDIA = true
			if gpu.Kind == "discrete" {
				env.HasDiscreteNVIDIA = true
			}
		case "amd":
			env.HasAMD = true
			if gpu.Kind == "discrete" {
				env.HasDiscreteAMD = true
			}
		case "intel":
			env.HasIntel = true
			if gpu.Kind == "discrete" {
				env.HasDiscreteIntel = true
			}
		}
	}
	return env
}

func pickSupportedSoftwareFallback(codec string, supportedEnc map[string]bool) string {
	candidates := map[string][]string{
		"h264": {"libx264", "libopenh264"},
		"hevc": {"libx265"},
		"av1":  {"libsvtav1", "libaom-av1", "librav1e"},
		"vp9":  {"libvpx-vp9"},
	}[codec]
	for _, c := range candidates {
		if supportedEnc[c] {
			return c
		}
	}
	return ""
}

func normalizeCodecFamily(raw string) string {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "h264", "avc", "x264":
		return "h264"
	case "hevc", "h265", "x265":
		return "hevc"
	case "av1":
		return "av1"
	case "vp9":
		return "vp9"
	default:
		return strings.ToLower(strings.TrimSpace(raw))
	}
}
