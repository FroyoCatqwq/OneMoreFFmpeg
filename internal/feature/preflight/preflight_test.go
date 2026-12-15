package preflight

import (
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/core/model"
	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/testutil"
)

func TestValidateOptions(t *testing.T) {
	require.NoError(t, ValidateOptions(Options{}))
	require.NoError(t, ValidateOptions(Options{Scope: "auto"}))
	require.NoError(t, ValidateOptions(Options{Scope: "hardware", Codec: "h264_nvenc"}))
	require.NoError(t, ValidateOptions(Options{Codecs: []string{"h264_nvenc", "hevc_qsv", "aac", "png"}}))
	require.NoError(t, ValidateOptions(Options{Format: "mp4", Codecs: []string{"flv+aac", "libx264"}}))
	require.NoError(t, ValidateOptions(Options{Format: "image2", Codec: "png"}))

	require.Error(t, ValidateOptions(Options{Scope: "bogus"}))
	// --codec strictly accepts a single encoder (no commas or '+' combos).
	require.Error(t, ValidateOptions(Options{Codec: "h264_nvenc,hevc_nvenc"}))
	require.Error(t, ValidateOptions(Options{Codec: "flv+aac", Format: "mp4"}))
	require.Error(t, ValidateOptions(Options{Codec: "bad;cmd"}))
	// '+' combinations require --format.
	require.Error(t, ValidateOptions(Options{Codecs: []string{"flv+aac"}}))
	require.Error(t, ValidateOptions(Options{Format: "mp4", Codecs: []string{"flv+"}}))
	require.Error(t, ValidateOptions(Options{Format: "../mp4"}))
}

func TestDynamicCatalogMetadataParsing(t *testing.T) {
	cat := declaredCatalog{
		encoders: map[string]model.CapabilityEntry{
			"h264_nvenc": {Name: "h264_nvenc", Flags: "V....D", Description: "NVIDIA NVENC H.264 encoder (codec h264)"},
			"libx264":    {Name: "libx264", Flags: "VFS..D", Description: "libx264 H.264 / AVC (codec h264)"},
			"aac":        {Name: "aac", Flags: "A....D", Description: "AAC (Advanced Audio Coding)"},
			"png":        {Name: "png", Flags: "VF...D", Description: "PNG (Portable Network Graphics) image"},
			"libwebp":    {Name: "libwebp", Flags: "V....D", Description: "libwebp WebP image (codec webp)"},
			"mov_text":   {Name: "mov_text", Flags: "S.....", Description: "3GPP Timed Text subtitle"},
			"vorbis":     {Name: "vorbis", Flags: "A..X.D", Description: "Vorbis"},
		},
	}

	require.Equal(t, "video", cat.encoderMediaType("h264_nvenc"))
	require.Equal(t, "audio", cat.encoderMediaType("aac"))
	require.Equal(t, "image", cat.encoderMediaType("png"))
	require.Equal(t, "image", cat.encoderMediaType("libwebp"))
	require.Equal(t, "subtitle", cat.encoderMediaType("mov_text"))

	require.Equal(t, "h264", cat.encoderCodecFamily("h264_nvenc"))
	require.Equal(t, "h264", cat.encoderCodecFamily("libx264"))
	require.Equal(t, "aac", cat.encoderCodecFamily("aac"))
	require.Equal(t, "webp", cat.encoderCodecFamily("libwebp"))
	require.Equal(t, "png", cat.encoderCodecFamily("png"))

	require.True(t, cat.isExperimentalEncoder("vorbis"))
	require.False(t, cat.isExperimentalEncoder("aac"))
	require.Equal(t, "libx264", cat.findPreferredEncoderForCodec("h264"))
	require.Equal(t, "aac", cat.findPreferredEncoderForCodec("aac"))

	defs := parseMuxerDefaults("Muxer webm [WebM]:\n  Common extensions: webm.\n  Default video codec: vp9.\n  Default audio codec: opus.\n  Default subtitle codec: webvtt.\n")
	require.Equal(t, []string{"vp9", "opus", "webvtt"}, defs.Codecs)
	require.Equal(t, []string{"webm"}, defs.Extensions)
}

