package preflight_test

import (
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/core/contracts"
	apperrors "github.com/FroyoCatqwq/OneMoreFFmpeg/internal/core/errors"
	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/core/model"
	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/feature/capabilities"
	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/feature/preflight"
	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/testutil"
)

func TestRecommendationRulesCompile(t *testing.T) {
	require.NoError(t, preflight.ValidateRecommendationRules())
}

func TestValidateOptions(t *testing.T) {
	require.NoError(t, preflight.ValidateOptions(preflight.Options{
		Scope:        "auto",
		Prefer:       "balanced",
		Encoders:     []string{"h264_nvenc", "libx264"},
		Muxer:        "mp4",
		AudioEncoder: "aac",
		Codecs:       []string{"h264", "hevc"},
	}))

	for _, tc := range []struct {
		name string
		opts preflight.Options
	}{
		{"invalid scope", preflight.Options{Scope: "bogus"}},
		{"invalid prefer", preflight.Options{Prefer: "turbo"}},
		{"unsafe encoder", preflight.Options{Encoders: []string{"libx264;rm -rf /"}}},
		{"unsafe muxer", preflight.Options{Muxer: "../mp4"}},
		{"unsafe filter", preflight.Options{Filters: []string{"scale=640:480"}}},
		{"audio-encoder without muxer", preflight.Options{AudioEncoder: "aac"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			require.Error(t, preflight.ValidateOptions(tc.opts))
		})
	}
}

func TestClassifyFailureMatrix(t *testing.T) {
	inaccessible := false
	hwAMDOnly := &model.HardwareData{
		Host: model.HardwareHost{OS: "windows", Arch: "amd64"},
		GPUs: []model.GPUAdapter{{Name: "AMD Radeon 610M", Vendor: "amd", Kind: "integrated"}},
		Runtimes: []model.RuntimeProbe{
			{Name: "cuda", Library: "nvcuda.dll", Available: false},
		},
	}
	hwLinuxNoPerm := &model.HardwareData{
		Host: model.HardwareHost{OS: "linux", Arch: "amd64"},
		GPUs: []model.GPUAdapter{{
			Name:       "AMD Radeon",
			Vendor:     "amd",
			Kind:       "integrated",
			RenderNode: "/dev/dri/renderD128",
			Accessible: &inaccessible,
			AccessNote: "add user to video/render group",
		}},
	}

	cases := []struct {
		name    string
		kind    string
		target  string
		backend string
		stderr  string
		runErr  error
		hw      *model.HardwareData
		want    string
	}{
		{
			name:   "timeout",
			kind:   "encoder",
			target: "h264_nvenc",
			runErr: apperrors.New(apperrors.E1006, "process timeout"),
			want:   preflight.ReasonTimeout,
		},
		{
			name:    "muxer incompatible",
			kind:    "muxer_codec",
			target:  "mp4:flv1",
			backend: "cpu",
			stderr:  "[mp4] Could not find tag for codec flv1 in stream #0, codec not currently supported in container",
			want:    preflight.ReasonMuxerIncompatible,
		},
		{
			name:    "permission denied via hardware probe",
			kind:    "hwaccel",
			target:  "vaapi",
			backend: "vaapi",
			stderr:  "Failed to initialise VAAPI connection: -1",
			hw:      hwLinuxNoPerm,
			want:    preflight.ReasonPermissionDenied,
		},
		{
			name:    "driver version unsupported",
			kind:    "encoder",
			target:  "h264_nvenc",
			backend: "nvenc",
			stderr:  "Driver does not support the required nvenc API version. Required: 12.2 Found: 11.1",
			want:    preflight.ReasonDriverVersionUnsupported,
		},
		{
			name:    "missing runtime",
			kind:    "encoder",
			target:  "h264_nvenc",
			backend: "nvenc",
			stderr:  "Cannot load libcuda.so.1",
			hw:      hwAMDOnly,
			want:    preflight.ReasonMissingRuntime,
		},
		{
			name:    "hardware feature unsupported on active GPU",
			kind:    "encoder",
			target:  "av1_amf",
			backend: "amf",
			stderr:  "[av1_amf] CreateComponent(AMFVideoEncoderHW_AV1) failed with error 30\nEncoder not found",
			hw:      hwAMDOnly,
			want:    preflight.ReasonHardwareFeatureUnsupported,
		},
		{
			name:    "no device for qsv",
			kind:    "encoder",
			target:  "h264_qsv",
			backend: "qsv",
			stderr:  "[h264_qsv] Error creating a MFX session: -9",
			hw:      hwAMDOnly,
			want:    preflight.ReasonNoDevice,
		},
		{
			name:    "pixel format mismatch",
			kind:    "encoder",
			target:  "libx264",
			backend: "cpu",
			stderr:  "Incompatible pixel format 'yuv444p10le' for codec 'libx264'",
			want:    preflight.ReasonPixelFormatMismatch,
		},
		{
			name:    "filter init failed",
			kind:    "filter",
			target:  "scale_cuda",
			backend: "cuda",
			stderr:  "Error initializing filter 'scale_cuda'",
			want:    preflight.ReasonFilterInitFailed,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			reason, hint := preflight.ClassifyFailure(tc.kind, tc.target, tc.backend, tc.stderr, tc.runErr, tc.hw)
			require.Equal(t, tc.want, reason)
			require.NotEmpty(t, hint)
		})
	}
}

