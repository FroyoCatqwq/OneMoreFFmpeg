package capabilities_test

import (
	"testing"

	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/core/model"
	appcaps "github.com/FroyoCatqwq/OneMoreFFmpeg/internal/feature/capabilities"
	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/testutil"
	"github.com/stretchr/testify/require"
)

func TestFilterListFormatAliasesAndMatchHints(t *testing.T) {
	list := model.CapabilityListData{
		Schema:         model.CapabilityListSchema,
		InstallationID: "inst-test",
		Fingerprint:    "0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef",
		Kind:           "formats",
		Command:        "-hide_banner -formats",
		Entries: []model.CapabilityEntry{
			{Name: "apng", Flags: "Demuxing supported, Muxing supported", Description: "Animated Portable Network Graphics"},
			{Name: "asf", Flags: "Demuxing supported, Muxing supported", Description: "ASF (Advanced / Active Streaming Format)"},
			{Name: "image2", Flags: "Demuxing supported, Muxing supported", Description: "image2 sequence"},
			{Name: "image2pipe", Flags: "Demuxing supported, Muxing supported", Description: "piped image2 sequence"},
			{Name: "jpeg_pipe", Flags: "Demuxing supported", Description: "piped jpeg sequence"},
			{Name: "jpegxl_anim", Flags: "Demuxing supported", Description: "Animated JPEG XL"},
			{Name: "jpegxl_pipe", Flags: "Demuxing supported", Description: "piped jpegxl sequence"},
			{Name: "matroska", Flags: "Muxing supported", Description: "Matroska"},
			{Name: "matroska,webm", Flags: "Demuxing supported", Description: "Matroska / WebM"},
			{Name: "mjpeg", Flags: "Demuxing supported, Muxing supported", Description: "raw MJPEG video"},
			{Name: "mkvtimestamp_v2", Flags: "Muxing supported", Description: "extract pts as timecode v2 format"},
			{Name: "mov,mp4,m4a,3gp,3g2,mj2", Flags: "Demuxing supported", Description: "QuickTime / MOV"},
			{Name: "mp4", Flags: "Muxing supported", Description: "MP4 (MPEG-4 Part 14)"},
			{Name: "mpegts", Flags: "Demuxing supported, Muxing supported", Description: "MPEG-TS (MPEG-2 Transport Stream)"},
			{Name: "png_pipe", Flags: "Demuxing supported", Description: "piped png sequence"},
			{Name: "rm", Flags: "Demuxing supported, Muxing supported", Description: "RealMedia"},
			{Name: "sup", Flags: "Demuxing supported, Muxing supported", Description: "raw HDMV Presentation Graphic Stream subtitles"},
			{Name: "webvtt", Flags: "Demuxing supported, Muxing supported", Description: "WebVTT subtitle"},
			{Name: "yuv4mpegpipe", Flags: "Demuxing supported, Muxing supported", Description: "YUV4MPEG pipe"},
		},
	}

	names := func(d model.CapabilityListData) []string {
		out := make([]string, 0, len(d.Entries))
		for _, e := range d.Entries {
			out = append(out, e.Name)
		}
		return out
	}

	jpg := appcaps.FilterList(list, "jpg", "")
	require.Equal(t, []string{"image2", "image2pipe", "jpeg_pipe", "mjpeg"}, names(jpg))
	require.Len(t, jpg.MatchHints, 1)
	require.Contains(t, jpg.MatchHints[0], "image2")
	require.Contains(t, jpg.MatchHints[0], "mjpeg")

	png := appcaps.FilterList(list, "png", "")
	require.Equal(t, []string{"apng", "image2", "image2pipe", "png_pipe"}, names(png))
	require.Len(t, png.MatchHints, 1)
	require.Contains(t, png.MatchHints[0], "codec: png")

	jxl := appcaps.FilterList(list, "jxl", "")
	require.Equal(t, []string{"image2", "image2pipe", "jpegxl_anim", "jpegxl_pipe"}, names(jxl))
	require.Len(t, jxl.MatchHints, 1)
	require.Contains(t, jxl.MatchHints[0], "jpegxl")

	mkv := appcaps.FilterList(list, ".mkv", "")
	require.Equal(t, []string{"matroska", "matroska,webm"}, names(mkv))
	require.Len(t, mkv.MatchHints, 1)
	require.Contains(t, mkv.MatchHints[0], "matroska")

	mkvPlain := appcaps.FilterList(list, "mkv", "")
	require.Equal(t, []string{"matroska", "matroska,webm", "mkvtimestamp_v2"}, names(mkvPlain))

	for query, want := range map[string]string{
		"ts":   "mpegts",
		"m2ts": "mpegts",
		"wmv":  "asf",
		"rmvb": "rm",
		"vtt":  "webvtt",
		"pgs":  "sup",
		"y4m":  "yuv4mpegpipe",
		"heic": "mov,mp4,m4a,3gp,3g2,mj2",
	} {
		got := appcaps.FilterList(list, query, "")
		require.Contains(t, names(got), want, "query=%s", query)
		require.NotEmpty(t, got.MatchHints, "query=%s", query)
	}
}

