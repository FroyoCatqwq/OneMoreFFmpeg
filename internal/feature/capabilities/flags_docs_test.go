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
		{"formats", "DE", "Demuxing supported, Muxing supported"},
		{"formats", "Dd", "Demuxing supported, Is a device"},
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
	require.Equal(t, "https://ffmpeg.org/ffmpeg-codecs.html#libx264", DocsURLForTopic("encoder=libx264"))
	require.Equal(t, "https://ffmpeg.org/ffmpeg-codecs.html#libopenh264", DocsURLForTopic("encoder=libopenh264"))
	require.Equal(t, "https://ffmpeg.org/ffmpeg-codecs.html#h264", DocsURLForTopic("decoder=h264"))
	require.Equal(t, "https://ffmpeg.org/ffmpeg-filters.html#scale", DocsURLForTopic("filter=scale"))
	require.Equal(t, "https://ffmpeg.org/ffmpeg-formats.html#mp4", DocsURLForTopic("muxer=mp4"))
	require.Equal(t, "https://ffmpeg.org/ffmpeg-formats.html#matroska", DocsURLForTopic("demuxer=matroska"))
	require.Equal(t, "https://ffmpeg.org/ffmpeg-bitstream-filters.html#h264_mp4toannexb", DocsURLForTopic("bsf=h264_mp4toannexb"))
	require.Equal(t, "https://ffmpeg.org/ffmpeg-protocols.html#http", DocsURLForTopic("protocol=http"))
	require.Equal(t, "https://ffmpeg.org/ffmpeg-all.html", DocsURLForTopic("full"))
	require.Equal(t, "https://ffmpeg.org/ffmpeg-all.html#Options", DocsURLForTopic("long"))
	require.Equal(t, "https://ffmpeg.org/ffmpeg-all.html#Options", DocsURLForTopic("basic"))
	require.Equal(t, "https://ffmpeg.org/ffmpeg-all.html#Options", DocsURLForTopic("common"))

	require.Equal(t, "https://ffmpeg.org/ffmpeg-codecs.html", DocsURLForKind("encoders"))
	require.Equal(t, "https://ffmpeg.org/ffmpeg-codecs.html", DocsURLForKind("decoders"))
	require.Equal(t, "https://ffmpeg.org/ffmpeg-codecs.html", DocsURLForKind("codecs"))
	require.Equal(t, "https://ffmpeg.org/ffmpeg-filters.html", DocsURLForKind("filters"))
	require.Equal(t, "https://ffmpeg.org/ffmpeg-formats.html", DocsURLForKind("formats"))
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

