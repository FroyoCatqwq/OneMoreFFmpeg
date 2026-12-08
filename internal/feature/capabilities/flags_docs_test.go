package capabilities

import (
	"testing"

	"github.com/stretchr/testify/require"
)

func TestDecodeCapabilityFlagsAllKinds(t *testing.T) {
	cases := []struct {
		kind string
		raw  string
		want string
	}{
		{"encoders", "V....D", "Video, Supports direct rendering method 1"},
		{"encoders", "VFSXBD", "Video, Frame-level multithreading, Slice-level multithreading, Codec is experimental, Supports draw_horiz_band, Supports direct rendering method 1"},
		{"decoders", "AF...D", "Audio, Frame-level multithreading, Supports direct rendering method 1"},
		{"decoders", "S.....", "Subtitle"},
		{"codecs", "D.VI.S", "Decoding supported, Video codec, Intra frame-only codec, Lossless compression"},
		{"codecs", ".EVIL.", "Encoding supported, Video codec, Intra frame-only codec, Lossy compression"},
		{"codecs", "DEA.LS", "Decoding supported, Encoding supported, Audio codec, Lossy compression, Lossless compression"},
		{"filters", "TS", "Timeline support, Slice threading"},
		{"filters", "TSC", "Timeline support, Slice threading, Command support"},
		{"filters", "..", ""},
		{"muxers", "E", "Muxing supported"},
		{"demuxers", "D", "Demuxing supported"},
		{"devices", "DE", "Demuxing supported, Muxing supported"},
		{"muxers", "Ed", "Muxing supported, Is a device"},
		{"pixel_formats", "IO...", "Supported input format, Supported output format"},
		{"pixel_formats", "..H..", "Hardware accelerated format"},
		{"pixel_formats", "IO..B", "Supported input format, Supported output format, Bitstream format"},
		{"pixel_formats", "IO.P.", "Supported input format, Supported output format, Paletted format"},
		{"protocols", "I", "Input"},
		{"protocols", "O", "Output"},
		{"protocols", "IO", "Input, Output"},
	}
	for _, tc := range cases {
		require.Equal(t, tc.want, decodeCapabilityFlags(tc.kind, tc.raw), "%s %q", tc.kind, tc.raw)
	}
}

func TestDecodeHelpOptionFlags(t *testing.T) {
	require.Equal(t, "Encoding, Video", decodeHelpOptionFlags("E..V......."))
	require.Equal(t, "Encoding, Video, Runtime", decodeHelpOptionFlags("E..V.....T."))
	require.Equal(t, "Decoding, Audio, Read-only, Deprecated", decodeHelpOptionFlags(".D..A..R..P"))
	require.Equal(t, "Filtering, Video, Audio, Subtitle", decodeHelpOptionFlags("..FVAS....."))
	require.Equal(t, "Bitstream filter", decodeHelpOptionFlags("........B.."))
	require.Equal(t, "", decodeHelpOptionFlags("..........."))
}

func TestDecodeFilterIOAndDemuxerDeviceSpacing(t *testing.T) {
	rawDemuxers := "Formats:\n D.. = Demuxing supported\n .E. = Muxing supported\n ..d = Is a device\n ---\n D   aac raw ADTS AAC\n D d kmsgrab KMS screen capture\n D d x11grab X11 screen capture\n"
	demuxers, unknown := parseList("demuxers", rawDemuxers)
	require.Zero(t, unknown)
	require.Len(t, demuxers, 3)
	require.Equal(t, "aac", demuxers[0].Name)
	require.Equal(t, "Demuxing supported", demuxers[0].Flags)
	require.Equal(t, "kmsgrab", demuxers[1].Name)
	require.Equal(t, "Demuxing supported, Is a device", demuxers[1].Flags)
	require.Equal(t, "KMS screen capture", demuxers[1].Description)
	require.Equal(t, "x11grab", demuxers[2].Name)
	require.Equal(t, "Demuxing supported, Is a device", demuxers[2].Flags)

	rawFilters := "Filters:\n TS aap AA->A Apply Affine Projection\n .. anullsrc |->A Null audio source\n .. anullsink A->| Null audio sink\n .. scale V->V Scale video\n .. extractplanes V->N Extract planes\n"
	filters, unknown := parseList("filters", rawFilters)
	require.Zero(t, unknown)
	require.Len(t, filters, 5)
	byName := map[string]struct{ flags, desc string }{}
	for _, f := range filters {
		byName[f.Name] = struct{ flags, desc string }{f.Flags, f.Description}
	}
	require.Equal(t, "Timeline support, Slice threading", byName["aap"].flags)
	require.Equal(t, "(Audio+Audio -> Audio) Apply Affine Projection", byName["aap"].desc)
	require.Equal(t, "", byName["anullsrc"].flags)
	require.Equal(t, "(Source -> Audio) Null audio source", byName["anullsrc"].desc)
	require.Equal(t, "(Audio -> Sink) Null audio sink", byName["anullsink"].desc)
	require.Equal(t, "(Video -> Video) Scale video", byName["scale"].desc)
	require.Equal(t, "(Video -> Dynamic) Extract planes", byName["extractplanes"].desc)
}

