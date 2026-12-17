package capabilities

import "strings"

// formatAliasCategory distinguishes media container formats, still/animated
// images, audio formats, subtitle formats, and raw elementary bitstreams so
// container queries never silently conflate raw elementary streams.
type formatAliasCategory string

const (
	formatAliasContainer        formatAliasCategory = "container"
	formatAliasImage            formatAliasCategory = "image"
	formatAliasAudio            formatAliasCategory = "audio"
	formatAliasSubtitle         formatAliasCategory = "subtitle"
	formatAliasElementaryStream formatAliasCategory = "elementary_stream"
)

// formatAliasEntry maps a common file extension/alias to separated FFmpeg
// muxers, demuxers, or raw elementary stream names plus an advisory hint.
// Typical codecs in Hint are informational only; actual encoder/decoder support
// is always queried dynamically from the active FFmpeg build.
type formatAliasEntry struct {
	Category          formatAliasCategory // container | image | audio | subtitle | elementary_stream
	Muxers            []string            // real FFmpeg muxer names
	Demuxers          []string            // real FFmpeg demuxer names
	ElementaryStreams []string            // raw elementary stream names (for elementary_stream category)
	Confidence        string              // "high" (1:1 or standard) | "medium" (broad/ambiguous extension)
	TopicMuxer        string              // muxer name for `capabilities topic format=<alias>`
	TopicDemuxer      string              // demuxer name for `capabilities topic format=<alias>`
	Hint              string              // human-readable explanation of muxer, demuxer, and typical codecs
}

// matchTargets returns the canonical FFmpeg entry names appropriate for the
// queried capability kind ("formats", "muxers", or "demuxers").
func (e formatAliasEntry) matchTargets(kind string) []string {
	var src [][]string
	switch kind {
	case "muxers":
		src = [][]string{e.Muxers, e.ElementaryStreams}
	case "demuxers":
		src = [][]string{e.Demuxers, e.ElementaryStreams}
	default:
		src = [][]string{e.Muxers, e.Demuxers, e.ElementaryStreams}
	}
	seen := make(map[string]struct{})
	var out []string
	for _, group := range src {
		for _, item := range group {
			if _, dup := seen[item]; dup {
				continue
			}
			seen[item] = struct{}{}
			out = append(out, item)
		}
	}
	return out
}