func TestParseHelpTopicEnumAndFlagValues(t *testing.T) {
	rawEncoder := `Encoder libopenh264 [OpenH264 H.264 / AVC]:
    General capabilities: dr1 threads reorderedopaque
    Supported pixel formats: yuv420p yuvj420p
libopenh264 AVOptions:
  -profile           <int>        E..V....... set profile restrictions (from -99 to 65535) (default -99)
     constrained_baseline 578          E..V.......
     main            77           E..V.......
     high            100          E..V.......
  -rc_mode           <int>        E..V....... Select rate control mode (from -1 to 3) (default quality)
     off             -1           E..V....... bit rate control off
     quality         0            E..V....... quality mode
     bitrate         1            E..V....... bitrate mode
`
	summary, caps, opts := parseHelpTopic(rawEncoder)
	require.Equal(t, "Encoder libopenh264 [OpenH264 H.264 / AVC]:", summary)
	require.Len(t, caps, 2)
	require.Len(t, opts, 2)
	require.Equal(t, "libopenh264 AVOptions", opts[0].Section)
	require.Equal(t, "-profile", opts[0].Name)
	require.Len(t, opts[0].Values, 3)
	require.Equal(t, "constrained_baseline", opts[0].Values[0].Name)
	require.Equal(t, "578", opts[0].Values[0].Value)
	require.Equal(t, "Encoding, Video", opts[0].Values[0].Flags)
	require.Empty(t, opts[0].Values[0].Description)

	require.Equal(t, "-rc_mode", opts[1].Name)
	require.Len(t, opts[1].Values, 3)
	require.Equal(t, "off", opts[1].Values[0].Name)
	require.Equal(t, "-1", opts[1].Values[0].Value)
	require.Equal(t, "Encoding, Video", opts[1].Values[0].Flags)
	require.Equal(t, "bit rate control off", opts[1].Values[0].Description)

	rawMuxer := `Muxer mp4 [MP4 (MPEG-4 Part 14)]:
    Common extensions: mp4.
mp4 muxer AVOptions:
  -movflags          <flags>      E.......... MOV muxer flags (default 0)
     faststart                    E.......... Run a second pass to put the index (moov atom) at the beginning of the file
     frag_keyframe                E.......... Fragment at video keyframes
`
	_, _, muxOpts := parseHelpTopic(rawMuxer)
	require.Len(t, muxOpts, 1)
	require.Equal(t, "-movflags", muxOpts[0].Name)
	require.Equal(t, "<flags>", muxOpts[0].Type)
	require.Len(t, muxOpts[0].Values, 2)
	require.Equal(t, "faststart", muxOpts[0].Values[0].Name)
	require.Empty(t, muxOpts[0].Values[0].Value)
	require.Equal(t, "Encoding", muxOpts[0].Values[0].Flags)
	require.Contains(t, muxOpts[0].Values[0].Description, "moov atom")

	rawFilter := `Filter scale
  Scale the input video size and/or convert the image format.
    Inputs:
       #0: default (video)
    Outputs:
       #0: default (video)
scale AVOptions:
   w                 <string>     ..FV.....T. Output video width
   in_color_matrix   <int>        ..FV....... set input YCbCr type (from -1 to 17) (default auto)
     auto            -1           ..FV.......
     bt709           1            ..FV.......
`
	_, _, filterOpts := parseHelpTopic(rawFilter)
	require.Len(t, filterOpts, 2)
	require.Equal(t, "w", filterOpts[0].Name)
	require.Equal(t, "<string>", filterOpts[0].Type)
	require.Equal(t, "Filtering, Video, Runtime", filterOpts[0].Flags)
	require.Equal(t, "in_color_matrix", filterOpts[1].Name)
	require.Len(t, filterOpts[1].Values, 2)
	require.Equal(t, "auto", filterOpts[1].Values[0].Name)
	require.Equal(t, "-1", filterOpts[1].Values[0].Value)
	require.Equal(t, "Filtering, Video", filterOpts[1].Values[0].Flags)
	require.Equal(t, "bt709", filterOpts[1].Values[1].Name)
	require.Equal(t, "1", filterOpts[1].Values[1].Value)
}

func TestParseHelpTopicCommonCLIOptions(t *testing.T) {
	rawCommon := `Universal media converter
usage: ffmpeg [options] [[infile options] -i infile]... {[outfile options] outfile}...

Getting help:
    -h      -- print basic options
    -h long -- print more options

Global options (affect whole program instead of just one file):
-v <loglevel>       set logging level
-y                  overwrite output files

Per-file options (input and output):
-f <fmt>            force container format (auto-detected otherwise)
-ss <time_off>      start transcoding at specified time

Per-stream options:
-c[:<stream_spec>] <codec>  select encoder/decoder ('copy' to copy stream without reencoding)

Advanced per-file options (input-only):
-re <>              read input at native frame rate; equivalent to -readrate 1

AVCodecContext AVOptions:
  -b                 <int64>      E..VA...... set bitrate (in bits/s) (from 0 to I64_MAX) (default 200000)
  -flags             <flags>      ED.VAS..... (default 0)
     cgop                         E..V....... closed GOP
`
	summary, caps, opts := parseHelpTopic(rawCommon)
	require.Equal(t, "Universal media converter", summary)
	require.Len(t, caps, 1)
	require.Contains(t, caps[0], "usage: ffmpeg")
	require.Len(t, opts, 8)

	require.Equal(t, "Global options (affect whole program instead of just one file)", opts[0].Section)
	require.Equal(t, "-v", opts[0].Name)
	require.Equal(t, "<loglevel>", opts[0].Type)
	require.Equal(t, "set logging level", opts[0].Description)

	require.Equal(t, "-y", opts[1].Name)
	require.Empty(t, opts[1].Type)
	require.Equal(t, "overwrite output files", opts[1].Description)

	require.Equal(t, "Per-stream options", opts[4].Section)
	require.Equal(t, "-c[:<stream_spec>]", opts[4].Name)
	require.Equal(t, "<codec>", opts[4].Type)

	require.Equal(t, "-re", opts[5].Name)
	require.Empty(t, opts[5].Type, "<> placeholder should normalize to empty type")

	require.Equal(t, "AVCodecContext AVOptions", opts[6].Section)
	require.Equal(t, "-b", opts[6].Name)
	require.Equal(t, "Encoding, Video, Audio", opts[6].Flags)

	require.Equal(t, "-flags", opts[7].Name)
	require.Len(t, opts[7].Values, 1)
	require.Equal(t, "cgop", opts[7].Values[0].Name)
	require.Equal(t, "0", opts[6].Min)
	require.Equal(t, "I64_MAX", opts[6].Max)
	require.Equal(t, "200000", opts[6].Default)
	require.Equal(t, "0", opts[7].Default)
}