func TestDocsURLMappings(t *testing.T) {
	require.Equal(t, "https://ffmpeg.org/ffmpeg-codecs.html", DocsURLForTopic("encoder=libx264"))
	require.Equal(t, "https://ffmpeg.org/ffmpeg-codecs.html", DocsURLForTopic("decoder=h264"))
	require.Equal(t, "https://ffmpeg.org/ffmpeg-filters.html", DocsURLForTopic("filter=scale"))
	require.Equal(t, "https://ffmpeg.org/ffmpeg-formats.html", DocsURLForTopic("muxer=mp4"))
	require.Equal(t, "https://ffmpeg.org/ffmpeg-formats.html", DocsURLForTopic("demuxer=matroska"))
	require.Equal(t, "https://ffmpeg.org/ffmpeg-bitstream-filters.html", DocsURLForTopic("bsf=h264_mp4toannexb"))
	require.Equal(t, "https://ffmpeg.org/ffmpeg-protocols.html", DocsURLForTopic("protocol=http"))
	require.Equal(t, "https://ffmpeg.org/ffmpeg-all.html", DocsURLForTopic("full"))
	require.Equal(t, "https://ffmpeg.org/ffmpeg-all.html", DocsURLForTopic("long"))

	require.Equal(t, "https://ffmpeg.org/ffmpeg-codecs.html", DocsURLForKind("encoders"))
	require.Equal(t, "https://ffmpeg.org/ffmpeg-codecs.html", DocsURLForKind("decoders"))
	require.Equal(t, "https://ffmpeg.org/ffmpeg-codecs.html", DocsURLForKind("codecs"))
	require.Equal(t, "https://ffmpeg.org/ffmpeg-filters.html", DocsURLForKind("filters"))
	require.Equal(t, "https://ffmpeg.org/ffmpeg-formats.html", DocsURLForKind("muxers"))
	require.Equal(t, "https://ffmpeg.org/ffmpeg-formats.html", DocsURLForKind("demuxers"))
	require.Equal(t, "https://ffmpeg.org/ffmpeg-devices.html", DocsURLForKind("devices"))
	require.Equal(t, "https://ffmpeg.org/ffmpeg-protocols.html", DocsURLForKind("protocols"))
	require.Equal(t, "https://ffmpeg.org/ffmpeg-bitstream-filters.html", DocsURLForKind("bsfs"))
	require.Equal(t, "https://ffmpeg.org/ffmpeg-scaler.html", DocsURLForKind("pixel_formats"))
	require.Equal(t, "https://ffmpeg.org/ffmpeg-utils.html", DocsURLForKind("channel_layouts"))
	require.Equal(t, "https://ffmpeg.org/ffmpeg-utils.html", DocsURLForKind("sample_formats"))
	require.Equal(t, "https://ffmpeg.org/ffmpeg.html", DocsURLForKind("hwaccels"))
	require.Equal(t, "https://ffmpeg.org/general.html", DocsURLForKind("buildconf"))
}