func TestClassifyFailureReasons(t *testing.T) {
	hwNoAccess := &model.HardwareData{
		GPUs: []model.GPUAdapter{{
			Vendor:     "amd",
			Kind:       "integrated",
			RenderNode: "/dev/dri/renderD128",
			Accessible: new(false),
			AccessNote: "cannot rw /dev/dri/renderD128; user not in render/video group",
		}},
	}
	reason, hint := ClassifyFailure("encoder", "h264_vaapi", "vaapi", "Failed to initialise VAAPI connection: -1 (permission denied).", nil, hwNoAccess)
	require.Equal(t, ReasonPermissionDenied, reason)
	require.Contains(t, hint, "render/video")

	hwAMD := &model.HardwareData{
		GPUs: []model.GPUAdapter{{Vendor: "amd", Kind: "integrated", Name: "AMD Radeon 610M"}},
	}
	reason, _ = ClassifyFailure("encoder", "av1_amf", "amf", "CreateComponent(AMFVideoEncoderHW_AV1) failed with error 30", nil, hwAMD)
	require.Equal(t, ReasonHardwareFeatureUnsupported, reason)

	reason, _ = ClassifyFailure("encoder", "h264_nvenc", "nvenc", "Driver does not support the required nvenc API version. Required: 13.0 Found: 12.1", nil, nil)
	require.Equal(t, ReasonDriverVersionUnsupported, reason)

	reason, _ = ClassifyFailure("format_codec", "mp4:flv1+aac", "cpu", "[mp4 @ 0x1] Could not find tag for codec flv1 in stream #0, codec not currently supported in container", nil, nil)
	require.Equal(t, ReasonFormatIncompatible, reason)

	reason, _ = ClassifyFailure("encoder", "h264_nvenc", "nvenc", "Cannot load nvcuda.dll", nil, nil)
	require.Equal(t, ReasonMissingRuntime, reason)

	reason, _ = ClassifyFailure("filter", "bwdif_cuda", "cuda", "Error initializing filter 'bwdif_cuda'", nil, nil)
	require.Equal(t, ReasonFilterInitFailed, reason)
}

