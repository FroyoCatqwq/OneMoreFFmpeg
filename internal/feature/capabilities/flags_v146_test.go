package capabilities_test

import (
	"testing"

	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/core/model"
	appcaps "github.com/FroyoCatqwq/OneMoreFFmpeg/internal/feature/capabilities"
	"github.com/stretchr/testify/require"
)

func TestFilterListProtocolsReadableAndShorthandFlags(t *testing.T) {
	t.Parallel()

	protocols := model.CapabilityListData{
		Kind: "protocols",
		Entries: []model.CapabilityEntry{
			{Name: "file", Flags: "Input, Output"},
			{Name: "pipe", Flags: "Input, Output"},
			{Name: "http", Flags: "Input, Output"},
			{Name: "data", Flags: "Input"},
			{Name: "concat", Flags: "Input"},
			{Name: "icecast", Flags: "Output"},
			{Name: "md5", Flags: "Output"},
		},
	}
	names := func(d model.CapabilityListData) []string {
		out := make([]string, 0, len(d.Entries))
		for _, e := range d.Entries {
			out = append(out, e.Name)
		}
		return out
	}

	wantInput := []string{"file", "pipe", "http", "data", "concat"}
	wantOutput := []string{"file", "pipe", "http", "icecast", "md5"}
	wantBoth := []string{"file", "pipe", "http"}

	for _, tok := range []string{"Input", "input", "In", "I", "i"} {
		require.Equal(t, wantInput, names(appcaps.FilterList(protocols, "", tok)), "token=%q", tok)
	}
	for _, tok := range []string{"Output", "output", "Out", "O", "o"} {
		require.Equal(t, wantOutput, names(appcaps.FilterList(protocols, "", tok)), "token=%q", tok)
	}
	for _, tok := range []string{"Input,Output", "input,output", "IO", "io", "OI", "both", "I,O", "i,o"} {
		require.Equal(t, wantBoth, names(appcaps.FilterList(protocols, "", tok)), "token=%q", tok)
	}
}

func TestFilterListHardwareAndSoftwareFlagsAcrossEncodersDecodersFilters(t *testing.T) {
	t.Parallel()

	names := func(d model.CapabilityListData) []string {
		out := make([]string, 0, len(d.Entries))
		for _, e := range d.Entries {
			out = append(out, e.Name)
		}
		return out
	}

	encoders := model.CapabilityListData{
		Kind: "encoders",
		Entries: []model.CapabilityEntry{
			{Name: "libx264", Flags: "Video, Frame-level multithreading"},
			{Name: "h264_nvenc", Flags: "Video"},
			{Name: "h264_mf", Flags: "Video"},
			{Name: "av1_amf", Flags: "Video"},
			{Name: "aac", Flags: "Audio"},
		},
	}
	require.Equal(t, []string{"h264_nvenc", "h264_mf", "av1_amf"}, names(appcaps.FilterList(encoders, "", "Hardware")))
	require.Equal(t, []string{"h264_nvenc", "h264_mf", "av1_amf"}, names(appcaps.FilterList(encoders, "", "Video,Hardware")))
	require.Equal(t, []string{"h264_nvenc", "h264_mf", "av1_amf"}, names(appcaps.FilterList(encoders, "", "hw")))
	require.Equal(t, []string{"libx264", "aac"}, names(appcaps.FilterList(encoders, "", "Software")))
	require.Equal(t, []string{"libx264"}, names(appcaps.FilterList(encoders, "", "Video,Software")))
	require.Empty(t, names(appcaps.FilterList(encoders, "", "Audio,Hardware")))

	decoders := model.CapabilityListData{
		Kind: "decoders",
		Entries: []model.CapabilityEntry{
			{Name: "h264", Flags: "Video, Frame-level multithreading"},
			{Name: "h264_cuvid", Flags: "Video"},
			{Name: "hevc_qsv", Flags: "Video"},
			{Name: "aac", Flags: "Audio"},
		},
	}
	require.Equal(t, []string{"h264_cuvid", "hevc_qsv"}, names(appcaps.FilterList(decoders, "", "Video,Hardware")))
	require.Equal(t, []string{"h264"}, names(appcaps.FilterList(decoders, "", "Video,Software")))

	filters := model.CapabilityListData{
		Kind: "filters",
		Entries: []model.CapabilityEntry{
			{Name: "scale", Flags: "Timeline support", Description: "(Video -> Video) CPU scale"},
			{Name: "scale_cuda", Flags: "", Description: "(Video -> Video) CUDA scale"},
			{Name: "tonemap_opencl", Flags: "", Description: "(Video -> Video) OpenCL tonemap"},
			{Name: "hwupload", Flags: "", Description: "(Video -> Video) Upload frames"},
			{Name: "hwdownload", Flags: "", Description: "(Video -> Video) Download frames"},
			{Name: "volume", Flags: "Timeline support", Description: "(Audio -> Audio) Adjust volume"},
		},
	}
	require.Equal(t, []string{"scale_cuda", "tonemap_opencl", "hwupload", "hwdownload"}, names(appcaps.FilterList(filters, "", "Hardware")))
	require.Equal(t, []string{"scale_cuda", "tonemap_opencl", "hwupload", "hwdownload"}, names(appcaps.FilterList(filters, "", "Video,Hardware")))
	require.Equal(t, []string{"scale", "volume"}, names(appcaps.FilterList(filters, "", "Software")))
	require.Equal(t, []string{"scale"}, names(appcaps.FilterList(filters, "", "Video,Software")))

	pixFmts := model.CapabilityListData{
		Kind: "pixel_formats",
		Entries: []model.CapabilityEntry{
			{Name: "yuv420p", Flags: "Supported input format, Supported output format", Description: "3 12 8-8-8"},
			{Name: "cuda", Flags: "Hardware accelerated format", Description: "0 0"},
		},
	}
	require.Equal(t, []string{"cuda"}, names(appcaps.FilterList(pixFmts, "", "Hardware")))
	require.Equal(t, []string{"yuv420p"}, names(appcaps.FilterList(pixFmts, "", "Software")))
}