func TestCollectHelpFormatTopicAliases(t *testing.T) {
	fake := testutil.NewFakeFFmpeg(t)
	t.Setenv("OMF_FAKE_STDOUT_HELP_MUXER_MKV", "Unknown format 'mkv'.\n")
	t.Setenv("OMF_FAKE_STDOUT_HELP_DEMUXER_MKV", "Unknown format 'mkv'.\n")
	t.Setenv("OMF_FAKE_STDOUT_HELP_MUXER_JPG", "Unknown format 'jpg'.\n")
	t.Setenv("OMF_FAKE_STDOUT_HELP_DEMUXER_JPG", "Unknown format 'jpg'.\n")
	t.Setenv("OMF_FAKE_STDOUT_HELP_MUXER_MATROSKA", "Muxer matroska [Matroska]:\n    Common extensions: mkv,mk3d,mka,mks.\n    Default video codec: h264.\nmatroska muxer AVOptions:\n  -reserve_index_space <int> E.......... Reserve a given amount of space (default 0)\n")
	t.Setenv("OMF_FAKE_STDOUT_HELP_DEMUXER_MATROSKA", "Demuxer matroska,webm [Matroska / WebM]:\n    Common extensions: mkv,mk3d,mka,mks,webm.\n")
	t.Setenv("OMF_FAKE_STDOUT_HELP_MUXER_IMAGE2", "Muxer image2 [image2 sequence]:\n    Common extensions: jpg,jpeg,png,jxl.\n    Default video codec: mjpeg.\n")
	t.Setenv("OMF_FAKE_STDOUT_HELP_DEMUXER_IMAGE2", "Demuxer image2 [image2 sequence]:\n    Common extensions: jpg,jpeg,png,jxl.\n")

	collector := newCollector(fake)
	opts := appcaps.Options{
		Installation: testInstallation(fake),
		NoCache:      true,
	}

	mkvHelp, err := collector.CollectHelp(t.Context(), opts, "format=mkv")
	require.NoError(t, err)
	require.True(t, mkvHelp.Found)
	require.Equal(t, "format=mkv", mkvHelp.Topic)
	require.Equal(t, "https://ffmpeg.org/ffmpeg-formats.html#matroska", mkvHelp.DocsURL)
	require.NotEmpty(t, mkvHelp.Capabilities)
	require.Contains(t, mkvHelp.Capabilities[0], "alias: mkv ->")
	require.NotEmpty(t, mkvHelp.Options)

	jpgHelp, err := collector.CollectHelp(t.Context(), opts, "format=jpg")
	require.NoError(t, err)
	require.True(t, jpgHelp.Found)
	require.Equal(t, "https://ffmpeg.org/ffmpeg-formats.html#image2", jpgHelp.DocsURL)
	require.Contains(t, jpgHelp.Capabilities[0], "mjpeg")
}

