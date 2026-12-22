package preflight

import (
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/core/model"
	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/testutil"
)

func TestPreflightDefaultAutoScope(t *testing.T) {
	fake := testutil.NewFakeFFmpeg(t)
	t.Setenv("OMF_FAKE_STDOUT_HWACCELS", "Hardware acceleration methods:\ncuda\nd3d11va\n")
	t.Setenv("OMF_FAKE_STDOUT_ENCODERS", "Encoders:\n ------\n V..... libx264  libx264 H.264 (codec h264)\n V..... libx265  libx265 H.265 (codec hevc)\n V..... h264_nvenc  NVIDIA NVENC H.264 (codec h264)\n V..... mpeg1video  MPEG-1 video\n A..... aac  AAC\n A..... libopus  Opus\n V..... png  PNG image\n")

	inst := model.Installation{
		ID:      "inst-auto-scope",
		FFmpeg:  fake.FFmpegPath,
		FFprobe: fake.FFprobePath,
		Status:  "usable",
	}

	r := New()
	cacheDir := t.TempDir()

	// 1. Bare options default to scope=auto (hardware + software baseline, excluding non-baseline mpeg1video).
	data, err := r.Run(t.Context(), Options{
		Installation: inst,
		CacheDir:     cacheDir,
		SkipHardware: true,
	})
	require.NoError(t, err)
	require.Equal(t, "auto", data.Scope)
	require.False(t, data.CacheHit)

	names := map[string]string{}
	for _, c := range data.Checks {
		names[c.Kind+":"+c.Name] = c.Status
	}
	require.Equal(t, model.PreflightStatusSupported, names["hwaccel:cuda"])
	require.Equal(t, model.PreflightStatusSupported, names["hwaccel:d3d11va"])
	require.Equal(t, model.PreflightStatusSupported, names["encoder:h264_nvenc"])
	require.Equal(t, model.PreflightStatusSupported, names["encoder:libx264"])
	require.Equal(t, model.PreflightStatusSupported, names["encoder:libx265"])
	require.Equal(t, model.PreflightStatusSupported, names["encoder:aac"])
	require.Equal(t, model.PreflightStatusSupported, names["encoder:libopus"])
	require.Equal(t, model.PreflightStatusSupported, names["encoder:png"])
	require.NotContains(t, names, "encoder:mpeg1video")

	// 2. Explicit Scope:"auto" hits the exact same cache key as bare options.
	cached, err := r.Run(t.Context(), Options{
		Installation: inst,
		Scope:        "auto",
		CacheDir:     cacheDir,
		SkipHardware: true,
	})
	require.NoError(t, err)
	require.Equal(t, "auto", cached.Scope)
	require.True(t, cached.CacheHit)

	// 3. --media-type video filters scope=auto to video encoders only.
	vidOnly, err := r.Run(t.Context(), Options{
		Installation: inst,
		Scope:        "auto",
		MediaTypes:   []string{"video"},
		NoCache:      true,
		SkipHardware: true,
	})
	require.NoError(t, err)
	require.Equal(t, "auto", vidOnly.Scope)
	for _, c := range vidOnly.Checks {
		require.Equal(t, "encoder", c.Kind)
		require.Equal(t, "video", c.MediaType)
	}
}

func TestPreflightAutoScopeMinimalBuildFallback(t *testing.T) {
	fake := testutil.NewFakeFFmpeg(t)
	t.Setenv("OMF_FAKE_STDOUT_HWACCELS", "Hardware acceleration methods:\n")
	t.Setenv("OMF_FAKE_STDOUT_ENCODERS", "Encoders:\n ------\n V..... mpeg1video  MPEG-1 video\n A..... mp2  MP2\n")

	inst := model.Installation{
		ID:      "inst-auto-minimal",
		FFmpeg:  fake.FFmpegPath,
		FFprobe: fake.FFprobePath,
		Status:  "usable",
	}

	r := New()
	data, err := r.Run(t.Context(), Options{
		Installation: inst,
		NoCache:      true,
		SkipHardware: true,
	})
	require.NoError(t, err)
	require.Equal(t, "auto", data.Scope)
	require.GreaterOrEqual(t, len(data.Checks), 2)
}
