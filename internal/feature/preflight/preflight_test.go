package preflight

import (
	"testing"
	"time"

	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/core/model"
	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/testutil"
	"github.com/stretchr/testify/require"
)

func TestValidateOptions(t *testing.T) {
	// Bare preflight defaults to scope=auto; bare --format still requires explicit encoders or --all.
	require.NoError(t, ValidateOptions(Options{}))
	require.NoError(t, ValidateOptions(Options{Scope: "auto"}))
	require.Equal(t, "auto", resolveEffectiveScope(Options{}))
	require.Equal(t, "auto", resolveEffectiveScope(Options{Scope: "auto"}))
	require.Error(t, ValidateOptions(Options{Format: "mp4"}))
	require.Error(t, ValidateOptions(Options{Format: "webp"}))

	// Valid explicit invocations.
	require.NoError(t, ValidateOptions(Options{All: true}))
	require.NoError(t, ValidateOptions(Options{All: true, MediaTypes: []string{"video", "audio"}}))
	require.NoError(t, ValidateOptions(Options{Scope: "hardware", Codec: "h264_nvenc"}))
	require.NoError(t, ValidateOptions(Options{Codecs: []string{"h264_nvenc", "hevc_qsv", "aac", "png"}}))
	require.NoError(t, ValidateOptions(Options{Format: "mp4", Codecs: []string{"flv+aac", "libx264"}}))
	require.NoError(t, ValidateOptions(Options{Format: "mp4", All: true}))
	require.NoError(t, ValidateOptions(Options{Format: "jpg", Codec: "mjpeg"}))
	require.NoError(t, ValidateOptions(Options{Format: "png", All: true}))

	require.Error(t, ValidateOptions(Options{Scope: "bogus"}))
	require.Error(t, ValidateOptions(Options{All: true, MediaTypes: []string{"invalid"}}))
	// --codec strictly accepts a single encoder (no commas or '+' combos).
	require.Error(t, ValidateOptions(Options{Codec: "h264_nvenc,hevc_nvenc"}))
	require.Error(t, ValidateOptions(Options{Codec: "flv+aac", Format: "mp4"}))
	require.Error(t, ValidateOptions(Options{Codec: "bad;cmd"}))
	// '+' combinations require --format.
	require.Error(t, ValidateOptions(Options{Codecs: []string{"flv+aac"}}))
	require.Error(t, ValidateOptions(Options{Format: "mp4", Codecs: []string{"flv+"}}))
	require.Error(t, ValidateOptions(Options{Format: "../mp4", All: true}))
}