func TestFilterListFlagsAcrossAllKinds(t *testing.T) {
	names := func(d model.CapabilityListData) []string {
		out := make([]string, 0, len(d.Entries))
		for _, e := range d.Entries {
			out = append(out, e.Name)
		}
		return out
	}

	// 1. Filters: I/O topology (Video/Audio/Source/Sink/Dynamic/V->V) + TSC + AND combos.
	filters := model.CapabilityListData{
		Kind: "filters",
		Entries: []model.CapabilityEntry{
			{Name: "scale", Flags: "Timeline support, Slice threading, Command support", Description: "(Video -> Video) Scale video"},
			{Name: "yadif", Flags: "Timeline support, Slice threading", Description: "(Video -> Video) Deinterlace video"},
			{Name: "volume", Flags: "Timeline support, Command support", Description: "(Audio -> Audio) Change input volume"},
			{Name: "testsrc", Flags: "", Description: "(Source -> Video) Generate test video"},
			{Name: "anullsink", Flags: "", Description: "(Audio -> Sink) Null audio sink"},
			{Name: "extractplanes", Flags: "", Description: "(Video -> Dynamic) Extract planes"},
		},
	}
	require.Equal(t, []string{"scale", "yadif", "testsrc", "extractplanes"}, names(appcaps.FilterList(filters, "", "Video")))
	require.Equal(t, []string{"volume", "anullsink"}, names(appcaps.FilterList(filters, "", "Audio")))
	require.Equal(t, []string{"testsrc"}, names(appcaps.FilterList(filters, "", "Source")))
	require.Equal(t, []string{"anullsink"}, names(appcaps.FilterList(filters, "", "Sink")))
	require.Equal(t, []string{"extractplanes"}, names(appcaps.FilterList(filters, "", "Dynamic")))
	require.Equal(t, []string{"scale", "yadif"}, names(appcaps.FilterList(filters, "", "V->V")))
	require.Equal(t, []string{"testsrc"}, names(appcaps.FilterList(filters, "", "|->V")))
	require.Equal(t, []string{"scale", "yadif"}, names(appcaps.FilterList(filters, "", "Video,Timeline")))
	require.Equal(t, []string{"scale"}, names(appcaps.FilterList(filters, "", "Video,TSC")))
	require.Equal(t, []string{"scale", "volume"}, names(appcaps.FilterList(filters, "", "C")))

	// 2. Pixel formats: bit depths (8-8-8 vs 8-8-8-8), Nbit, Nbpp, Nch, single-letter H/O/P/B, AND combos.
	pixFmts := model.CapabilityListData{
		Kind: "pixel_formats",
		Entries: []model.CapabilityEntry{
			{Name: "yuv420p", Flags: "Supported input format, Supported output format", Description: "3 12 8-8-8"},
			{Name: "rgba", Flags: "Supported input format, Supported output format", Description: "4 32 8-8-8-8"},
			{Name: "yuv420p10le", Flags: "Supported input format, Supported output format", Description: "3 15 10-10-10"},
			{Name: "cuda", Flags: "Hardware accelerated format", Description: "0 0"},
			{Name: "pal8", Flags: "Supported input format, Paletted format", Description: "1 8 8"},
		},
	}
	require.Equal(t, []string{"yuv420p"}, names(appcaps.FilterList(pixFmts, "", "8-8-8")))
	require.Equal(t, []string{"rgba"}, names(appcaps.FilterList(pixFmts, "", "8-8-8-8")))
	require.Equal(t, []string{"yuv420p10le"}, names(appcaps.FilterList(pixFmts, "", "10bit")))
	require.Equal(t, []string{"yuv420p10le"}, names(appcaps.FilterList(pixFmts, "", "10")))
	require.Equal(t, []string{"yuv420p"}, names(appcaps.FilterList(pixFmts, "", "12bpp")))
	require.Equal(t, []string{"rgba"}, names(appcaps.FilterList(pixFmts, "", "4ch")))
	require.Equal(t, []string{"cuda"}, names(appcaps.FilterList(pixFmts, "", "H")))
	require.Equal(t, []string{"pal8"}, names(appcaps.FilterList(pixFmts, "", "P")))
	require.Equal(t, []string{"yuv420p"}, names(appcaps.FilterList(pixFmts, "", "I,O,8-8-8")))

	// 3. Formats: "muxing" must NOT false-match "Demuxing supported".
	formats := model.CapabilityListData{
		Kind: "formats",
		Entries: []model.CapabilityEntry{
			{Name: "mp4", Flags: "Muxing supported", Description: "MP4"},
			{Name: "matroska,webm", Flags: "Demuxing supported", Description: "Matroska / WebM"},
			{Name: "mpegts", Flags: "Demuxing supported, Muxing supported", Description: "MPEG-TS"},
			{Name: "kmsgrab", Flags: "Demuxing supported, Is a device", Description: "KMS"},
		},
	}
	require.Equal(t, []string{"mp4", "mpegts"}, names(appcaps.FilterList(formats, "", "muxing")))
	require.Equal(t, []string{"matroska,webm", "mpegts", "kmsgrab"}, names(appcaps.FilterList(formats, "", "demuxing")))
	require.Equal(t, []string{"mpegts"}, names(appcaps.FilterList(formats, "", "D,E")))
	require.Equal(t, []string{"kmsgrab"}, names(appcaps.FilterList(formats, "", "device")))

	// 4. Encoders & Codecs: single-letter & AND combos.
	encoders := model.CapabilityListData{
		Kind: "encoders",
		Entries: []model.CapabilityEntry{
			{Name: "libx264", Flags: "Video, Frame-level multithreading, Slice-level multithreading", Description: "H.264"},
			{Name: "aac", Flags: "Audio, Supports direct rendering method 1", Description: "AAC"},
			{Name: "av1_exp", Flags: "Video, Codec is experimental", Description: "AV1"},
		},
	}
	require.Equal(t, []string{"libx264"}, names(appcaps.FilterList(encoders, "", "F")))
	require.Equal(t, []string{"av1_exp"}, names(appcaps.FilterList(encoders, "", "X")))
	require.Equal(t, []string{"aac"}, names(appcaps.FilterList(encoders, "", "Audio,dr1")))
	require.Equal(t, []string{"libx264"}, names(appcaps.FilterList(encoders, "", "VF")))

	codecs := model.CapabilityListData{
		Kind: "codecs",
		Entries: []model.CapabilityEntry{
			{Name: "h264", Flags: "Decoding supported, Encoding supported, Video codec, Lossy compression, Lossless compression"},
			{Name: "aac", Flags: "Decoding supported, Encoding supported, Audio codec, Lossy compression"},
			{Name: "ass", Flags: "Decoding supported, Encoding supported, Subtitle codec"},
		},
	}
	require.Equal(t, []string{"h264"}, names(appcaps.FilterList(codecs, "", "E,V,Lossless")))
	require.Equal(t, []string{"h264"}, names(appcaps.FilterList(codecs, "", "EVLS")))
	require.Equal(t, []string{"aac"}, names(appcaps.FilterList(codecs, "", "A")))

	// 5. Sample formats: planar/interleaved/float/signed vs unsigned/depth.
	sampleFmts := model.CapabilityListData{
		Kind: "sample_formats",
		Entries: []model.CapabilityEntry{
			{Name: "u8", Description: "8"},
			{Name: "s16", Description: "16"},
			{Name: "s16p", Description: "16"},
			{Name: "fltp", Description: "32"},
		},
	}
	require.Equal(t, []string{"s16p", "fltp"}, names(appcaps.FilterList(sampleFmts, "", "planar")))
	require.Equal(t, []string{"s16", "s16p"}, names(appcaps.FilterList(sampleFmts, "", "signed")))
	require.Equal(t, []string{"u8"}, names(appcaps.FilterList(sampleFmts, "", "unsigned")))
	require.Equal(t, []string{"fltp"}, names(appcaps.FilterList(sampleFmts, "", "planar,float,32bit")))

	// 6. Channel layouts: channel token & channel count.
	layouts := model.CapabilityListData{
		Kind: "channel_layouts",
		Entries: []model.CapabilityEntry{
			{Name: "stereo", Description: "FL+FR"},
			{Name: "5.1", Description: "FL+FR+FC+LFE+BL+BR"},
		},
	}
	require.Equal(t, []string{"5.1"}, names(appcaps.FilterList(layouts, "", "LFE")))
	require.Equal(t, []string{"5.1"}, names(appcaps.FilterList(layouts, "", "6ch")))
	require.Equal(t, []string{"stereo"}, names(appcaps.FilterList(layouts, "", "2ch")))

	// 7. Flagless kinds reject --flags with OMF-E7001.
	for _, kind := range []string{"hwaccels", "bsfs", "buildconf"} {
		require.False(t, appcaps.SupportsFlagsFilter(kind))
		err := appcaps.ValidateFlagsFilter(kind, "cuda")
		require.Error(t, err)
		require.Contains(t, err.Error(), "OMF-E7001")
	}
	require.NoError(t, appcaps.ValidateFlagsFilter("hwaccels", ""))
	require.NoError(t, appcaps.ValidateFlagsFilter("filters", "Video"))
}