func makeFakePreflightEnv(fake *testutil.FakeFFmpeg, failRules string) []string {
	env := []string{
		"OMF_FAKE_ASSERT_HIDE_BANNER=1",
		"OMF_FAKE_STDOUT_HWACCELS=Hardware acceleration methods:\ncuda\nd3d11va\nqsv\nvaapi\nvulkan\namf\n",
		"OMF_FAKE_STDOUT_ENCODERS=Encoders:\n ------\n V..... libx264              libx264 H.264\n V..... libx265              libx265 HEVC\n V..... libsvtav1            SVT-AV1\n V..... h264_nvenc           NVIDIA NVENC H.264\n V..... hevc_nvenc           NVIDIA NVENC HEVC\n V..... av1_nvenc            NVIDIA NVENC AV1\n V..... h264_amf             AMD AMF H.264\n V..... av1_amf              AMD AMF AV1\n V..... h264_qsv             Intel QSV H.264\n V..... flv                  FLV1\n A..... aac                  AAC\n A..... libmp3lame           MP3\n A..... libopus              Opus\n",
		"OMF_FAKE_STDOUT_DECODERS=Decoders:\n ------\n V..... h264                 H.264\n V..... h264_cuvid           Nvidia CUVID H264 decoder\n",
		"OMF_FAKE_STDOUT_FILTERS=Filters:\n ...\n .S. yadif             V->V       Deinterlace\n ... scale_cuda        V->V       GPU scale\n",
		"OMF_FAKE_STDOUT_MUXERS=File formats:\n  E mp4             MP4 (MPEG-4 Part 14)\n  E matroska        Matroska\n  E webm            WebM\n",
	}
	if failRules != "" {
		env = append(env, "OMF_FAKE_FAIL_CONTAINS="+failRules)
	}
	_ = fake
	return env
}

func testPreflightInstallation(fake *testutil.FakeFFmpeg) model.Installation {
	h := strings.Repeat("a", 64)
	return model.Installation{
		ID:                  "inst-preflight-test",
		RootDir:             fake.Dir,
		FFmpeg:              fake.FFmpegPath,
		FFprobe:             fake.FFprobePath,
		FFplay:              fake.FFplayPath,
		Sources:             []string{"explicit_dir"},
		Status:              "healthy",
		Version:             "n9.0.2",
		Fingerprint:         strings.Repeat("b", 64),
		VersionStdoutSHA256: h,
		LicenseStdoutSHA256: h,
		BinarySHA:           map[string]string{"ffmpeg": h},
	}
}