var formatMatchAliases = map[string]formatAliasEntry{
	// Matroska / WebM
	"mkv":  {Category: formatAliasContainer, Confidence: "high", Muxers: []string{"matroska"}, Demuxers: []string{"matroska,webm"}, TopicMuxer: "matroska", TopicDemuxer: "matroska", Hint: "Matroska video container (muxer: matroska; demuxer: matroska,webm; typical codecs: h264/hevc/av1/vp9 + aac/opus/flac + ass/srt/hdmv_pgs_subtitle)"},
	"mk3d": {Category: formatAliasContainer, Confidence: "high", Muxers: []string{"matroska"}, Demuxers: []string{"matroska,webm"}, TopicMuxer: "matroska", TopicDemuxer: "matroska", Hint: "Matroska 3D video container (muxer: matroska; demuxer: matroska,webm)"},
	"mka":  {Category: formatAliasContainer, Confidence: "high", Muxers: []string{"matroska"}, Demuxers: []string{"matroska,webm"}, TopicMuxer: "matroska", TopicDemuxer: "matroska", Hint: "Matroska audio container (muxer: matroska; demuxer: matroska,webm; typical codecs: aac/opus/flac/vorbis/ac3 + cover art)"},
	"mks":  {Category: formatAliasContainer, Confidence: "high", Muxers: []string{"matroska"}, Demuxers: []string{"matroska,webm"}, TopicMuxer: "matroska", TopicDemuxer: "matroska", Hint: "Matroska subtitle container (muxer: matroska; demuxer: matroska,webm; typical codecs: ass/srt/hdmv_pgs_subtitle)"},
	"webm": {Category: formatAliasContainer, Confidence: "high", Muxers: []string{"webm", "webm_chunk", "webm_dash_manifest"}, Demuxers: []string{"matroska,webm"}, TopicMuxer: "webm", TopicDemuxer: "matroska", Hint: "WebM container (muxer: webm; demuxer: matroska,webm; typical codecs: vp8/vp9/av1 + vorbis/opus + webvtt)"},

	// ISO BMFF / MP4 / QuickTime / 3GPP / Flash
	"mp4":   {Category: formatAliasContainer, Confidence: "high", Muxers: []string{"mp4", "ipod", "psp"}, Demuxers: []string{"mov,mp4,m4a,3gp,3g2,mj2"}, TopicMuxer: "mp4", TopicDemuxer: "mov", Hint: "MPEG-4 Part 14 container (muxer: mp4; demuxer: mov,mp4,m4a,3gp,3g2,mj2; typical codecs: h264/hevc/av1/mpeg4 + aac/mp3/ac3/opus + mov_text)"},
	"m4v":   {Category: formatAliasContainer, Confidence: "medium", Muxers: []string{"mp4", "ipod"}, Demuxers: []string{"mov,mp4,m4a,3gp,3g2,mj2"}, ElementaryStreams: []string{"m4v"}, TopicMuxer: "mp4", TopicDemuxer: "mov", Hint: "MPEG-4 video container / raw MPEG-4 video (container muxer: mp4; raw muxer: m4v; typical codecs: h264/hevc/mpeg4 + aac)"},
	"m4a":   {Category: formatAliasContainer, Confidence: "high", Muxers: []string{"ipod", "mp4"}, Demuxers: []string{"mov,mp4,m4a,3gp,3g2,mj2"}, TopicMuxer: "ipod", TopicDemuxer: "mov", Hint: "MPEG-4 audio container (muxer: ipod/mp4; demuxer: mov,mp4,m4a,3gp,3g2,mj2; typical codecs: aac/alac + mjpeg/png cover art)"},
	"m4b":   {Category: formatAliasContainer, Confidence: "high", Muxers: []string{"ipod", "mp4"}, Demuxers: []string{"mov,mp4,m4a,3gp,3g2,mj2"}, TopicMuxer: "ipod", TopicDemuxer: "mov", Hint: "MPEG-4 audiobook container (muxer: ipod/mp4; demuxer: mov,mp4,m4a,3gp,3g2,mj2; typical codec: aac)"},
	"m4p":   {Category: formatAliasContainer, Confidence: "medium", Muxers: []string{"ipod", "mp4"}, Demuxers: []string{"mov,mp4,m4a,3gp,3g2,mj2"}, TopicMuxer: "ipod", TopicDemuxer: "mov", Hint: "MPEG-4 protected audio container (ISO BMFF demuxer: mov,mp4,m4a,3gp,3g2,mj2)"},
	"mov":   {Category: formatAliasContainer, Confidence: "high", Muxers: []string{"mov"}, Demuxers: []string{"mov,mp4,m4a,3gp,3g2,mj2"}, TopicMuxer: "mov", TopicDemuxer: "mov", Hint: "QuickTime File Format (muxer: mov; demuxer: mov,mp4,m4a,3gp,3g2,mj2; typical codecs: prores/h264/hevc/dnxhd + pcm/aac/alac)"},
	"qt":    {Category: formatAliasContainer, Confidence: "high", Muxers: []string{"mov"}, Demuxers: []string{"mov,mp4,m4a,3gp,3g2,mj2"}, TopicMuxer: "mov", TopicDemuxer: "mov", Hint: "QuickTime File Format alias (muxer: mov; demuxer: mov,mp4,m4a,3gp,3g2,mj2)"},
	"3gp":   {Category: formatAliasContainer, Confidence: "high", Muxers: []string{"3gp"}, Demuxers: []string{"mov,mp4,m4a,3gp,3g2,mj2"}, TopicMuxer: "3gp", TopicDemuxer: "mov", Hint: "3GPP multimedia container (muxer: 3gp; demuxer: mov,mp4,m4a,3gp,3g2,mj2; typical codecs: h263/h264/mpeg4 + amr_nb/aac)"},
	"3gpp":  {Category: formatAliasContainer, Confidence: "high", Muxers: []string{"3gp"}, Demuxers: []string{"mov,mp4,m4a,3gp,3g2,mj2"}, TopicMuxer: "3gp", TopicDemuxer: "mov", Hint: "3GPP multimedia container alias (muxer: 3gp; demuxer: mov,mp4,m4a,3gp,3g2,mj2)"},
	"3g2":   {Category: formatAliasContainer, Confidence: "high", Muxers: []string{"3g2"}, Demuxers: []string{"mov,mp4,m4a,3gp,3g2,mj2"}, TopicMuxer: "3g2", TopicDemuxer: "mov", Hint: "3GPP2 multimedia container (muxer: 3g2; demuxer: mov,mp4,m4a,3gp,3g2,mj2; typical codecs: h263/h264/mpeg4 + aac/amr_nb)"},
	"3gp2":  {Category: formatAliasContainer, Confidence: "high", Muxers: []string{"3g2"}, Demuxers: []string{"mov,mp4,m4a,3gp,3g2,mj2"}, TopicMuxer: "3g2", TopicDemuxer: "mov", Hint: "3GPP2 multimedia container alias (muxer: 3g2; demuxer: mov,mp4,m4a,3gp,3g2,mj2)"},
	"3gpp2": {Category: formatAliasContainer, Confidence: "high", Muxers: []string{"3g2"}, Demuxers: []string{"mov,mp4,m4a,3gp,3g2,mj2"}, TopicMuxer: "3g2", TopicDemuxer: "mov", Hint: "3GPP2 multimedia container alias (muxer: 3g2; demuxer: mov,mp4,m4a,3gp,3g2,mj2)"},
	"f4v":   {Category: formatAliasContainer, Confidence: "high", Muxers: []string{"f4v", "flv"}, Demuxers: []string{"mov,mp4,m4a,3gp,3g2,mj2"}, TopicMuxer: "f4v", TopicDemuxer: "mov", Hint: "Adobe Flash F4V / ISO BMFF container (muxer: f4v; demuxer: mov,mp4,m4a,3gp,3g2,mj2; typical codecs: h264 + aac)"},
	"f4p":   {Category: formatAliasContainer, Confidence: "medium", Muxers: []string{"f4v"}, Demuxers: []string{"mov,mp4,m4a,3gp,3g2,mj2"}, TopicMuxer: "f4v", TopicDemuxer: "mov", Hint: "Adobe Flash F4P protected video container (muxer: f4v; demuxer: mov,mp4,m4a,3gp,3g2,mj2)"},
	"f4a":   {Category: formatAliasContainer, Confidence: "medium", Muxers: []string{"f4v", "ipod"}, Demuxers: []string{"mov,mp4,m4a,3gp,3g2,mj2"}, TopicMuxer: "f4v", TopicDemuxer: "mov", Hint: "Adobe Flash F4A audio container (muxer: f4v/ipod; demuxer: mov,mp4,m4a,3gp,3g2,mj2; typical codec: aac)"},
	"f4b":   {Category: formatAliasContainer, Confidence: "medium", Muxers: []string{"f4v", "ipod"}, Demuxers: []string{"mov,mp4,m4a,3gp,3g2,mj2"}, TopicMuxer: "f4v", TopicDemuxer: "mov", Hint: "Adobe Flash F4B audiobook container (muxer: f4v/ipod; demuxer: mov,mp4,m4a,3gp,3g2,mj2; typical codec: aac)"},
	"flv":   {Category: formatAliasContainer, Confidence: "high", Muxers: []string{"flv"}, Demuxers: []string{"flv", "live_flv"}, TopicMuxer: "flv", TopicDemuxer: "flv", Hint: "Flash Video container (muxer/demuxer: flv; typical codecs: flv1/h264/hevc + mp3/aac)"},
	"mj2":   {Category: formatAliasContainer, Confidence: "high", Demuxers: []string{"mov,mp4,m4a,3gp,3g2,mj2", "mjpeg_2000"}, TopicDemuxer: "mov", Hint: "Motion JPEG 2000 container (demuxer: mov,mp4,m4a,3gp,3g2,mj2; codec: jpeg2000)"},

	// MPEG Transport / Program / Broadcast / Optical (containers kept separate from m1v/m2v elementary streams)
	"ts":   {Category: formatAliasContainer, Confidence: "high", Muxers: []string{"mpegts", "rtp_mpegts"}, Demuxers: []string{"mpegts", "mpegtsraw"}, TopicMuxer: "mpegts", TopicDemuxer: "mpegts", Hint: "MPEG-2 Transport Stream (muxer/demuxer: mpegts; typical codecs: h264/hevc/mpeg2video/avs2 + aac/ac3/mp2 + dvbsub/pgs)"},
	"m2ts": {Category: formatAliasContainer, Confidence: "high", Muxers: []string{"mpegts"}, Demuxers: []string{"mpegts", "mpegtsraw"}, TopicMuxer: "mpegts", TopicDemuxer: "mpegts", Hint: "Blu-ray BDAV MPEG-2 Transport Stream (muxer/demuxer: mpegts; typical codecs: h264/hevc/vc1/mpeg2video + ac3/dts/pcm/truehd + hdmv_pgs_subtitle)"},
	"mts":  {Category: formatAliasContainer, Confidence: "high", Muxers: []string{"mpegts"}, Demuxers: []string{"mpegts", "mpegtsraw"}, TopicMuxer: "mpegts", TopicDemuxer: "mpegts", Hint: "AVCHD MPEG-2 Transport Stream (muxer/demuxer: mpegts; typical codecs: h264 + ac3/pcm)"},
	"m2t":  {Category: formatAliasContainer, Confidence: "high", Muxers: []string{"mpegts"}, Demuxers: []string{"mpegts", "mpegtsraw"}, TopicMuxer: "mpegts", TopicDemuxer: "mpegts", Hint: "HDV MPEG-2 Transport Stream (muxer/demuxer: mpegts; typical codecs: mpeg2video + mp2)"},
	"mpg":  {Category: formatAliasContainer, Confidence: "medium", Muxers: []string{"mpeg", "vcd", "svcd", "dvd", "vob"}, Demuxers: []string{"mpeg"}, TopicMuxer: "mpeg", TopicDemuxer: "mpeg", Hint: "MPEG-1/MPEG-2 Program Stream (muxer: mpeg/vob/dvd/svcd/vcd; demuxer: mpeg; typical codecs: mpeg1video/mpeg2video + mp2/ac3; raw elementary streams use m1v/m2v)"},
	"mpeg": {Category: formatAliasContainer, Confidence: "medium", Muxers: []string{"mpeg", "vcd", "svcd", "dvd", "vob"}, Demuxers: []string{"mpeg"}, TopicMuxer: "mpeg", TopicDemuxer: "mpeg", Hint: "MPEG-1/MPEG-2 Program Stream (muxer: mpeg/vob/dvd/svcd/vcd; demuxer: mpeg; typical codecs: mpeg1video/mpeg2video + mp2/ac3; raw elementary streams use m1v/m2v)"},
	"mpe":  {Category: formatAliasContainer, Confidence: "medium", Muxers: []string{"mpeg"}, Demuxers: []string{"mpeg"}, TopicMuxer: "mpeg", TopicDemuxer: "mpeg", Hint: "MPEG-1/MPEG-2 Program Stream alias (muxer/demuxer: mpeg; codecs: mpeg1video/mpeg2video + mp2)"},
	"m2p":  {Category: formatAliasContainer, Confidence: "high", Muxers: []string{"mpeg", "vob", "dvd"}, Demuxers: []string{"mpeg"}, TopicMuxer: "mpeg", TopicDemuxer: "mpeg", Hint: "MPEG-2 Program Stream (muxer: mpeg/vob/dvd; demuxer: mpeg; codecs: mpeg2video + mp2/ac3)"},
	"vob":  {Category: formatAliasContainer, Confidence: "high", Muxers: []string{"vob", "dvd", "mpeg"}, Demuxers: []string{"mpeg"}, TopicMuxer: "vob", TopicDemuxer: "mpeg", Hint: "DVD-Video Object container (muxer: vob/dvd; demuxer: mpeg; typical codecs: mpeg2video + ac3/pcm/mp2 + dvd_subtitle)"},
	"m1v":  {Category: formatAliasElementaryStream, Confidence: "high", Muxers: []string{"mpeg1video"}, Demuxers: []string{"mpegvideo"}, ElementaryStreams: []string{"mpeg1video", "mpegvideo"}, TopicMuxer: "mpeg1video", TopicDemuxer: "mpegvideo", Hint: "raw MPEG-1 elementary video stream (muxer: mpeg1video; demuxer: mpegvideo; codec: mpeg1video)"},
	"m2v":  {Category: formatAliasElementaryStream, Confidence: "high", Muxers: []string{"mpeg2video"}, Demuxers: []string{"mpegvideo"}, ElementaryStreams: []string{"mpeg2video", "mpegvideo"}, TopicMuxer: "mpeg2video", TopicDemuxer: "mpegvideo", Hint: "raw MPEG-2 elementary video stream (muxer: mpeg2video; demuxer: mpegvideo; codec: mpeg2video)"},
	"mxf":  {Category: formatAliasContainer, Confidence: "high", Muxers: []string{"mxf", "mxf_d10", "mxf_opatom"}, Demuxers: []string{"mxf"}, TopicMuxer: "mxf", TopicDemuxer: "mxf", Hint: "Material eXchange Format broadcast container (muxer/demuxer: mxf; typical codecs: mpeg2video/dnxhd/prores/h264/jpeg2000 + pcm)"},
	"gxf":  {Category: formatAliasContainer, Confidence: "high", Muxers: []string{"gxf"}, Demuxers: []string{"gxf"}, TopicMuxer: "gxf", TopicDemuxer: "gxf", Hint: "General eXchange Format broadcast container (muxer/demuxer: gxf; typical codecs: mpeg2video/dvvideo + pcm)"},
	"wtv":  {Category: formatAliasContainer, Confidence: "high", Muxers: []string{"wtv"}, Demuxers: []string{"wtv"}, TopicMuxer: "wtv", TopicDemuxer: "wtv", Hint: "Windows Recorded TV Show container (muxer/demuxer: wtv; typical codecs: mpeg2video/h264 + ac3/mp2)"},
	"dv":   {Category: formatAliasContainer, Confidence: "high", Muxers: []string{"dv"}, Demuxers: []string{"dv"}, TopicMuxer: "dv", TopicDemuxer: "dv", Hint: "Digital Video container (muxer/demuxer: dv; codecs: dvvideo + pcm_s16le)"},
	"dif":  {Category: formatAliasContainer, Confidence: "high", Muxers: []string{"dv"}, Demuxers: []string{"dv"}, TopicMuxer: "dv", TopicDemuxer: "dv", Hint: "Digital Video DIF stream alias (muxer/demuxer: dv; codec: dvvideo)"},

	// AVI / ASF / Windows Media / RealMedia / Ogg / NUT / IVF / Y4M / Misc
	"avi":  {Category: formatAliasContainer, Confidence: "high", Muxers: []string{"avi"}, Demuxers: []string{"avi"}, TopicMuxer: "avi", TopicDemuxer: "avi", Hint: "Audio Video Interleaved container (muxer/demuxer: avi; typical codecs: mpeg4/h264/mjpeg/ffv1 + mp3/ac3/pcm)"},
	"divx": {Category: formatAliasContainer, Confidence: "medium", Muxers: []string{"avi"}, Demuxers: []string{"avi"}, TopicMuxer: "avi", TopicDemuxer: "avi", Hint: "DivX AVI container alias (muxer/demuxer: avi; typical codecs: mpeg4 + mp3/ac3)"},
	"wmv":  {Category: formatAliasContainer, Confidence: "high", Muxers: []string{"asf", "asf_stream"}, Demuxers: []string{"asf"}, TopicMuxer: "asf", TopicDemuxer: "asf", Hint: "Windows Media Video / ASF container (muxer/demuxer: asf; typical codecs: wmv1/wmv2/wmv3/vc1 + wmav2)"},
	"wma":  {Category: formatAliasContainer, Confidence: "high", Muxers: []string{"asf", "asf_stream"}, Demuxers: []string{"asf"}, TopicMuxer: "asf", TopicDemuxer: "asf", Hint: "Windows Media Audio / ASF container (muxer/demuxer: asf; typical codecs: wmav1/wmav2/wmapro)"},
	"asf":  {Category: formatAliasContainer, Confidence: "high", Muxers: []string{"asf", "asf_stream"}, Demuxers: []string{"asf"}, TopicMuxer: "asf", TopicDemuxer: "asf", Hint: "Advanced Systems Format container (muxer/demuxer: asf; typical codecs: wmv2/vc1 + wmav2)"},
	"rm":   {Category: formatAliasContainer, Confidence: "high", Muxers: []string{"rm"}, Demuxers: []string{"rm"}, TopicMuxer: "rm", TopicDemuxer: "rm", Hint: "RealMedia container (muxer/demuxer: rm; typical codecs: rv10/rv20/rv30/rv40 + ac3/cook/ra_144)"},
	"rmvb": {Category: formatAliasContainer, Confidence: "high", Muxers: []string{"rm"}, Demuxers: []string{"rm"}, TopicMuxer: "rm", TopicDemuxer: "rm", Hint: "RealMedia Variable Bitrate container (muxer/demuxer: rm; typical codecs: rv30/rv40 + cook/aac)"},
	"rv":   {Category: formatAliasContainer, Confidence: "medium", Muxers: []string{"rm"}, Demuxers: []string{"rm"}, TopicMuxer: "rm", TopicDemuxer: "rm", Hint: "RealVideo container alias (muxer/demuxer: rm; codecs: rv10/rv20/rv30/rv40)"},
	"ogv":  {Category: formatAliasContainer, Confidence: "high", Muxers: []string{"ogv", "ogg"}, Demuxers: []string{"ogg"}, TopicMuxer: "ogv", TopicDemuxer: "ogg", Hint: "Ogg Video container (muxer: ogv/ogg; demuxer: ogg; typical codecs: libtheora/vp8 + libvorbis/libopus/flac)"},
	"ogm":  {Category: formatAliasContainer, Confidence: "medium", Muxers: []string{"ogg", "ogv"}, Demuxers: []string{"ogg"}, TopicMuxer: "ogg", TopicDemuxer: "ogg", Hint: "Ogg Media container (muxer/demuxer: ogg; typical codecs: theora/mpeg4 + vorbis/opus)"},
	"ogx":  {Category: formatAliasContainer, Confidence: "medium", Muxers: []string{"ogg", "ogv", "oga"}, Demuxers: []string{"ogg"}, TopicMuxer: "ogg", TopicDemuxer: "ogg", Hint: "Ogg multiplexed container (muxer/demuxer: ogg)"},
	"oga":  {Category: formatAliasContainer, Confidence: "high", Muxers: []string{"oga", "ogg", "opus", "spx"}, Demuxers: []string{"ogg"}, TopicMuxer: "oga", TopicDemuxer: "ogg", Hint: "Ogg Audio container (muxer: oga/ogg/opus; demuxer: ogg; typical codecs: libvorbis/libopus/flac/libspeex)"},
	"ogg":  {Category: formatAliasContainer, Confidence: "high", Muxers: []string{"ogg", "oga", "ogv", "opus", "spx"}, Demuxers: []string{"ogg"}, TopicMuxer: "ogg", TopicDemuxer: "ogg", Hint: "Ogg container (muxer: ogg/ogv/oga/opus; demuxer: ogg; typical codecs: libtheora + libvorbis/libopus/flac)"},
	"swf":  {Category: formatAliasContainer, Confidence: "high", Muxers: []string{"swf", "avm2"}, Demuxers: []string{"swf"}, TopicMuxer: "swf", TopicDemuxer: "swf", Hint: "ShockWave Flash container (muxer/demuxer: swf; typical codecs: flv1/vp6f + mp3)"},
	"ivf":  {Category: formatAliasContainer, Confidence: "high", Muxers: []string{"ivf"}, Demuxers: []string{"ivf"}, TopicMuxer: "ivf", TopicDemuxer: "ivf", Hint: "On2 IVF video container (muxer/demuxer: ivf; typical codecs: vp8/vp9/av1)"},
	"nut":  {Category: formatAliasContainer, Confidence: "high", Muxers: []string{"nut"}, Demuxers: []string{"nut"}, TopicMuxer: "nut", TopicDemuxer: "nut", Hint: "NUT open multimedia container (muxer/demuxer: nut; supports most FFmpeg video/audio/subtitle codecs)"},
	"y4m":  {Category: formatAliasElementaryStream, Confidence: "high", Muxers: []string{"yuv4mpegpipe"}, Demuxers: []string{"yuv4mpegpipe"}, ElementaryStreams: []string{"yuv4mpegpipe"}, TopicMuxer: "yuv4mpegpipe", TopicDemuxer: "yuv4mpegpipe", Hint: "YUV4MPEG2 uncompressed video stream (muxer/demuxer: yuv4mpegpipe; codec: rawvideo)"},
	"yuv":  {Category: formatAliasElementaryStream, Confidence: "high", Muxers: []string{"rawvideo"}, Demuxers: []string{"rawvideo"}, ElementaryStreams: []string{"rawvideo"}, TopicMuxer: "rawvideo", TopicDemuxer: "rawvideo", Hint: "raw uncompressed planar YUV video (muxer/demuxer: rawvideo; codec: rawvideo)"},
	"bik":  {Category: formatAliasContainer, Confidence: "high", Demuxers: []string{"bink"}, TopicDemuxer: "bink", Hint: "Bink Video game container (demuxer: bink; decoder: binkvideo)"},

	// Still & Animated Image Formats (image2 + dedicated muxers/pipe demuxers)
	"jpg":    {Category: formatAliasImage, Confidence: "high", Muxers: []string{"image2", "image2pipe", "mjpeg", "mpjpeg"}, Demuxers: []string{"image2", "image2pipe", "jpeg_pipe", "mjpeg", "jpeg_mpf"}, TopicMuxer: "image2", TopicDemuxer: "image2", Hint: "JPEG still image (muxer: image2 with .jpg/.jpeg, or mjpeg; demuxer: image2/jpeg_pipe; codec: mjpeg)"},
	"jpeg":   {Category: formatAliasImage, Confidence: "high", Muxers: []string{"image2", "image2pipe", "mjpeg", "mpjpeg"}, Demuxers: []string{"image2", "image2pipe", "jpeg_pipe", "mjpeg", "jpeg_mpf"}, TopicMuxer: "image2", TopicDemuxer: "image2", Hint: "JPEG still image (muxer: image2 with .jpg/.jpeg, or mjpeg; demuxer: image2/jpeg_pipe; codec: mjpeg)"},
	"jpe":    {Category: formatAliasImage, Confidence: "high", Muxers: []string{"image2", "image2pipe", "mjpeg"}, Demuxers: []string{"image2", "image2pipe", "jpeg_pipe", "mjpeg"}, TopicMuxer: "image2", TopicDemuxer: "image2", Hint: "JPEG still image alias (muxer: image2/mjpeg; demuxer: image2/jpeg_pipe; codec: mjpeg)"},
	"jfif":   {Category: formatAliasImage, Confidence: "high", Muxers: []string{"image2", "image2pipe", "mjpeg"}, Demuxers: []string{"image2", "image2pipe", "jpeg_pipe", "mjpeg"}, TopicMuxer: "image2", TopicDemuxer: "image2", Hint: "JPEG File Interchange Format (muxer: image2/mjpeg; demuxer: image2/jpeg_pipe; codec: mjpeg)"},
	"png":    {Category: formatAliasImage, Confidence: "high", Muxers: []string{"image2", "image2pipe", "apng"}, Demuxers: []string{"image2", "image2pipe", "png_pipe", "apng"}, TopicMuxer: "image2", TopicDemuxer: "image2", Hint: "PNG still image (muxer: image2 with .png, or apng for animated; demuxer: image2/png_pipe/apng; codec: png)"},
	"apng":   {Category: formatAliasImage, Confidence: "high", Muxers: []string{"apng", "image2"}, Demuxers: []string{"apng", "image2", "png_pipe"}, TopicMuxer: "apng", TopicDemuxer: "apng", Hint: "Animated PNG (muxer/demuxer: apng; codec: apng)"},
	"jxl":    {Category: formatAliasImage, Confidence: "high", Muxers: []string{"image2", "image2pipe"}, Demuxers: []string{"image2", "image2pipe", "jpegxl_anim", "jpegxl_pipe"}, TopicMuxer: "image2", TopicDemuxer: "jpegxl_anim", Hint: "JPEG XL image (muxer: image2 with .jxl; demuxer: jpegxl_anim/jpegxl_pipe/image2; codec: jpegxl / libjxl)"},
	"jpegxl": {Category: formatAliasImage, Confidence: "high", Muxers: []string{"image2", "image2pipe"}, Demuxers: []string{"image2", "image2pipe", "jpegxl_anim", "jpegxl_pipe"}, TopicMuxer: "image2", TopicDemuxer: "jpegxl_anim", Hint: "JPEG XL image (muxer: image2 with .jxl; demuxer: jpegxl_anim/jpegxl_pipe/image2; codec: jpegxl / libjxl)"},
	"webp":   {Category: formatAliasImage, Confidence: "high", Muxers: []string{"webp", "image2"}, Demuxers: []string{"webp_anim", "webp_pipe", "image2"}, TopicMuxer: "webp", TopicDemuxer: "webp_pipe", Hint: "WebP image/animation (muxer: webp; demuxer: webp_pipe/webp_anim/image2; codecs: libwebp / libwebp_anim)"},
	"gif":    {Category: formatAliasImage, Confidence: "high", Muxers: []string{"gif", "image2"}, Demuxers: []string{"gif", "gif_pipe", "image2"}, TopicMuxer: "gif", TopicDemuxer: "gif", Hint: "GIF image/animation (muxer/demuxer: gif/gif_pipe; codec: gif)"},
	"avif":   {Category: formatAliasImage, Confidence: "high", Muxers: []string{"avif", "image2"}, Demuxers: []string{"mov,mp4,m4a,3gp,3g2,mj2", "image2"}, TopicMuxer: "avif", TopicDemuxer: "mov", Hint: "AV1 Image File Format (muxer: avif; demuxer: mov,mp4,m4a,3gp,3g2,mj2; codecs: av1 / libaom-av1 / libsvtav1)"},
	"heic":   {Category: formatAliasImage, Confidence: "medium", Muxers: []string{"mp4", "image2"}, Demuxers: []string{"mov,mp4,m4a,3gp,3g2,mj2", "image2"}, TopicMuxer: "mp4", TopicDemuxer: "mov", Hint: "HEIF/HEIC image (ISO BMFF demuxer: mov,mp4,m4a,3gp,3g2,mj2; codec: hevc / libx265)"},
	"heif":   {Category: formatAliasImage, Confidence: "medium", Muxers: []string{"mp4", "image2"}, Demuxers: []string{"mov,mp4,m4a,3gp,3g2,mj2", "image2"}, TopicMuxer: "mp4", TopicDemuxer: "mov", Hint: "HEIF image (ISO BMFF demuxer: mov,mp4,m4a,3gp,3g2,mj2; codec: hevc / av1)"},
	"bmp":    {Category: formatAliasImage, Confidence: "high", Muxers: []string{"image2", "image2pipe"}, Demuxers: []string{"image2", "image2pipe", "bmp_pipe"}, TopicMuxer: "image2", TopicDemuxer: "image2", Hint: "BMP bitmap image (muxer: image2 with .bmp; demuxer: image2/bmp_pipe; codec: bmp)"},
	"tif":    {Category: formatAliasImage, Confidence: "high", Muxers: []string{"image2", "image2pipe"}, Demuxers: []string{"image2", "image2pipe", "tiff_pipe"}, TopicMuxer: "image2", TopicDemuxer: "image2", Hint: "TIFF image (muxer: image2 with .tif/.tiff; demuxer: image2/tiff_pipe; codec: tiff)"},
	"tiff":   {Category: formatAliasImage, Confidence: "high", Muxers: []string{"image2", "image2pipe"}, Demuxers: []string{"image2", "image2pipe", "tiff_pipe"}, TopicMuxer: "image2", TopicDemuxer: "image2", Hint: "TIFF image (muxer: image2 with .tif/.tiff; demuxer: image2/tiff_pipe; codec: tiff)"},
	"tga":    {Category: formatAliasImage, Confidence: "high", Muxers: []string{"image2", "image2pipe"}, Demuxers: []string{"image2", "image2pipe"}, TopicMuxer: "image2", TopicDemuxer: "image2", Hint: "Truevision TGA image (muxer/demuxer: image2 with .tga; codec: targa)"},
	"targa":  {Category: formatAliasImage, Confidence: "high", Muxers: []string{"image2", "image2pipe"}, Demuxers: []string{"image2", "image2pipe"}, TopicMuxer: "image2", TopicDemuxer: "image2", Hint: "Truevision TGA image (muxer/demuxer: image2 with .tga; codec: targa)"},
	"jp2":    {Category: formatAliasImage, Confidence: "high", Muxers: []string{"image2", "image2pipe"}, Demuxers: []string{"image2", "image2pipe", "j2k_pipe", "mjpeg_2000"}, TopicMuxer: "image2", TopicDemuxer: "j2k_pipe", Hint: "JPEG 2000 image (muxer: image2 with .jp2/.j2k; demuxer: j2k_pipe/image2; codec: jpeg2000 / libopenjpeg)"},
	"j2k":    {Category: formatAliasImage, Confidence: "high", Muxers: []string{"image2", "image2pipe"}, Demuxers: []string{"image2", "image2pipe", "j2k_pipe", "mjpeg_2000"}, TopicMuxer: "image2", TopicDemuxer: "j2k_pipe", Hint: "JPEG 2000 codestream (muxer: image2 with .j2k; demuxer: j2k_pipe/image2; codec: jpeg2000 / libopenjpeg)"},
	"jls":    {Category: formatAliasImage, Confidence: "high", Muxers: []string{"image2", "image2pipe"}, Demuxers: []string{"image2", "image2pipe", "jpegls_pipe"}, TopicMuxer: "image2", TopicDemuxer: "jpegls_pipe", Hint: "JPEG-LS lossless image (muxer: image2 with .jls; demuxer: jpegls_pipe/image2; codec: jpegls)"},
	"jxs":    {Category: formatAliasImage, Confidence: "high", Muxers: []string{"image2", "image2pipe"}, Demuxers: []string{"image2", "image2pipe", "jpegxs_pipe"}, TopicMuxer: "image2", TopicDemuxer: "jpegxs_pipe", Hint: "JPEG XS image (muxer: image2 with .jxs; demuxer: jpegxs_pipe/image2; codec: jpegxs)"},
	"exr":    {Category: formatAliasImage, Confidence: "high", Muxers: []string{"image2", "image2pipe"}, Demuxers: []string{"image2", "image2pipe", "exr_pipe"}, TopicMuxer: "image2", TopicDemuxer: "exr_pipe", Hint: "OpenEXR HDR image (muxer: image2 with .exr; demuxer: exr_pipe/image2; codec: exr)"},
	"dpx":    {Category: formatAliasImage, Confidence: "high", Muxers: []string{"image2", "image2pipe"}, Demuxers: []string{"image2", "image2pipe", "dpx_pipe"}, TopicMuxer: "image2", TopicDemuxer: "dpx_pipe", Hint: "DPX cinema image (muxer: image2 with .dpx; demuxer: dpx_pipe/image2; codec: dpx)"},
	"qoi":    {Category: formatAliasImage, Confidence: "high", Muxers: []string{"image2", "image2pipe"}, Demuxers: []string{"image2", "image2pipe", "qoi_pipe"}, TopicMuxer: "image2", TopicDemuxer: "qoi_pipe", Hint: "Quite OK Image (muxer: image2 with .qoi; demuxer: qoi_pipe/image2; codec: qoi)"},
	"hdr":    {Category: formatAliasImage, Confidence: "high", Muxers: []string{"image2", "image2pipe"}, Demuxers: []string{"image2", "image2pipe", "hdr_pipe"}, TopicMuxer: "image2", TopicDemuxer: "hdr_pipe", Hint: "Radiance HDR image (muxer: image2 with .hdr; demuxer: hdr_pipe/image2; codec: hdr)"},
	"ppm":    {Category: formatAliasImage, Confidence: "high", Muxers: []string{"image2", "image2pipe"}, Demuxers: []string{"image2", "image2pipe", "ppm_pipe"}, TopicMuxer: "image2", TopicDemuxer: "ppm_pipe", Hint: "Portable Pixmap image (muxer: image2 with .ppm; demuxer: ppm_pipe/image2; codec: ppm)"},
	"pgm":    {Category: formatAliasImage, Confidence: "high", Muxers: []string{"image2", "image2pipe"}, Demuxers: []string{"image2", "image2pipe", "pgm_pipe"}, TopicMuxer: "image2", TopicDemuxer: "pgm_pipe", Hint: "Portable Graymap image (muxer: image2 with .pgm; demuxer: pgm_pipe/image2; codec: pgm)"},
	"pbm":    {Category: formatAliasImage, Confidence: "high", Muxers: []string{"image2", "image2pipe"}, Demuxers: []string{"image2", "image2pipe", "pbm_pipe"}, TopicMuxer: "image2", TopicDemuxer: "pbm_pipe", Hint: "Portable Bitmap image (muxer: image2 with .pbm; demuxer: pbm_pipe/image2; codec: pbm)"},
	"pam":    {Category: formatAliasImage, Confidence: "high", Muxers: []string{"image2", "image2pipe"}, Demuxers: []string{"image2", "image2pipe", "pam_pipe"}, TopicMuxer: "image2", TopicDemuxer: "pam_pipe", Hint: "Portable Arbitrary Map image (muxer: image2 with .pam; demuxer: pam_pipe/image2; codec: pam)"},
	"ico":    {Category: formatAliasImage, Confidence: "high", Muxers: []string{"ico", "image2"}, Demuxers: []string{"ico", "image2"}, TopicMuxer: "ico", TopicDemuxer: "ico", Hint: "Microsoft Windows Icon (muxer/demuxer: ico; codecs: bmp/png)"},
	"svg":    {Category: formatAliasImage, Confidence: "high", Demuxers: []string{"svg_pipe"}, TopicDemuxer: "svg_pipe", Hint: "Scalable Vector Graphics (demuxer: svg_pipe; decoder: librsvg)"},
	"psd":    {Category: formatAliasImage, Confidence: "high", Demuxers: []string{"psd_pipe"}, TopicDemuxer: "psd_pipe", Hint: "Adobe Photoshop Document (demuxer: psd_pipe; decoder: psd)"},
	"dds":    {Category: formatAliasImage, Confidence: "high", Demuxers: []string{"dds_pipe"}, TopicDemuxer: "dds_pipe", Hint: "DirectDraw Surface texture (demuxer: dds_pipe; decoder: dds)"},

	// Audio Formats
	"aac":  {Category: formatAliasAudio, Confidence: "high", Muxers: []string{"adts", "latm"}, Demuxers: []string{"aac"}, TopicMuxer: "adts", TopicDemuxer: "aac", Hint: "ADTS AAC audio stream (muxer: adts/latm; demuxer: aac; codec: aac)"},
	"mp3":  {Category: formatAliasAudio, Confidence: "high", Muxers: []string{"mp3"}, Demuxers: []string{"mp3"}, TopicMuxer: "mp3", TopicDemuxer: "mp3", Hint: "MPEG Layer-3 audio (muxer/demuxer: mp3; codec: libmp3lame/mp3; supports ID3 cover art)"},
	"flac": {Category: formatAliasAudio, Confidence: "high", Muxers: []string{"flac"}, Demuxers: []string{"flac"}, TopicMuxer: "flac", TopicDemuxer: "flac", Hint: "Free Lossless Audio Codec (muxer/demuxer: flac; codec: flac; supports attached cover art)"},
	"wav":  {Category: formatAliasAudio, Confidence: "high", Muxers: []string{"wav", "w64"}, Demuxers: []string{"wav", "w64"}, TopicMuxer: "wav", TopicDemuxer: "wav", Hint: "WAVE / RIFF audio (muxer/demuxer: wav; typical codecs: pcm_s16le/pcm_s24le/pcm_f32le)"},
	"wave": {Category: formatAliasAudio, Confidence: "high", Muxers: []string{"wav", "w64"}, Demuxers: []string{"wav", "w64"}, TopicMuxer: "wav", TopicDemuxer: "wav", Hint: "WAVE / RIFF audio alias (muxer/demuxer: wav; typical codecs: pcm_s16le/pcm_s24le/pcm_f32le)"},
	"aif":  {Category: formatAliasAudio, Confidence: "high", Muxers: []string{"aiff"}, Demuxers: []string{"aiff"}, TopicMuxer: "aiff", TopicDemuxer: "aiff", Hint: "Audio IFF (muxer/demuxer: aiff; typical codecs: pcm_s16be/pcm_s24be)"},
	"aifc": {Category: formatAliasAudio, Confidence: "high", Muxers: []string{"aiff"}, Demuxers: []string{"aiff"}, TopicMuxer: "aiff", TopicDemuxer: "aiff", Hint: "Audio IFF-C alias (muxer/demuxer: aiff)"},
	"opus": {Category: formatAliasAudio, Confidence: "high", Muxers: []string{"opus"}, Demuxers: []string{"ogg"}, TopicMuxer: "opus", TopicDemuxer: "ogg", Hint: "Ogg Opus audio (muxer: opus; demuxer: ogg; codec: libopus)"},
	"alac": {Category: formatAliasAudio, Confidence: "medium", Muxers: []string{"ipod", "mp4", "caf"}, Demuxers: []string{"mov,mp4,m4a,3gp,3g2,mj2", "caf"}, TopicMuxer: "ipod", TopicDemuxer: "mov", Hint: "Apple Lossless Audio (containers: ipod/m4a/mp4/caf/mov; codec: alac)"},
	"thd":  {Category: formatAliasAudio, Confidence: "high", Muxers: []string{"truehd", "mlp"}, Demuxers: []string{"truehd", "mlp"}, TopicMuxer: "truehd", TopicDemuxer: "truehd", Hint: "Dolby TrueHD lossless audio (muxer/demuxer: truehd; codec: truehd)"},

	// Subtitle Formats
	"srt":    {Category: formatAliasSubtitle, Confidence: "high", Muxers: []string{"srt"}, Demuxers: []string{"srt"}, TopicMuxer: "srt", TopicDemuxer: "srt", Hint: "SubRip subtitle (muxer/demuxer: srt; codec: subrip / srt)"},
	"subrip": {Category: formatAliasSubtitle, Confidence: "high", Muxers: []string{"srt"}, Demuxers: []string{"srt"}, TopicMuxer: "srt", TopicDemuxer: "srt", Hint: "SubRip subtitle alias (muxer/demuxer: srt; codec: subrip / srt)"},
	"ssa":    {Category: formatAliasSubtitle, Confidence: "high", Muxers: []string{"ass"}, Demuxers: []string{"ass"}, TopicMuxer: "ass", TopicDemuxer: "ass", Hint: "SubStation Alpha subtitle (muxer/demuxer: ass; codec: ass / ssa)"},
	"ass":    {Category: formatAliasSubtitle, Confidence: "high", Muxers: []string{"ass"}, Demuxers: []string{"ass"}, TopicMuxer: "ass", TopicDemuxer: "ass", Hint: "Advanced SubStation Alpha subtitle (muxer/demuxer: ass; codec: ass)"},
	"vtt":    {Category: formatAliasSubtitle, Confidence: "high", Muxers: []string{"webvtt"}, Demuxers: []string{"webvtt"}, TopicMuxer: "webvtt", TopicDemuxer: "webvtt", Hint: "WebVTT subtitle (muxer/demuxer: webvtt; codec: webvtt)"},
	"pgs":    {Category: formatAliasSubtitle, Confidence: "high", Muxers: []string{"sup"}, Demuxers: []string{"sup"}, TopicMuxer: "sup", TopicDemuxer: "sup", Hint: "Blu-ray HDMV PGS bitmap subtitle (muxer/demuxer: sup; codec: hdmv_pgs_subtitle)"},
	"idx":    {Category: formatAliasSubtitle, Confidence: "high", Demuxers: []string{"vobsub"}, TopicDemuxer: "vobsub", Hint: "DVD VobSub bitmap subtitle (demuxer: vobsub; codec: dvd_subtitle)"},

	// Raw Video Elementary Stream Aliases
	"avc":  {Category: formatAliasElementaryStream, Confidence: "high", Muxers: []string{"h264"}, Demuxers: []string{"h264"}, ElementaryStreams: []string{"h264"}, TopicMuxer: "h264", TopicDemuxer: "h264", Hint: "raw H.264/AVC Annex B elementary stream (muxer/demuxer: h264; encoders: libx264/libopenh264/h264_nvenc)"},
	"264":  {Category: formatAliasElementaryStream, Confidence: "high", Muxers: []string{"h264"}, Demuxers: []string{"h264"}, ElementaryStreams: []string{"h264"}, TopicMuxer: "h264", TopicDemuxer: "h264", Hint: "raw H.264/AVC Annex B elementary stream (muxer/demuxer: h264)"},
	"h265": {Category: formatAliasElementaryStream, Confidence: "high", Muxers: []string{"hevc"}, Demuxers: []string{"hevc"}, ElementaryStreams: []string{"hevc"}, TopicMuxer: "hevc", TopicDemuxer: "hevc", Hint: "raw H.265/HEVC Annex B elementary stream (muxer/demuxer: hevc; encoders: libx265/hevc_nvenc)"},
	"265":  {Category: formatAliasElementaryStream, Confidence: "high", Muxers: []string{"hevc"}, Demuxers: []string{"hevc"}, ElementaryStreams: []string{"hevc"}, TopicMuxer: "hevc", TopicDemuxer: "hevc", Hint: "raw H.265/HEVC Annex B elementary stream (muxer/demuxer: hevc)"},
	"h266": {Category: formatAliasElementaryStream, Confidence: "high", Muxers: []string{"vvc"}, Demuxers: []string{"vvc"}, ElementaryStreams: []string{"vvc"}, TopicMuxer: "vvc", TopicDemuxer: "vvc", Hint: "raw H.266/VVC elementary stream (muxer/demuxer: vvc; encoder: libvvenc)"},
	"266":  {Category: formatAliasElementaryStream, Confidence: "high", Muxers: []string{"vvc"}, Demuxers: []string{"vvc"}, ElementaryStreams: []string{"vvc"}, TopicMuxer: "vvc", TopicDemuxer: "vvc", Hint: "raw H.266/VVC elementary stream (muxer/demuxer: vvc)"},
	"av1":  {Category: formatAliasElementaryStream, Confidence: "medium", Muxers: []string{"obu", "ivf"}, Demuxers: []string{"av1", "obu", "ivf"}, ElementaryStreams: []string{"av1", "obu"}, TopicMuxer: "obu", TopicDemuxer: "av1", Hint: "raw AV1 elementary stream (demuxer: av1; muxer/demuxer: obu/ivf; encoders: libsvtav1/libaom-av1/av1_nvenc)"},
}

