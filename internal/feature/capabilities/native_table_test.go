package capabilities

import (
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/core/model"
)

func TestFormatNativeTableExplainedAllThreeKinds(t *testing.T) {
	// 1. pixel_formats
	pixOut := FormatNativeTableExplained(model.CapabilityListData{
		Kind: "pixel_formats",
		Entries: []model.CapabilityEntry{
			{
				Name:        "yuv420p",
				Flags:       "Supported input format, Supported output format",
				Description: "3 12 8-8-8",
			},
			{
				Name:  "minimal",
				Flags: "",
			},
		},
	})
	require.Contains(t, pixOut, "Pixel formats:")
	require.Contains(t, pixOut, "NAME")
	require.Contains(t, pixOut, "NB_COMPONENTS")
	require.Contains(t, pixOut, "BITS_PER_PIXEL")
	require.Contains(t, pixOut, "BIT_DEPTHS")
	require.Contains(t, pixOut, "----")
	require.Contains(t, pixOut, "Supported input format, Supported output format")
	require.Contains(t, pixOut, "minimal")

	// 2. sample_formats (known + future unknown planar format)
	sampleOut := FormatNativeTableExplained(model.CapabilityListData{
		Kind: "sample_formats",
		Entries: []model.CapabilityEntry{
			{Name: "fltp", Description: "32"},
			{Name: "customp", Description: "24"},
		},
	})
	require.Contains(t, sampleOut, "Sample formats:")
	require.Contains(t, sampleOut, "NAME")
	require.Contains(t, sampleOut, "DEPTH")
	require.Contains(t, sampleOut, "DESCRIPTION")
	require.Contains(t, sampleOut, "32-bit IEEE float, planar")
	require.Contains(t, sampleOut, "24-bit planar sample format")

	// 3. channel_layouts (reads custom channels from NativeRaw when present)
	layoutData := model.CapabilityListData{
		Kind: "channel_layouts",
		Entries: []model.CapabilityEntry{
			{Name: "stereo", Description: "FL+FR"},
			{Name: "binaural", Description: "BIL+BIR"},
		},
	}
	layoutData.SetNativeRaw("Individual channels:\nNAME  DESCRIPTION\nFL  front left\nFR  front right\nBIL  binaural left\nBIR  binaural right\n\nStandard channel layouts:\nNAME  DECOMPOSITION\nstereo  FL+FR\n")
	layoutOut := FormatNativeTableExplained(layoutData)
	require.Contains(t, layoutOut, "Individual channels:")
	require.Contains(t, layoutOut, "Standard channel layouts:")
	require.Contains(t, layoutOut, "2 ch (front left + front right)")
	require.Contains(t, layoutOut, "2 ch (binaural left + binaural right)")

	// 4. Non-native-table kinds return empty string.
	require.Empty(t, FormatNativeTableExplained(model.CapabilityListData{Kind: "encoders"}))
}