func TestRunnerTargetedSingleAndMultiCodecsAndFormatProbes(t *testing.T) {
	fake := testutil.NewFakeFFmpeg(t)
	t.Setenv("OMF_FAKE_ASSERT_HIDE_BANNER", "1")
	t.Setenv("OMF_FAKE_STDOUT_HWACCELS", "Hardware acceleration methods:\ncuda\nd3d11va\nvulkan\n")
	t.Setenv("OMF_FAKE_STDOUT_ENCODERS", "Encoders:\n ------\n V..... libx264  libx264 H.264 (codec h264)\n V..... libx265  libx265 H.265 (codec hevc)\n V..... h264_nvenc  NVIDIA NVENC H.264 encoder (codec h264)\n V..... av1_amf  AMD AMF AV1 encoder (codec av1)\n V..... flv  FLV / Sorenson Spark (codec flv1)\n V..... png  PNG (Portable Network Graphics) image\n A..... aac  AAC (Advanced Audio Coding)\n S..... mov_text  3GPP Timed Text subtitle\n")
	t.Setenv("OMF_FAKE_STDOUT_DECODERS", "Decoders:\n ------\n V..... h264_cuvid  Nvidia CUVID H264 decoder (codec h264)\n")
	t.Setenv("OMF_FAKE_STDOUT_FILTERS", "Filters:\n ...\n ... bwdif_cuda        V->V       Deinterlace CUDA\n ... yadif             V->V       Deinterlace CPU\n")
	t.Setenv("OMF_FAKE_STDOUT_MUXERS", "File formats:\n  E mp4  MP4 (MPEG-4 Part 14)\n  E image2  image2 sequence\n")
	t.Setenv("OMF_FAKE_FAIL_CONTAINS", "av1_amf=CreateComponent(AMFVideoEncoderHW_AV1) failed with error 30;;-c:v flv -t 0.05 -c:a aac=Could not find tag for codec flv1 in stream #0, codec not currently supported in container")

	inst := model.Installation{
		ID:          "inst-fake-preflight",
		FFmpeg:      fake.FFmpegPath,
		Fingerprint: "fp-fake-preflight",
	}
	hw := &model.HardwareData{
		Host: model.HardwareHost{OS: "windows", Arch: "amd64"},
		CPU:  model.HardwareCPU{PhysicalCores: 8, LogicalCores: 16, SIMD: []string{"AVX2"}},
		GPUs: []model.GPUAdapter{
			{Index: 0, Name: "NVIDIA GeForce RTX 4060", Vendor: "nvidia", Kind: "discrete"},
			{Index: 1, Name: "AMD Radeon 610M", Vendor: "amd", Kind: "integrated"},
		},
		CandidateBackends: []string{"cuda", "nvenc", "amf", "d3d11va", "vulkan"},
	}

	runner := New()
	cacheDir := t.TempDir()

	// 1. Default auto scope: dynamically discovers matching HW + SW encoders, caches result.
	data, err := runner.Run(t.Context(), Options{
		Installation:     inst,
		CacheDir:         cacheDir,
		HardwareOverride: hw,
		Now:              func() time.Time { return time.Date(2026, 12, 15, 12, 0, 0, 0, time.UTC) },
	})
	require.NoError(t, err)
	require.Equal(t, model.PreflightSchema, data.Schema)
	require.Equal(t, "auto", data.Scope)
	require.False(t, data.CacheHit)
	require.Greater(t, data.Summary.Supported, 0)
	require.Equal(t, 1, data.Summary.DeclaredButFailed, "av1_amf should be classified as declared_but_failed")

	statusByName := map[string]model.PreflightCheck{}
	for _, c := range data.Checks {
		statusByName[c.Kind+":"+c.Name] = c
	}
	require.Equal(t, model.PreflightStatusSupported, statusByName["encoder:h264_nvenc"].Status)
	require.Equal(t, model.PreflightStatusDeclaredButFailed, statusByName["encoder:av1_amf"].Status)
	require.Equal(t, ReasonHardwareFeatureUnsupported, statusByName["encoder:av1_amf"].FailureReason)

	// 2. Cache hit on identical auto run.
	cached, err := runner.Run(t.Context(), Options{
		Installation:     inst,
		CacheDir:         cacheDir,
		HardwareOverride: hw,
	})
	require.NoError(t, err)
	require.True(t, cached.CacheHit)

	// 3. Targeted single --codec (image encoder png).
	singleRes, err := runner.Run(t.Context(), Options{
		Installation:     inst,
		Codec:            "png",
		NoCache:          true,
		HardwareOverride: hw,
	})
	require.NoError(t, err)
	require.Equal(t, "targeted", singleRes.Scope)
	require.Len(t, singleRes.Checks, 1)
	require.Equal(t, "image", singleRes.Checks[0].MediaType)
	require.Equal(t, model.PreflightStatusSupported, singleRes.Checks[0].Status)
	require.NotContains(t, singleRes.Checks[0].CommandLine, "-pix_fmt yuv420p")

	// 4. Targeted multiple --codecs (video + audio + image + subtitle + undeclared).
	multiRes, err := runner.Run(t.Context(), Options{
		Installation:     inst,
		Codecs:           []string{"h264_nvenc", "aac", "png", "mov_text", "nonexistent_enc"},
		NoCache:          true,
		HardwareOverride: hw,
	})
	require.NoError(t, err)
	require.Len(t, multiRes.Checks, 5)
	mediaByEnc := map[string]string{}
	statusByEnc := map[string]string{}
	for _, c := range multiRes.Checks {
		mediaByEnc[c.Name] = c.MediaType
		statusByEnc[c.Name] = c.Status
	}
	require.Equal(t, "video", mediaByEnc["h264_nvenc"])
	require.Equal(t, "audio", mediaByEnc["aac"])
	require.Equal(t, "image", mediaByEnc["png"])
	require.Equal(t, "subtitle", mediaByEnc["mov_text"])
	require.Equal(t, model.PreflightStatusSupported, statusByEnc["mov_text"])
	require.Equal(t, model.PreflightStatusNotDeclared, statusByEnc["nonexistent_enc"])

	// 5. Format probe with '+' combo and separate encoders (--format mp4 --codecs flv+aac,libx264,png).
	fmtRes, err := runner.Run(t.Context(), Options{
		Installation:     inst,
		Format:           "mp4",
		Codecs:           []string{"flv+aac", "libx264", "png"},
		NoCache:          true,
		HardwareOverride: hw,
	})
	require.NoError(t, err)
	require.Equal(t, "format", fmtRes.Scope)
	require.Len(t, fmtRes.FormatProbes, 3)
	require.Equal(t, []string{"flv", "aac"}, fmtRes.FormatProbes[0].Encoders)
	require.Equal(t, []string{"video", "audio"}, fmtRes.FormatProbes[0].MediaTypes)
	require.Equal(t, model.PreflightStatusDeclaredButFailed, fmtRes.FormatProbes[0].Status)
	require.Equal(t, ReasonFormatIncompatible, fmtRes.FormatProbes[0].FailureReason)
	require.Equal(t, model.PreflightStatusSupported, fmtRes.FormatProbes[1].Status)
	require.Equal(t, model.PreflightStatusSupported, fmtRes.FormatProbes[2].Status)

	// 6. Format probe without encoders dynamically samples from declared catalog (zero hardcoded list).
	dynFmtRes, err := runner.Run(t.Context(), Options{
		Installation:     inst,
		Format:           "image2",
		NoCache:          true,
		HardwareOverride: hw,
	})
	require.NoError(t, err)
	require.Equal(t, "format", dynFmtRes.Scope)
	require.NotEmpty(t, dynFmtRes.FormatProbes)
	require.Equal(t, "png", dynFmtRes.FormatProbes[0].Encoders[0])
	require.Contains(t, dynFmtRes.FormatProbes[0].CommandLine, "-update 1")

	// 7. Targeted decoder + filter probe.
	tgtRes, err := runner.Run(t.Context(), Options{
		Installation:     inst,
		Decoders:         []string{"h264_cuvid"},
		Filters:          []string{"bwdif_cuda", "yadif"},
		NoCache:          true,
		HardwareOverride: hw,
	})
	require.NoError(t, err)
	require.Equal(t, "targeted", tgtRes.Scope)
	require.Len(t, tgtRes.Checks, 3)
	for _, c := range tgtRes.Checks {
		require.Equal(t, model.PreflightStatusSupported, c.Status)
	}
}