func TestDynamicCatalogMetadataParsing(t *testing.T) {
	cat := declaredCatalog{
		encoders: map[string]model.CapabilityEntry{
			"h264_nvenc": {Name: "h264_nvenc", Flags: "V....D", Description: "NVIDIA NVENC H.264 encoder (codec h264)"},
			"libx264":    {Name: "libx264", Flags: "VFS..D", Description: "libx264 H.264 / AVC (codec h264)"},
			"aac":        {Name: "aac", Flags: "A....D", Description: "AAC (Advanced Audio Coding)"},
			"png":        {Name: "png", Flags: "VF...D", Description: "PNG (Portable Network Graphics) image"},
			"gif":        {Name: "gif", Flags: "V....D", Description: "GIF (Graphics Interchange Format)"},
			"libwebp":    {Name: "libwebp", Flags: "V....D", Description: "libwebp WebP image (codec webp)"},
			"mov_text":   {Name: "mov_text", Flags: "S.....", Description: "3GPP Timed Text subtitle"},
			"vorbis":     {Name: "vorbis", Flags: "A..X.D", Description: "Vorbis"},
		},
	}

	require.Equal(t, "video", cat.encoderMediaType("h264_nvenc"))
	require.Equal(t, "audio", cat.encoderMediaType("aac"))
	require.Equal(t, "image", cat.encoderMediaType("png"))
	require.Equal(t, "image", cat.encoderMediaType("gif"))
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

	defs := parseMuxerDefaults("Muxer webm [WebM]:\n  Common extensions: webm.\n  Mime type: video/webm.\n  Default video codec: vp9.\n  Default audio codec: opus.\n  Default subtitle codec: webvtt.\n")
	require.Equal(t, "video/webm", defs.MimeType)
	require.Equal(t, "vp9", defs.DefaultVideo)
	require.Equal(t, "opus", defs.DefaultAudio)
	require.Equal(t, "webvtt", defs.DefaultSubtitle)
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

	reason, _ = ClassifyFailure("format_codec", "webp:png", "cpu", "[webp @ 0x1] webp muxer supports only codec webp for type video", nil, nil)
	require.Equal(t, ReasonFormatIncompatible, reason)

	reason, _ = ClassifyFailure("encoder", "h264_nvenc", "nvenc", "Cannot load nvcuda.dll", nil, nil)
	require.Equal(t, ReasonMissingRuntime, reason)

	// Regression: AlmaLinux 8 without NVIDIA drivers emits both "Cannot load libcuda.so.1"
	// and AVERROR(EPERM) ("Operation not permitted"); must classify as missing_runtime,
	// never permission_denied.
	hwNoCUDA := &model.HardwareData{
		Runtimes: []model.RuntimeProbe{{Name: "cuda", Library: "libcuda.so.1", Available: false}},
	}
	reason, hint = ClassifyFailure("hwaccel", "cuda", "cuda",
		"[CUDA @ 0x1] Cannot load libcuda.so.1\n[CUDA @ 0x1] Could not dynamically load CUDA\nDevice creation failed: -1.\nFailed to set value 'cuda' for option 'init_hw_device': Operation not permitted",
		nil, hwNoCUDA)
	require.Equal(t, ReasonMissingRuntime, reason)
	require.Contains(t, hint, "libcuda.so.1")

	reason, hint = ClassifyFailure("encoder", "h264_nvenc", "nvenc",
		"[h264_nvenc @ 0x1] Cannot load libcuda.so.1\n[vf#0:0 @ 0x1] Error sending frames to consumers: Operation not permitted",
		nil, hwNoCUDA)
	require.Equal(t, ReasonMissingRuntime, reason)
	require.Contains(t, hint, "libcuda.so.1")

	reason, _ = ClassifyFailure("encoder", "h263_v4l2m2m", "v4l2m2m",
		"[h263_v4l2m2m @ 0x1] Could not find a valid device\n[h263_v4l2m2m @ 0x1] can't configure encoder",
		nil, nil)
	require.Equal(t, ReasonNoDevice, reason)

	reason, _ = ClassifyFailure("filter", "bwdif_cuda", "cuda", "Error initializing filter 'bwdif_cuda'", nil, nil)
	require.Equal(t, ReasonFilterInitFailed, reason)

	reason, hint = ClassifyFailure("encoder", "av1_vulkan", "vulkan",
		"WARNING: lavapipe is not a conformant vulkan implementation, testing use only.\nImpossible to convert between the formats supported by the filter 'Parsed_format_0' and the filter 'auto_scale_1'\nTask finished with error: Function not implemented",
		nil, nil)
	require.Equal(t, ReasonHardwareFeatureUnsupported, reason)
	require.Contains(t, hint, "lavapipe")
}