func TestParseHelpStructuredConstraintsAndOptionRanges(t *testing.T) {
	videoEnc := `Encoder h264_nvenc [NVIDIA NVENC H.264 encoder]:
    General capabilities: dr1 delay hardware
    Threading capabilities: none
    Supported hardware devices: cuda d3d11va
    Supported framerates: 24000/1001 30/1 60/1
    Supported pixel formats: yuv420p nv12 p010le cuda d3d11
h264_nvenc AVOptions:
  -preset            <int>        E..V....... Set the encoding preset (from 0 to 18) (default p4)
  -cq                <float>      E..V....... Set target quality level (0 to 51) (from 0 to 51) (default 0)
  -tune              <string>     E..V....... Set the encoding tuning info (default "hq")
`
	_, vCaps, vOpts := parseHelpTopic(videoEnc)
	vMeta := parseHelpStructuredMeta(vCaps)
	require.Equal(t, []string{"cuda", "d3d11va"}, vMeta.SupportedHWDevices)
	require.Equal(t, []string{"24000/1001", "30/1", "60/1"}, vMeta.SupportedFramerates)
	require.Equal(t, []string{"yuv420p", "nv12", "p010le", "cuda", "d3d11"}, vMeta.SupportedPixelFormats)
	require.Nil(t, vMeta.MuxerDefaults)
	require.Len(t, vOpts, 3)
	require.Equal(t, "0", vOpts[0].Min)
	require.Equal(t, "18", vOpts[0].Max)
	require.Equal(t, "p4", vOpts[0].Default)
	require.Equal(t, "0", vOpts[1].Min)
	require.Equal(t, "51", vOpts[1].Max)
	require.Equal(t, "0", vOpts[1].Default)
	require.Empty(t, vOpts[2].Min)
	require.Empty(t, vOpts[2].Max)
	require.Equal(t, "hq", vOpts[2].Default)

	audioEnc := `Encoder aac [AAC (Advanced Audio Coding)]:
    General capabilities: delay small
    Supported sample rates: 96000 48000 44100 32000
    Supported sample formats: fltp
    Supported channel layouts: mono stereo 5.1
`
	_, aCaps, _ := parseHelpTopic(audioEnc)
	aMeta := parseHelpStructuredMeta(aCaps)
	require.Equal(t, []int{96000, 48000, 44100, 32000}, aMeta.SupportedSampleRates)
	require.Equal(t, []string{"fltp"}, aMeta.SupportedSampleFormats)
	require.Equal(t, []string{"mono", "stereo", "5.1"}, aMeta.SupportedChannelLayouts)

	muxRaw := `Muxer matroska [Matroska]:
    Common extensions: mkv,mk3d,mka,mks.
    Mime type: video/x-matroska.
    Default video codec: h264.
    Default audio codec: vorbis.
    Default subtitle codec: ass.
`
	_, mCaps, _ := parseHelpTopic(muxRaw)
	mMeta := parseHelpStructuredMeta(mCaps)
	require.NotNil(t, mMeta.MuxerDefaults)
	require.Equal(t, []string{"mkv", "mk3d", "mka", "mks"}, mMeta.MuxerDefaults.CommonExtensions)
	require.Equal(t, "video/x-matroska", mMeta.MuxerDefaults.MimeType)
	require.Equal(t, "h264", mMeta.MuxerDefaults.DefaultVideoCodec)
	require.Equal(t, "vorbis", mMeta.MuxerDefaults.DefaultAudioCodec)
	require.Equal(t, "ass", mMeta.MuxerDefaults.DefaultSubtitleCodec)
}
