package model_test

import (
	"testing"

	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/core/model"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestClassifyCapabilityHardwareAndUsableStatus(t *testing.T) {
	t.Parallel()

	cases := []struct {
		kind  string
		name  string
		flags string
		want  model.CapabilityHardwareClass
		ptr   *bool
	}{
		{"hwaccels", "cuda", "", model.HardwareClassHardware, new(true)},
		{"encoders", "h264_nvenc", "Video", model.HardwareClassHardware, new(true)},
		{"encoders", "h264_mf", "Video", model.HardwareClassHardware, new(true)},
		{"encoders", "h264_omx", "Video", model.HardwareClassHardware, new(true)},
		{"encoders", "libx264", "Video", model.HardwareClassSoftware, new(false)},
		{"decoders", "h264_cuvid", "Video", model.HardwareClassHardware, new(true)},
		{"decoders", "aac", "Audio", model.HardwareClassSoftware, new(false)},
		{"filters", "scale_cuda", "Timeline support", model.HardwareClassHardware, new(true)},
		{"filters", "tonemap_opencl", "", model.HardwareClassHardware, new(true)},
		{"filters", "hwupload", "", model.HardwareClassHardware, new(true)},
		{"filters", "hwupload_cuda", "", model.HardwareClassHardware, new(true)},
		{"filters", "hwdownload", "", model.HardwareClassHardware, new(true)},
		{"filters", "hwmap", "", model.HardwareClassHardware, new(true)},
		{"filters", "scale", "Timeline support", model.HardwareClassSoftware, new(false)},
		{"filters", "hqdn3d", "Timeline support, Slice threading", model.HardwareClassSoftware, new(false)},
		{"pixel_formats", "cuda", "Hardware accelerated format", model.HardwareClassHardware, new(true)},
		{"pixel_formats", "vaapi", "..H..", model.HardwareClassHardware, new(true)},
		{"pixel_formats", "yuv420p", "Supported input format, Supported output format", model.HardwareClassSoftware, new(false)},
		{"formats", "mp4", "Muxing supported", model.HardwareClassNone, nil},
		{"protocols", "https", "Input, Output", model.HardwareClassNone, nil},
		{"bsfs", "h264_mp4toannexb", "", model.HardwareClassNone, nil},
		{"sample_formats", "fltp", "", model.HardwareClassNone, nil},
		{"channel_layouts", "5.1", "", model.HardwareClassNone, nil},
	}

	for _, tc := range cases {
		got := model.ClassifyCapabilityHardware(tc.kind, tc.name, tc.flags)
		assert.Equal(t, tc.want, got, "kind=%s name=%s flags=%q", tc.kind, tc.name, tc.flags)
		assert.NoError(t, got.Validate())
		if tc.ptr == nil {
			assert.Nil(t, got.BoolPtr(), "kind=%s name=%s", tc.kind, tc.name)
		} else {
			require.NotNil(t, got.BoolPtr(), "kind=%s name=%s", tc.kind, tc.name)
			assert.Equal(t, *tc.ptr, *got.BoolPtr(), "kind=%s name=%s", tc.kind, tc.name)
		}
	}

	// Ensure unrelated capital 'H' in decoded flags never triggers false-positive hardware classification.
	assert.Equal(t, model.HardwareClassNone, model.ClassifyCapabilityHardware("formats", "flv", "High-profile muxer"))
	assert.Error(t, model.CapabilityHardwareClass("unsupported").Validate())

	// IsUsableStatus accepts healthy/degraded and rejects unusable/unknown/empty.
	assert.True(t, model.IsUsableStatus("healthy"))
	assert.True(t, model.IsUsableStatus("degraded"))
	assert.True(t, model.IsUsableStatus("DEGRADED"))
	assert.False(t, model.IsUsableStatus("unusable"))
	assert.False(t, model.IsUsableStatus("unknown"))
	assert.False(t, model.IsUsableStatus(""))
}

func TestExplainCapabilityEntryStructuredAttributes(t *testing.T) {
	t.Parallel()

	// 1. pixel_formats (software + hardware frame)
	pxExp, pxAttr := model.ExplainCapabilityEntry("pixel_formats", model.CapabilityEntry{
		Name:        "yuv420p10le",
		Flags:       "Supported input format, Supported output format",
		Description: "3 15 10-10-10",
	}, nil)
	assert.Equal(t, "3 components, 15 bpp, bit depths 10-10-10", pxExp)
	require.NotNil(t, pxAttr)
	assert.Equal(t, 3, pxAttr.Components)
	assert.Equal(t, 15, pxAttr.BitsPerPixel)
	assert.Equal(t, []int{10, 10, 10}, pxAttr.BitDepths)
	assert.Equal(t, "10-10-10", pxAttr.BitDepthSpec)
	assert.False(t, pxAttr.HardwareFrame)

	hwExp, hwAttr := model.ExplainCapabilityEntry("pixel_formats", model.CapabilityEntry{
		Name:        "cuda",
		Flags:       "Hardware accelerated format",
		Description: "0 0",
	}, nil)
	assert.Equal(t, "hardware accelerated frame", hwExp)
	require.NotNil(t, hwAttr)
	assert.True(t, hwAttr.HardwareFrame)

	// 2. sample_formats
	sfExp, sfAttr := model.ExplainCapabilityEntry("sample_formats", model.CapabilityEntry{
		Name:        "fltp",
		Description: "32",
	}, nil)
	assert.Equal(t, "32-bit IEEE float, planar", sfExp)
	require.NotNil(t, sfAttr)
	assert.Equal(t, 32, sfAttr.BitDepth)
	assert.Equal(t, "planar", sfAttr.SampleLayout)
	assert.Equal(t, "float", sfAttr.SampleType)

	// 3. channel_layouts
	clExp, clAttr := model.ExplainCapabilityEntry("channel_layouts", model.CapabilityEntry{
		Name:        "5.1",
		Description: "FL+FR+FC+LFE+BL+BR",
	}, nil)
	assert.Equal(t, "6 ch (front left + front right + front center + low frequency + back left + back right)", clExp)
	require.NotNil(t, clAttr)
	assert.Equal(t, 6, clAttr.ChannelCount)
	assert.Equal(t, []string{"FL", "FR", "FC", "LFE", "BL", "BR"}, clAttr.Channels)

	// 4. Other kinds stay empty/nil
	otherExp, otherAttr := model.ExplainCapabilityEntry("encoders", model.CapabilityEntry{
		Name:        "libx264",
		Description: "H.264 encoder",
	}, nil)
	assert.Empty(t, otherExp)
	assert.Nil(t, otherAttr)
}