func TestRunnerAllAdaptiveFormatsAndMediaFiltering(t *testing.T) {
	fake := testutil.NewFakeFFmpeg(t)
	t.Setenv("OMF_FAKE_ASSERT_HIDE_BANNER", "1")
	t.Setenv("OMF_FAKE_STDOUT_HWACCELS", "Hardware acceleration methods:\ncuda\nd3d11va\nvulkan\n")
	t.Setenv("OMF_FAKE_STDOUT_ENCODERS", "Encoders:\n ------\n V..... libx264  libx264 H.264 (codec h264)\n V..... libx265  libx265 H.265 (codec hevc)\n V..... h261  H.261\n V..... mpeg1video  MPEG-1 video\n V..... h264_nvenc  NVIDIA NVENC H.264 encoder (codec h264)\n V..... av1_amf  AMD AMF AV1 encoder (codec av1)\n V..... flv  FLV / Sorenson Spark (codec flv1)\n V..... mjpeg  MJPEG (Motion JPEG)\n V..... png  PNG (Portable Network Graphics) image\n V..... libwebp  libwebp WebP image (codec webp)\n A..... aac  AAC (Advanced Audio Coding)\n A..... mp2  MP2 (MPEG audio layer 2)\n S..... mov_text  3GPP Timed Text subtitle\n S..... dvdsub  DVD subtitles\n A..X.. vorbis  Vorbis\n")
	t.Setenv("OMF_FAKE_STDOUT_DECODERS", "Decoders:\n ------\n V..... h264_cuvid  Nvidia CUVID H264 decoder (codec h264)\n")
	t.Setenv("OMF_FAKE_STDOUT_FILTERS", "Filters:\n ...\n ... bwdif_cuda        V->V       Deinterlace CUDA\n ... yadif             V->V       Deinterlace CPU\n")
	t.Setenv("OMF_FAKE_STDOUT_MUXERS", "File formats:\n  E mp4  MP4 (MPEG-4 Part 14)\n  E matroska  Matroska\n  E image2  image2 sequence\n  E webp  WebP\n  E mp3  MP3 (MPEG audio layer 3)\n  E srt  SubRip subtitle\n")
	t.Setenv("OMF_FAKE_STDOUT_HELP_MUXER_IMAGE2", "Muxer image2 [image2 sequence]:\n    Common extensions: bmp,jpg,jpeg,png,tiff.\n    Default video codec: mjpeg.\n")
	t.Setenv("OMF_FAKE_STDOUT_HELP_MUXER_WEBP", "Muxer webp [WebP]:\n    Common extensions: webp.\n    Default video codec: webp.\n")
	t.Setenv("OMF_FAKE_STDOUT_HELP_MUXER_MP3", "Muxer mp3 [MP3 (MPEG audio layer 3)]:\n    Common extensions: mp3.\n    Mime type: audio/mpeg.\n    Default video codec: png.\n    Default audio codec: mp3.\n")
	t.Setenv("OMF_FAKE_STDOUT_HELP_MUXER_SRT", "Muxer srt [SubRip subtitle]:\n    Common extensions: srt.\n    Mime type: application/x-subrip.\n    Default subtitle codec: subrip.\n")
	t.Setenv("OMF_FAKE_STDOUT_HELP_MUXER_MP4", "Muxer mp4 [MP4 (MPEG-4 Part 14)]:\n    Common extensions: mp4.\n    Mime type: video/mp4.\n    Default video codec: h264.\n    Default audio codec: aac.\n")
	t.Setenv("OMF_FAKE_FAIL_CONTAINS", "av1_amf=CreateComponent(AMFVideoEncoderHW_AV1) failed with error 30;;-c:v flv -t 0.4 -c:a aac=Could not find tag for codec flv1 in stream #0, codec not currently supported in container;;-c:v png -f webp=webp muxer supports only codec webp for type video;;-c:v mjpeg -f webp=webp muxer supports only codec webp for type video")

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

	// 1. --all probes ALL declared non-experimental encoders (video+audio+image+subtitle) + hwaccels.
	data, err := runner.Run(t.Context(), Options{
		Installation:     inst,
		All:              true,
		CacheDir:         cacheDir,
		HardwareOverride: hw,
		Now:              func() time.Time { return time.Date(2026, 12, 15, 12, 0, 0, 0, time.UTC) },
	})
	require.NoError(t, err)
	require.Equal(t, model.PreflightSchema, data.Schema)
	require.Equal(t, "all", data.Scope)
	require.False(t, data.CacheHit)

	byKey := map[string]model.PreflightCheck{}
	for _, c := range data.Checks {
		byKey[c.Kind+":"+c.Name] = c
	}
	require.Equal(t, model.PreflightStatusSupported, byKey["hwaccel:cuda"].Status)
	require.Equal(t, model.PreflightStatusSupported, byKey["encoder:h261"].Status)
	require.Contains(t, byKey["encoder:h261"].CommandLine, "352x288")
	require.Contains(t, byKey["encoder:h261"].CommandLine, "-frames:v 10")
	require.Contains(t, byKey["encoder:h261"].Hint, "352x288")
	require.Equal(t, model.PreflightStatusSupported, byKey["encoder:mpeg1video"].Status)
	require.Contains(t, byKey["encoder:mpeg1video"].CommandLine, "rate=25")
	require.Equal(t, model.PreflightStatusSupported, byKey["encoder:dvdsub"].Status)
	require.Contains(t, byKey["encoder:dvdsub"].CommandLine, "sample.sup")
	require.Equal(t, model.PreflightStatusSupported, byKey["encoder:png"].Status)
	require.Contains(t, byKey["encoder:png"].CommandLine, "-frames:v 1")
	require.Equal(t, model.PreflightStatusSupported, byKey["encoder:aac"].Status)
	require.Contains(t, byKey["encoder:aac"].CommandLine, "-t 0.4")
	require.NotContains(t, byKey, "encoder:vorbis", "experimental encoders excluded from --all")
	require.Equal(t, model.PreflightStatusDeclaredButFailed, byKey["encoder:av1_amf"].Status)

	// 2. Cache hit on identical --all run.
	cached, err := runner.Run(t.Context(), Options{
		Installation:     inst,
		All:              true,
		CacheDir:         cacheDir,
		HardwareOverride: hw,
	})
	require.NoError(t, err)
	require.True(t, cached.CacheHit)

	// 3. --format webp --all only tests image encoders (never video/audio/subtitle).
	webpRes, err := runner.Run(t.Context(), Options{
		Installation:     inst,
		Format:           "webp",
		All:              true,
		NoCache:          true,
		HardwareOverride: hw,
	})
	require.NoError(t, err)
	require.Equal(t, "format", webpRes.Scope)
	require.NotEmpty(t, webpRes.FormatProbes)
	for _, fp := range webpRes.FormatProbes {
		require.Equal(t, []string{"image"}, fp.MediaTypes, "webp --all must only probe image encoders, got %v", fp.Encoders)
	}

	// 4. --format mp3 --all tests audio + cover-art image encoders (because FFmpeg mp3 declares Default video codec: png); --format srt --all only tests subtitle encoders.
	mp3Res, err := runner.Run(t.Context(), Options{
		Installation:     inst,
		Format:           "mp3",
		All:              true,
		NoCache:          true,
		HardwareOverride: hw,
	})
	require.NoError(t, err)
	require.NotEmpty(t, mp3Res.FormatProbes)
	hasMP3Audio, hasMP3Image := false, false
	for _, fp := range mp3Res.FormatProbes {
		require.Len(t, fp.MediaTypes, 1)
		require.Contains(t, []string{"audio", "image"}, fp.MediaTypes[0])
		if fp.MediaTypes[0] == "audio" {
			hasMP3Audio = true
		}
		if fp.MediaTypes[0] == "image" {
			hasMP3Image = true
		}
	}
	require.True(t, hasMP3Audio, "mp3 --all must probe audio encoders")
	require.True(t, hasMP3Image, "mp3 --all must probe cover-art image encoders")

	srtRes, err := runner.Run(t.Context(), Options{
		Installation:     inst,
		Format:           "srt",
		All:              true,
		NoCache:          true,
		HardwareOverride: hw,
	})
	require.NoError(t, err)
	require.NotEmpty(t, srtRes.FormatProbes)
	for _, fp := range srtRes.FormatProbes {
		require.Equal(t, []string{"subtitle"}, fp.MediaTypes)
	}

	// 5. Image extension formats (--format jpg / --format png) resolve via image2 and enforce codec family matching.
	jpgRes, err := runner.Run(t.Context(), Options{
		Installation:     inst,
		Format:           "jpg",
		All:              true,
		NoCache:          true,
		HardwareOverride: hw,
	})
	require.NoError(t, err)
	jpgByEnc := map[string]model.PreflightFormatProbe{}
	for _, fp := range jpgRes.FormatProbes {
		jpgByEnc[fp.Encoders[0]] = fp
	}
	require.Equal(t, model.PreflightStatusSupported, jpgByEnc["mjpeg"].Status)
	require.Contains(t, jpgByEnc["mjpeg"].CommandLine, "-update 1")
	require.Contains(t, jpgByEnc["mjpeg"].CommandLine, ".jpg")
	require.Equal(t, model.PreflightStatusDeclaredButFailed, jpgByEnc["png"].Status)
	require.Equal(t, ReasonFormatIncompatible, jpgByEnc["png"].FailureReason)

	pngRes, err := runner.Run(t.Context(), Options{
		Installation:     inst,
		Format:           "png",
		Codec:            "png",
		NoCache:          true,
		HardwareOverride: hw,
	})
	require.NoError(t, err)
	require.Len(t, pngRes.FormatProbes, 1)
	require.Equal(t, model.PreflightStatusSupported, pngRes.FormatProbes[0].Status)
	require.Contains(t, pngRes.FormatProbes[0].Hint, "image2")

	// 6. --format mp4 --all --media-type video,audio filters cleanly.
	mp4VA, err := runner.Run(t.Context(), Options{
		Installation:     inst,
		Format:           "mp4",
		All:              true,
		MediaTypes:       []string{"video", "audio"},
		NoCache:          true,
		HardwareOverride: hw,
	})
	require.NoError(t, err)
	require.NotEmpty(t, mp4VA.FormatProbes)
	for _, fp := range mp4VA.FormatProbes {
		require.NotEqual(t, "image", fp.MediaTypes[0])
		require.NotEqual(t, "subtitle", fp.MediaTypes[0])
	}

	// 7. Container extension alias (--format mkv -> matroska) and '+' multi-stream combo.
	mkvRes, err := runner.Run(t.Context(), Options{
		Installation:     inst,
		Format:           "mkv",
		Codecs:           []string{"mpeg1video+mp2"},
		NoCache:          true,
		HardwareOverride: hw,
	})
	require.NoError(t, err)
	require.Len(t, mkvRes.FormatProbes, 1)
	require.Equal(t, model.PreflightStatusSupported, mkvRes.FormatProbes[0].Status)
	require.Contains(t, mkvRes.FormatProbes[0].CommandLine, "-f matroska")
	require.Contains(t, mkvRes.FormatProbes[0].CommandLine, "-frames:v 10")
	require.Contains(t, mkvRes.FormatProbes[0].CommandLine, "-t 0.4")

	// 8. Companion audio+subtitle auto-muxing on mp4 single video encoder probe + --verify-play.
	mp4Auto, err := runner.Run(t.Context(), Options{
		Installation:     inst,
		Format:           "mp4",
		Codec:            "libx264",
		VerifyPlay:       true,
		NoCache:          true,
		HardwareOverride: hw,
	})
	require.NoError(t, err)
	require.Len(t, mp4Auto.FormatProbes, 1)
	require.Equal(t, model.PreflightStatusSupported, mp4Auto.FormatProbes[0].Status)
	require.Contains(t, mp4Auto.FormatProbes[0].CommandLine, "-c:a aac")
	require.Contains(t, mp4Auto.FormatProbes[0].CommandLine, "-c:s mov_text")
}