func TestPreflightAutoAndRecommendationsAndCache(t *testing.T) {
	fake := testutil.NewFakeFFmpeg(t)
	env := makeFakePreflightEnv(fake, strings.Join([]string{
		"av1_amf=CreateComponent(AMFVideoEncoderHW_AV1) failed with error 30",
		"h264_qsv=Error creating a MFX session: -9",
	}, ";;"))

	collector := capabilities.New()
	collector.Runner.Env = env
	runner := preflight.New()
	runner.Exec.Env = env
	runner.Collector = collector

	hw := &model.HardwareData{
		Schema:      model.HardwareSchema,
		CollectedAt: "2026-12-15T10:30:00Z",
		Host:        model.HardwareHost{OS: "windows", Arch: "amd64"},
		CPU: model.HardwareCPU{
			Vendor:        "AuthenticAMD",
			Brand:         "AMD Ryzen 9 7940HX",
			PhysicalCores: 16,
			LogicalCores:  32,
			SIMD:          []string{"SSE4.2", "AVX2", "AVX-512F"},
		},
		GPUs: []model.GPUAdapter{
			{Index: 0, Name: "NVIDIA GeForce RTX 4060", Vendor: "nvidia", Kind: "discrete", DedicatedVRAMMB: 8192},
			{Index: 1, Name: "AMD Radeon 610M", Vendor: "amd", Kind: "integrated", DedicatedVRAMMB: 512},
		},
		CandidateBackends: []string{"cuda", "nvenc", "d3d11va", "amf", "vulkan"},
	}

	cacheDir := t.TempDir()
	baseOpts := preflight.Options{
		Installation:     testPreflightInstallation(fake),
		Scope:            "auto",
		Prefer:           "balanced",
		CacheDir:         cacheDir,
		HardwareOverride: hw,
		Now:              func() time.Time { return time.Date(2026, 12, 15, 10, 30, 0, 0, time.UTC) },
	}

	res, err := runner.Run(t.Context(), baseOpts)
	require.NoError(t, err)
	require.Equal(t, model.PreflightSchema, res.Schema)
	require.True(t, res.Experimental)
	require.Equal(t, "auto", res.Scope)
	require.False(t, res.CacheHit)
	require.NoError(t, contracts.ValidateResult("preflight", res))

	// av1_amf was declared but failed with hardware_feature_unsupported.
	var av1AMF *model.PreflightCheck
	for i := range res.Checks {
		if res.Checks[i].Name == "av1_amf" {
			av1AMF = &res.Checks[i]
		}
	}
	require.NotNil(t, av1AMF)
	require.Equal(t, model.PreflightStatusDeclaredButFailed, av1AMF.Status)
	require.Equal(t, preflight.ReasonHardwareFeatureUnsupported, av1AMF.FailureReason)

	// Balanced preference picks verified NVENC over SW fallback, with CUDA decode.
	require.Len(t, res.Recommendations, 3)
	require.Equal(t, "h264", res.Recommendations[0].Codec)
	require.Equal(t, "hw-nvenc-h264", res.Recommendations[0].RuleID)
	require.Equal(t, "h264_nvenc", res.Recommendations[0].VideoEncoder)
	require.Equal(t, "cuda", res.Recommendations[0].DecodeHWAccel)
	require.Equal(t, "libx264", res.Recommendations[0].SoftwareFallback)
	require.NotEmpty(t, res.Recommendations[0].LowBitrateNote)

	// Second call hits cache cleanly.
	cached, err := runner.Run(t.Context(), baseOpts)
	require.NoError(t, err)
	require.True(t, cached.CacheHit)
	require.Equal(t, res.Fingerprint, cached.Fingerprint)

	// Quality preference switches to software libx264/libx265/libsvtav1 while keeping CUDA decode.
	qualOpts := baseOpts
	qualOpts.Prefer = "quality"
	qualOpts.NoCache = true
	qualRes, err := runner.Run(t.Context(), qualOpts)
	require.NoError(t, err)
	require.Equal(t, "sw-quality-x264", qualRes.Recommendations[0].RuleID)
	require.Equal(t, "libx264", qualRes.Recommendations[0].VideoEncoder)
	require.Equal(t, "cuda", qualRes.Recommendations[0].DecodeHWAccel)
	require.True(t, slices.Contains(qualRes.Recommendations[0].Alternatives, "h264_nvenc"))
}

func TestPreflightTargetedAndMuxerProbes(t *testing.T) {
	fake := testutil.NewFakeFFmpeg(t)
	env := makeFakePreflightEnv(fake, strings.Join([]string{
		"-c:v flv=Could not find tag for codec flv1 in stream #0, codec not currently supported in container",
		"h264_qsv=Error creating a MFX session: -9",
	}, ";;"))

	collector := capabilities.New()
	collector.Runner.Env = env
	runner := preflight.New()
	runner.Exec.Env = env
	runner.Collector = collector

	// Targeted: mix of supported, declared_but_failed, and not_declared.
	targeted, err := runner.Run(t.Context(), preflight.Options{
		Installation: testPreflightInstallation(fake),
		Encoders:     []string{"libx264", "h264_qsv", "nonexistent_enc"},
		Filters:      []string{"yadif"},
		NoCache:      true,
		SkipHardware: true,
	})
	require.NoError(t, err)
	require.Equal(t, "targeted", targeted.Scope)
	require.Equal(t, 4, targeted.Summary.Total)
	require.Equal(t, 2, targeted.Summary.Supported)
	require.Equal(t, 1, targeted.Summary.DeclaredButFailed)
	require.Equal(t, 1, targeted.Summary.NotDeclared)
	require.NoError(t, contracts.ValidateResult("preflight", targeted))

	// Muxer x Codec targeted failure: mp4 + flv + aac.
	muxFail, err := runner.Run(t.Context(), preflight.Options{
		Installation: testPreflightInstallation(fake),
		Muxer:        "mp4",
		Encoders:     []string{"flv"},
		AudioEncoder: "aac",
		NoCache:      true,
		SkipHardware: true,
	})
	require.NoError(t, err)
	require.Equal(t, "muxer", muxFail.Scope)
	require.Len(t, muxFail.MuxerProbes, 1)
	require.Equal(t, model.PreflightStatusDeclaredButFailed, muxFail.MuxerProbes[0].Status)
	require.Equal(t, preflight.ReasonMuxerIncompatible, muxFail.MuxerProbes[0].FailureReason)
	require.NoError(t, contracts.ValidateResult("preflight", muxFail))

	// Muxer x Codec common matrix: deduplicates by CodecID and reports both supported and failed/not_declared.
	muxCommon, err := runner.Run(t.Context(), preflight.Options{
		Installation: testPreflightInstallation(fake),
		Muxer:        "mp4",
		Codecs:       []string{"common"},
		NoCache:      true,
		SkipHardware: true,
	})
	require.NoError(t, err)
	require.Equal(t, "muxer", muxCommon.Scope)
	require.GreaterOrEqual(t, len(muxCommon.MuxerProbes), 8)
	require.NoError(t, contracts.ValidateResult("preflight", muxCommon))
}