func isFormatAliasKind(kind string) bool {
	switch kind {
	case "formats", "muxers", "demuxers":
		return true
	default:
		return false
	}
}

func lookupFormatAlias(raw string) (formatAliasEntry, string, bool) {
	key := strings.ToLower(strings.TrimPrefix(strings.TrimSpace(raw), "."))
	if key == "" {
		return formatAliasEntry{}, "", false
	}
	entry, ok := formatMatchAliases[key]
	return entry, key, ok
}

// formatEntryMatchesAlias checks whether an FFmpeg format entry name (e.g.
// "matroska,webm" or "mov,mp4,m4a,3gp,3g2,mj2" or "image2") matches any
// canonical format target in targets.
func formatEntryMatchesAlias(entryName string, targets []string) bool {
	if len(targets) == 0 {
		return false
	}
	lowerName := strings.ToLower(strings.TrimSpace(entryName))
	if lowerName == "" {
		return false
	}
	for _, target := range targets {
		lowerTarget := strings.ToLower(target)
		if lowerName == lowerTarget {
			return true
		}
		if strings.Contains(lowerName, ",") {
			for tok := range strings.SplitSeq(lowerName, ",") {
				if strings.TrimSpace(tok) == lowerTarget {
					return true
				}
			}
		}
	}
	return false
}

// resolveFormatTopicAlias resolves user-friendly format extension aliases
// (such as format=mkv, format=jpg, format=jxl, format=ts, format=vtt) to real
// FFmpeg muxer and demuxer help topic names.
func resolveFormatTopicAlias(raw string) (muxer, demuxer, hint string, ok bool) {
	entry, key, found := lookupFormatAlias(raw)
	if !found || (entry.TopicMuxer == "" && entry.TopicDemuxer == "") {
		return "", "", "", false
	}
	return entry.TopicMuxer, entry.TopicDemuxer, key + " -> " + entry.Hint, true
}
