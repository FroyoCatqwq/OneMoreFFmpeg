package capabilities

import "strings"

// formatAliasEntry maps a common container, image, audio, subtitle, or raw
// elementary stream extension/alias to the real FFmpeg -formats/-muxers/-demuxers
// names and a concise human hint describing the FFmpeg muxer/demuxer and codecs.
// Grounded in FFmpeg's declared formats plus standard video/media containers
// (Wikipedia Video file format & Comparison of video container formats).
type formatAliasEntry struct {
	Formats      []string // canonical FFmpeg format/muxer/demuxer names to match
	TopicMuxer   string   // muxer name for `capabilities topic format=<alias>`
	TopicDemuxer string   // demuxer name for `capabilities topic format=<alias>`
	Hint         string   // human-readable explanation of muxer, demuxer, and typical codecs
}

var formatMatchAliases = map[string]formatAliasEntry{
	// Matroska / WebM
	"mkv":  {Formats: []string{"matroska", "matroska,webm"}, TopicMuxer: "matroska", TopicDemuxer: "matroska", Hint: "Matroska video container (muxer: matroska; demuxer: matroska,webm; typical codecs: h264/hevc/av1/vp9 + aac/opus/flac + ass/srt/hdmv_pgs_subtitle)"},
	"mk3d": {Formats: []string{"matroska", "matroska,webm"}, TopicMuxer: "matroska", TopicDemuxer: "matroska", Hint: "Matroska 3D video container (muxer: matroska; demuxer: matroska,webm)"},
	"mka":  {Formats: []string{"matroska", "matroska,webm"}, TopicMuxer: "matroska", TopicDemuxer: "matroska", Hint: "Matroska audio container (muxer: matroska; demuxer: matroska,webm; typical codecs: aac/opus/flac/vorbis/ac3 + cover art)"},
	"mks":  {Formats: []string{"matroska", "matroska,webm"}, TopicMuxer: "matroska", TopicDemuxer: "matroska", Hint: "Matroska subtitle container (muxer: matroska; demuxer: matroska,webm; typical codecs: ass/srt/hdmv_pgs_subtitle)"},
	"webm": {Formats: []string{"webm", "matroska,webm", "webm_chunk", "webm_dash_manifest"}, TopicMuxer: "webm", TopicDemuxer: "matroska", Hint: "WebM container (muxer: webm; demuxer: matroska,webm; typical codecs: vp8/vp9/av1 + vorbis/opus + webvtt)"},

	// ISO BMFF / MP4 / QuickTime / 3GPP / Flash
	"mp4":   {Formats: []string{"mp4", "mov,mp4,m4a,3gp,3g2,mj2", "ipod", "psp"}, TopicMuxer: "mp4", TopicDemuxer: "mov", Hint: "MPEG-4 Part 14 container (muxer: mp4; demuxer: mov,mp4,m4a,3gp,3g2,mj2; typical codecs: h264/hevc/av1/mpeg4 + aac/mp3/ac3/opus + mov_text)"},
	"m4v":   {Formats: []string{"mp4", "mov,mp4,m4a,3gp,3g2,mj2", "m4v", "ipod"}, TopicMuxer: "mp4", TopicDemuxer: "mov", Hint: "MPEG-4 video container / raw MPEG-4 video (container muxer: mp4; raw muxer: m4v; typical codecs: h264/hevc/mpeg4 + aac)"},
	"m4a":   {Formats: []string{"ipod", "mp4", "mov,mp4,m4a,3gp,3g2,mj2"}, TopicMuxer: "ipod", TopicDemuxer: "mov", Hint: "MPEG-4 audio container (muxer: ipod/mp4; demuxer: mov,mp4,m4a,3gp,3g2,mj2; typical codecs: aac/alac + mjpeg/png cover art)"},
	"m4b":   {Formats: []string{"ipod", "mp4", "mov,mp4,m4a,3gp,3g2,mj2"}, TopicMuxer: "ipod", TopicDemuxer: "mov", Hint: "MPEG-4 audiobook container (muxer: ipod/mp4; demuxer: mov,mp4,m4a,3gp,3g2,mj2; typical codec: aac)"},
	"m4p":   {Formats: []string{"ipod", "mp4", "mov,mp4,m4a,3gp,3g2,mj2"}, TopicMuxer: "ipod", TopicDemuxer: "mov", Hint: "MPEG-4 protected audio container (ISO BMFF demuxer: mov,mp4,m4a,3gp,3g2,mj2)"},
	"mov":   {Formats: []string{"mov", "mov,mp4,m4a,3gp,3g2,mj2"}, TopicMuxer: "mov", TopicDemuxer: "mov", Hint: "QuickTime File Format (muxer: mov; demuxer: mov,mp4,m4a,3gp,3g2,mj2; typical codecs: prores/h264/hevc/dnxhd + pcm/aac/alac)"},
	"qt":    {Formats: []string{"mov", "mov,mp4,m4a,3gp,3g2,mj2"}, TopicMuxer: "mov", TopicDemuxer: "mov", Hint: "QuickTime File Format alias (muxer: mov; demuxer: mov,mp4,m4a,3gp,3g2,mj2)"},
	"3gp":   {Formats: []string{"3gp", "mov,mp4,m4a,3gp,3g2,mj2"}, TopicMuxer: "3gp", TopicDemuxer: "mov", Hint: "3GPP multimedia container (muxer: 3gp; demuxer: mov,mp4,m4a,3gp,3g2,mj2; typical codecs: h263/h264/mpeg4 + amr_nb/aac)"},
	"3gpp":  {Formats: []string{"3gp", "mov,mp4,m4a,3gp,3g2,mj2"}, TopicMuxer: "3gp", TopicDemuxer: "mov", Hint: "3GPP multimedia container alias (muxer: 3gp; demuxer: mov,mp4,m4a,3gp,3g2,mj2)"},
	"3g2":   {Formats: []string{"3g2", "mov,mp4,m4a,3gp,3g2,mj2"}, TopicMuxer: "3g2", TopicDemuxer: "mov", Hint: "3GPP2 multimedia container (muxer: 3g2; demuxer: mov,mp4,m4a,3gp,3g2,mj2; typical codecs: h263/h264/mpeg4 + aac/amr_nb)"},
	"3gp2":  {Formats: []string{"3g2", "mov,mp4,m4a,3gp,3g2,mj2"}, TopicMuxer: "3g2", TopicDemuxer: "mov", Hint: "3GPP2 multimedia container alias (muxer: 3g2; demuxer: mov,mp4,m4a,3gp,3g2,mj2)"},
	"3gpp2": {Formats: []string{"3g2", "mov,mp4,m4a,3gp,3g2,mj2"}, TopicMuxer: "3g2", TopicDemuxer: "mov", Hint: "3GPP2 multimedia container alias (muxer: 3g2; demuxer: mov,mp4,m4a,3gp,3g2,mj2)"},
	"f4v":   {Formats: []string{"f4v", "mov,mp4,m4a,3gp,3g2,mj2", "flv"}, TopicMuxer: "f4v", TopicDemuxer: "mov", Hint: "Adobe Flash F4V / ISO BMFF container (muxer: f4v; demuxer: mov,mp4,m4a,3gp,3g2,mj2; typical codecs: h264 + aac)"},
	"f4p":   {Formats: []string{"f4v", "mov,mp4,m4a,3gp,3g2,mj2"}, TopicMuxer: "f4v", TopicDemuxer: "mov", Hint: "Adobe Flash F4P protected video container (muxer: f4v; demuxer: mov,mp4,m4a,3gp,3g2,mj2)"},
	"f4a":   {Formats: []string{"f4v", "ipod", "mov,mp4,m4a,3gp,3g2,mj2"}, TopicMuxer: "f4v", TopicDemuxer: "mov", Hint: "Adobe Flash F4A audio container (muxer: f4v/ipod; demuxer: mov,mp4,m4a,3gp,3g2,mj2; typical codec: aac)"},
	"f4b":   {Formats: []string{"f4v", "ipod", "mov,mp4,m4a,3gp,3g2,mj2"}, TopicMuxer: "f4v", TopicDemuxer: "mov", Hint: "Adobe Flash F4B audiobook container (muxer: f4v/ipod; demuxer: mov,mp4,m4a,3gp,3g2,mj2; typical codec: aac)"},
	"flv":   {Formats: []string{"flv", "live_flv"}, TopicMuxer: "flv", TopicDemuxer: "flv", Hint: "Flash Video container (muxer/demuxer: flv; typical codecs: flv1/h264/hevc + mp3/aac)"},
	"mj2":   {Formats: []string{"mov,mp4,m4a,3gp,3g2,mj2", "mjpeg_2000"}, TopicDemuxer: "mov", Hint: "Motion JPEG 2000 container (demuxer: mov,mp4,m4a,3gp,3g2,mj2; codec: jpeg2000)"},

	// MPEG Transport / Program / Broadcast / Optical
	"ts":   {Formats: []string{"mpegts", "mpegtsraw", "rtp_mpegts"}, TopicMuxer: "mpegts", TopicDemuxer: "mpegts", Hint: "MPEG-2 Transport Stream (muxer/demuxer: mpegts; typical codecs: h264/hevc/mpeg2video/avs2 + aac/ac3/mp2 + dvbsub/pgs)"},
	"m2ts": {Formats: []string{"mpegts", "mpegtsraw"}, TopicMuxer: "mpegts", TopicDemuxer: "mpegts", Hint: "Blu-ray BDAV MPEG-2 Transport Stream (muxer/demuxer: mpegts; typical codecs: h264/hevc/vc1/mpeg2video + ac3/dts/pcm/truehd + hdmv_pgs_subtitle)"},
	"mts":  {Formats: []string{"mpegts", "mpegtsraw"}, TopicMuxer: "mpegts", TopicDemuxer: "mpegts", Hint: "AVCHD MPEG-2 Transport Stream (muxer/demuxer: mpegts; typical codecs: h264 + ac3/pcm)"},
	"m2t":  {Formats: []string{"mpegts", "mpegtsraw"}, TopicMuxer: "mpegts", TopicDemuxer: "mpegts", Hint: "HDV MPEG-2 Transport Stream (muxer/demuxer: mpegts; typical codecs: mpeg2video + mp2)"},
	"mpg":  {Formats: []string{"mpeg", "vcd", "svcd", "dvd", "vob", "mpegvideo", "mpeg1video", "mpeg2video"}, TopicMuxer: "mpeg", TopicDemuxer: "mpeg", Hint: "MPEG-1/MPEG-2 Program Stream (muxer: mpeg/vob/dvd/svcd/vcd; demuxer: mpeg; typical codecs: mpeg1video/mpeg2video + mp2/ac3)"},
	"mpeg": {Formats: []string{"mpeg", "vcd", "svcd", "dvd", "vob", "mpegvideo", "mpeg1video", "mpeg2video"}, TopicMuxer: "mpeg", TopicDemuxer: "mpeg", Hint: "MPEG-1/MPEG-2 Program Stream (muxer: mpeg/vob/dvd/svcd/vcd; demuxer: mpeg; typical codecs: mpeg1video/mpeg2video + mp2/ac3)"},
	"mpe":  {Formats: []string{"mpeg", "mpegvideo"}, TopicMuxer: "mpeg", TopicDemuxer: "mpeg", Hint: "MPEG-1/MPEG-2 Program Stream alias (muxer/demuxer: mpeg; codecs: mpeg1video/mpeg2video + mp2)"},
	"m2p":  {Formats: []string{"mpeg", "vob", "dvd"}, TopicMuxer: "mpeg", TopicDemuxer: "mpeg", Hint: "MPEG-2 Program Stream (muxer: mpeg/vob/dvd; demuxer: mpeg; codecs: mpeg2video + mp2/ac3)"},
	"vob":  {Formats: []string{"vob", "dvd", "mpeg"}, TopicMuxer: "vob", TopicDemuxer: "mpeg", Hint: "DVD-Video Object container (muxer: vob/dvd; demuxer: mpeg; typical codecs: mpeg2video + ac3/pcm/mp2 + dvd_subtitle)"},
	"m1v":  {Formats: []string{"mpeg1video", "mpegvideo"}, TopicMuxer: "mpeg1video", TopicDemuxer: "mpegvideo", Hint: "raw MPEG-1 elementary video stream (muxer: mpeg1video; demuxer: mpegvideo; codec: mpeg1video)"},
	"m2v":  {Formats: []string{"mpeg2video", "mpegvideo"}, TopicMuxer: "mpeg2video", TopicDemuxer: "mpegvideo", Hint: "raw MPEG-2 elementary video stream (muxer: mpeg2video; demuxer: mpegvideo; codec: mpeg2video)"},
	"mxf":  {Formats: []string{"mxf", "mxf_d10", "mxf_opatom"}, TopicMuxer: "mxf", TopicDemuxer: "mxf", Hint: "Material eXchange Format broadcast container (muxer/demuxer: mxf; typical codecs: mpeg2video/dnxhd/prores/h264/jpeg2000 + pcm)"},
	"gxf":  {Formats: []string{"gxf"}, TopicMuxer: "gxf", TopicDemuxer: "gxf", Hint: "General eXchange Format broadcast container (muxer/demuxer: gxf; typical codecs: mpeg2video/dvvideo + pcm)"},
	"wtv":  {Formats: []string{"wtv"}, TopicMuxer: "wtv", TopicDemuxer: "wtv", Hint: "Windows Recorded TV Show container (muxer/demuxer: wtv; typical codecs: mpeg2video/h264 + ac3/mp2)"},
	"dv":   {Formats: []string{"dv"}, TopicMuxer: "dv", TopicDemuxer: "dv", Hint: "Digital Video container (muxer/demuxer: dv; codecs: dvvideo + pcm_s16le)"},
	"dif":  {Formats: []string{"dv"}, TopicMuxer: "dv", TopicDemuxer: "dv", Hint: "Digital Video DIF stream alias (muxer/demuxer: dv; codec: dvvideo)"},

	// AVI / ASF / Windows Media / RealMedia / Ogg / NUT / IVF / Y4M / Misc
	"avi":  {Formats: []string{"avi"}, TopicMuxer: "avi", TopicDemuxer: "avi", Hint: "Audio Video Interleaved container (muxer/demuxer: avi; typical codecs: mpeg4/h264/mjpeg/ffv1 + mp3/ac3/pcm)"},
	"divx": {Formats: []string{"avi"}, TopicMuxer: "avi", TopicDemuxer: "avi", Hint: "DivX AVI container alias (muxer/demuxer: avi; typical codecs: mpeg4 + mp3/ac3)"},
	"wmv":  {Formats: []string{"asf", "asf_stream"}, TopicMuxer: "asf", TopicDemuxer: "asf", Hint: "Windows Media Video / ASF container (muxer/demuxer: asf; typical codecs: wmv1/wmv2/wmv3/vc1 + wmav2)"},
	"wma":  {Formats: []string{"asf", "asf_stream"}, TopicMuxer: "asf", TopicDemuxer: "asf", Hint: "Windows Media Audio / ASF container (muxer/demuxer: asf; typical codecs: wmav1/wmav2/wmapro)"},
	"asf":  {Formats: []string{"asf", "asf_stream"}, TopicMuxer: "asf", TopicDemuxer: "asf", Hint: "Advanced Systems Format container (muxer/demuxer: asf; typical codecs: wmv2/vc1 + wmav2)"},
	"rm":   {Formats: []string{"rm"}, TopicMuxer: "rm", TopicDemuxer: "rm", Hint: "RealMedia container (muxer/demuxer: rm; typical codecs: rv10/rv20/rv30/rv40 + ac3/cook/ra_144)"},
	"rmvb": {Formats: []string{"rm"}, TopicMuxer: "rm", TopicDemuxer: "rm", Hint: "RealMedia Variable Bitrate container (muxer/demuxer: rm; typical codecs: rv30/rv40 + cook/aac)"},
	"rv":   {Formats: []string{"rm"}, TopicMuxer: "rm", TopicDemuxer: "rm", Hint: "RealVideo container alias (muxer/demuxer: rm; codecs: rv10/rv20/rv30/rv40)"},
	"ogv":  {Formats: []string{"ogv", "ogg"}, TopicMuxer: "ogv", TopicDemuxer: "ogg", Hint: "Ogg Video container (muxer: ogv/ogg; demuxer: ogg; typical codecs: libtheora/vp8 + libvorbis/libopus/flac)"},
	"ogm":  {Formats: []string{"ogg", "ogv"}, TopicMuxer: "ogg", TopicDemuxer: "ogg", Hint: "Ogg Media container (muxer/demuxer: ogg; typical codecs: theora/mpeg4 + vorbis/opus)"},
	"ogx":  {Formats: []string{"ogg", "ogv", "oga"}, TopicMuxer: "ogg", TopicDemuxer: "ogg", Hint: "Ogg multiplexed container (muxer/demuxer: ogg)"},
	"oga":  {Formats: []string{"oga", "ogg", "opus", "spx"}, TopicMuxer: "oga", TopicDemuxer: "ogg", Hint: "Ogg Audio container (muxer: oga/ogg/opus; demuxer: ogg; typical codecs: libvorbis/libopus/flac/libspeex)"},
	"ogg":  {Formats: []string{"ogg", "oga", "ogv", "opus", "spx"}, TopicMuxer: "ogg", TopicDemuxer: "ogg", Hint: "Ogg container (muxer: ogg/ogv/oga/opus; demuxer: ogg; typical codecs: libtheora + libvorbis/libopus/flac)"},
	"swf":  {Formats: []string{"swf", "avm2"}, TopicMuxer: "swf", TopicDemuxer: "swf", Hint: "ShockWave Flash container (muxer/demuxer: swf; typical codecs: flv1/vp6f + mp3)"},
	"ivf":  {Formats: []string{"ivf"}, TopicMuxer: "ivf", TopicDemuxer: "ivf", Hint: "On2 IVF video container (muxer/demuxer: ivf; typical codecs: vp8/vp9/av1)"},
	"nut":  {Formats: []string{"nut"}, TopicMuxer: "nut", TopicDemuxer: "nut", Hint: "NUT open multimedia container (muxer/demuxer: nut; supports most FFmpeg video/audio/subtitle codecs)"},
	"y4m":  {Formats: []string{"yuv4mpegpipe"}, TopicMuxer: "yuv4mpegpipe", TopicDemuxer: "yuv4mpegpipe", Hint: "YUV4MPEG2 uncompressed video stream (muxer/demuxer: yuv4mpegpipe; codec: rawvideo)"},
	"yuv":  {Formats: []string{"rawvideo"}, TopicMuxer: "rawvideo", TopicDemuxer: "rawvideo", Hint: "raw uncompressed planar YUV video (muxer/demuxer: rawvideo; codec: rawvideo)"},
	"bik":  {Formats: []string{"bink"}, TopicDemuxer: "bink", Hint: "Bink Video game container (demuxer: bink; decoder: binkvideo)"},

	// Still & Animated Image Formats (image2 + dedicated muxers/pipe demuxers)
	"jpg":    {Formats: []string{"image2", "image2pipe", "jpeg_pipe", "mjpeg", "mpjpeg", "jpeg_mpf"}, TopicMuxer: "image2", TopicDemuxer: "image2", Hint: "JPEG still image (muxer: image2 with .jpg/.jpeg, or mjpeg; demuxer: image2/jpeg_pipe; codec: mjpeg)"},
	"jpeg":   {Formats: []string{"image2", "image2pipe", "jpeg_pipe", "mjpeg", "mpjpeg", "jpeg_mpf"}, TopicMuxer: "image2", TopicDemuxer: "image2", Hint: "JPEG still image (muxer: image2 with .jpg/.jpeg, or mjpeg; demuxer: image2/jpeg_pipe; codec: mjpeg)"},
	"jpe":    {Formats: []string{"image2", "image2pipe", "jpeg_pipe", "mjpeg"}, TopicMuxer: "image2", TopicDemuxer: "image2", Hint: "JPEG still image alias (muxer: image2/mjpeg; demuxer: image2/jpeg_pipe; codec: mjpeg)"},
	"jfif":   {Formats: []string{"image2", "image2pipe", "jpeg_pipe", "mjpeg"}, TopicMuxer: "image2", TopicDemuxer: "image2", Hint: "JPEG File Interchange Format (muxer: image2/mjpeg; demuxer: image2/jpeg_pipe; codec: mjpeg)"},
	"png":    {Formats: []string{"image2", "image2pipe", "png_pipe", "apng"}, TopicMuxer: "image2", TopicDemuxer: "image2", Hint: "PNG still image (muxer: image2 with .png, or apng for animated; demuxer: image2/png_pipe/apng; codec: png)"},
	"apng":   {Formats: []string{"apng", "image2", "png_pipe"}, TopicMuxer: "apng", TopicDemuxer: "apng", Hint: "Animated PNG (muxer/demuxer: apng; codec: apng)"},
	"jxl":    {Formats: []string{"image2", "image2pipe", "jpegxl_anim", "jpegxl_pipe"}, TopicMuxer: "image2", TopicDemuxer: "jpegxl_anim", Hint: "JPEG XL image (muxer: image2 with .jxl; demuxer: jpegxl_anim/jpegxl_pipe/image2; codec: jpegxl / libjxl)"},
	"jpegxl": {Formats: []string{"image2", "image2pipe", "jpegxl_anim", "jpegxl_pipe"}, TopicMuxer: "image2", TopicDemuxer: "jpegxl_anim", Hint: "JPEG XL image (muxer: image2 with .jxl; demuxer: jpegxl_anim/jpegxl_pipe/image2; codec: jpegxl / libjxl)"},
	"webp":   {Formats: []string{"webp", "webp_anim", "webp_pipe", "image2"}, TopicMuxer: "webp", TopicDemuxer: "webp_pipe", Hint: "WebP image/animation (muxer: webp; demuxer: webp_pipe/webp_anim/image2; codecs: libwebp / libwebp_anim)"},
	"gif":    {Formats: []string{"gif", "gif_pipe", "image2"}, TopicMuxer: "gif", TopicDemuxer: "gif", Hint: "GIF image/animation (muxer/demuxer: gif/gif_pipe; codec: gif)"},
	"avif":   {Formats: []string{"avif", "mov,mp4,m4a,3gp,3g2,mj2", "image2"}, TopicMuxer: "avif", TopicDemuxer: "mov", Hint: "AV1 Image File Format (muxer: avif; demuxer: mov,mp4,m4a,3gp,3g2,mj2; codecs: av1 / libaom-av1 / libsvtav1)"},
	"heic":   {Formats: []string{"mov,mp4,m4a,3gp,3g2,mj2", "mp4", "image2"}, TopicMuxer: "mp4", TopicDemuxer: "mov", Hint: "HEIF/HEIC image (ISO BMFF demuxer: mov,mp4,m4a,3gp,3g2,mj2; codec: hevc / libx265)"},
	"heif":   {Formats: []string{"mov,mp4,m4a,3gp,3g2,mj2", "mp4", "image2"}, TopicMuxer: "mp4", TopicDemuxer: "mov", Hint: "HEIF image (ISO BMFF demuxer: mov,mp4,m4a,3gp,3g2,mj2; codec: hevc / av1)"},
	"bmp":    {Formats: []string{"image2", "image2pipe", "bmp_pipe"}, TopicMuxer: "image2", TopicDemuxer: "image2", Hint: "BMP bitmap image (muxer: image2 with .bmp; demuxer: image2/bmp_pipe; codec: bmp)"},
	"tif":    {Formats: []string{"image2", "image2pipe", "tiff_pipe"}, TopicMuxer: "image2", TopicDemuxer: "image2", Hint: "TIFF image (muxer: image2 with .tif/.tiff; demuxer: image2/tiff_pipe; codec: tiff)"},
	"tiff":   {Formats: []string{"image2", "image2pipe", "tiff_pipe"}, TopicMuxer: "image2", TopicDemuxer: "image2", Hint: "TIFF image (muxer: image2 with .tif/.tiff; demuxer: image2/tiff_pipe; codec: tiff)"},
	"tga":    {Formats: []string{"image2", "image2pipe"}, TopicMuxer: "image2", TopicDemuxer: "image2", Hint: "Truevision TGA image (muxer/demuxer: image2 with .tga; codec: targa)"},
	"targa":  {Formats: []string{"image2", "image2pipe"}, TopicMuxer: "image2", TopicDemuxer: "image2", Hint: "Truevision TGA image (muxer/demuxer: image2 with .tga; codec: targa)"},
	"jp2":    {Formats: []string{"image2", "image2pipe", "j2k_pipe", "mjpeg_2000"}, TopicMuxer: "image2", TopicDemuxer: "j2k_pipe", Hint: "JPEG 2000 image (muxer: image2 with .jp2/.j2k; demuxer: j2k_pipe/image2; codec: jpeg2000 / libopenjpeg)"},
	"j2k":    {Formats: []string{"image2", "image2pipe", "j2k_pipe", "mjpeg_2000"}, TopicMuxer: "image2", TopicDemuxer: "j2k_pipe", Hint: "JPEG 2000 codestream (muxer: image2 with .j2k; demuxer: j2k_pipe/image2; codec: jpeg2000 / libopenjpeg)"},
	"jls":    {Formats: []string{"image2", "image2pipe", "jpegls_pipe"}, TopicMuxer: "image2", TopicDemuxer: "jpegls_pipe", Hint: "JPEG-LS lossless image (muxer: image2 with .jls; demuxer: jpegls_pipe/image2; codec: jpegls)"},
	"jxs":    {Formats: []string{"image2", "image2pipe", "jpegxs_pipe"}, TopicMuxer: "image2", TopicDemuxer: "jpegxs_pipe", Hint: "JPEG XS image (muxer: image2 with .jxs; demuxer: jpegxs_pipe/image2; codec: jpegxs)"},
	"exr":    {Formats: []string{"image2", "image2pipe", "exr_pipe"}, TopicMuxer: "image2", TopicDemuxer: "exr_pipe", Hint: "OpenEXR HDR image (muxer: image2 with .exr; demuxer: exr_pipe/image2; codec: exr)"},
	"dpx":    {Formats: []string{"image2", "image2pipe", "dpx_pipe"}, TopicMuxer: "image2", TopicDemuxer: "dpx_pipe", Hint: "DPX cinema image (muxer: image2 with .dpx; demuxer: dpx_pipe/image2; codec: dpx)"},
	"qoi":    {Formats: []string{"image2", "image2pipe", "qoi_pipe"}, TopicMuxer: "image2", TopicDemuxer: "qoi_pipe", Hint: "Quite OK Image (muxer: image2 with .qoi; demuxer: qoi_pipe/image2; codec: qoi)"},
	"hdr":    {Formats: []string{"image2", "image2pipe", "hdr_pipe"}, TopicMuxer: "image2", TopicDemuxer: "hdr_pipe", Hint: "Radiance HDR image (muxer: image2 with .hdr; demuxer: hdr_pipe/image2; codec: hdr)"},
	"ppm":    {Formats: []string{"image2", "image2pipe", "ppm_pipe"}, TopicMuxer: "image2", TopicDemuxer: "ppm_pipe", Hint: "Portable Pixmap image (muxer: image2 with .ppm; demuxer: ppm_pipe/image2; codec: ppm)"},
	"pgm":    {Formats: []string{"image2", "image2pipe", "pgm_pipe"}, TopicMuxer: "image2", TopicDemuxer: "pgm_pipe", Hint: "Portable Graymap image (muxer: image2 with .pgm; demuxer: pgm_pipe/image2; codec: pgm)"},
	"pbm":    {Formats: []string{"image2", "image2pipe", "pbm_pipe"}, TopicMuxer: "image2", TopicDemuxer: "pbm_pipe", Hint: "Portable Bitmap image (muxer: image2 with .pbm; demuxer: pbm_pipe/image2; codec: pbm)"},
	"pam":    {Formats: []string{"image2", "image2pipe", "pam_pipe"}, TopicMuxer: "image2", TopicDemuxer: "pam_pipe", Hint: "Portable Arbitrary Map image (muxer: image2 with .pam; demuxer: pam_pipe/image2; codec: pam)"},
	"ico":    {Formats: []string{"ico", "image2"}, TopicMuxer: "ico", TopicDemuxer: "ico", Hint: "Microsoft Windows Icon (muxer/demuxer: ico; codecs: bmp/png)"},
	"svg":    {Formats: []string{"svg_pipe"}, TopicDemuxer: "svg_pipe", Hint: "Scalable Vector Graphics (demuxer: svg_pipe; decoder: librsvg)"},
	"psd":    {Formats: []string{"psd_pipe"}, TopicDemuxer: "psd_pipe", Hint: "Adobe Photoshop Document (demuxer: psd_pipe; decoder: psd)"},
	"dds":    {Formats: []string{"dds_pipe"}, TopicDemuxer: "dds_pipe", Hint: "DirectDraw Surface texture (demuxer: dds_pipe; decoder: dds)"},

	// Audio Formats
	"aac":  {Formats: []string{"adts", "aac", "latm"}, TopicMuxer: "adts", TopicDemuxer: "aac", Hint: "ADTS AAC audio stream (muxer: adts/latm; demuxer: aac; codec: aac)"},
	"mp3":  {Formats: []string{"mp3"}, TopicMuxer: "mp3", TopicDemuxer: "mp3", Hint: "MPEG Layer-3 audio (muxer/demuxer: mp3; codec: libmp3lame/mp3; supports ID3 cover art)"},
	"flac": {Formats: []string{"flac"}, TopicMuxer: "flac", TopicDemuxer: "flac", Hint: "Free Lossless Audio Codec (muxer/demuxer: flac; codec: flac; supports attached cover art)"},
	"wav":  {Formats: []string{"wav", "w64"}, TopicMuxer: "wav", TopicDemuxer: "wav", Hint: "WAVE / RIFF audio (muxer/demuxer: wav; typical codecs: pcm_s16le/pcm_s24le/pcm_f32le)"},
	"wave": {Formats: []string{"wav", "w64"}, TopicMuxer: "wav", TopicDemuxer: "wav", Hint: "WAVE / RIFF audio alias (muxer/demuxer: wav; typical codecs: pcm_s16le/pcm_s24le/pcm_f32le)"},
	"aif":  {Formats: []string{"aiff"}, TopicMuxer: "aiff", TopicDemuxer: "aiff", Hint: "Audio IFF (muxer/demuxer: aiff; typical codecs: pcm_s16be/pcm_s24be)"},
	"aifc": {Formats: []string{"aiff"}, TopicMuxer: "aiff", TopicDemuxer: "aiff", Hint: "Audio IFF-C alias (muxer/demuxer: aiff)"},
	"opus": {Formats: []string{"opus", "ogg"}, TopicMuxer: "opus", TopicDemuxer: "ogg", Hint: "Ogg Opus audio (muxer: opus; demuxer: ogg; codec: libopus)"},
	"alac": {Formats: []string{"ipod", "mp4", "caf", "mov,mp4,m4a,3gp,3g2,mj2"}, TopicMuxer: "ipod", TopicDemuxer: "mov", Hint: "Apple Lossless Audio (containers: ipod/m4a/mp4/caf/mov; codec: alac)"},
	"thd":  {Formats: []string{"truehd", "mlp"}, TopicMuxer: "truehd", TopicDemuxer: "truehd", Hint: "Dolby TrueHD lossless audio (muxer/demuxer: truehd; codec: truehd)"},

	// Subtitle Formats
	"srt":    {Formats: []string{"srt"}, TopicMuxer: "srt", TopicDemuxer: "srt", Hint: "SubRip subtitle (muxer/demuxer: srt; codec: subrip / srt)"},
	"subrip": {Formats: []string{"srt"}, TopicMuxer: "srt", TopicDemuxer: "srt", Hint: "SubRip subtitle alias (muxer/demuxer: srt; codec: subrip / srt)"},
	"ssa":    {Formats: []string{"ass"}, TopicMuxer: "ass", TopicDemuxer: "ass", Hint: "SubStation Alpha subtitle (muxer/demuxer: ass; codec: ass / ssa)"},
	"ass":    {Formats: []string{"ass"}, TopicMuxer: "ass", TopicDemuxer: "ass", Hint: "Advanced SubStation Alpha subtitle (muxer/demuxer: ass; codec: ass)"},
	"vtt":    {Formats: []string{"webvtt"}, TopicMuxer: "webvtt", TopicDemuxer: "webvtt", Hint: "WebVTT subtitle (muxer/demuxer: webvtt; codec: webvtt)"},
	"pgs":    {Formats: []string{"sup"}, TopicMuxer: "sup", TopicDemuxer: "sup", Hint: "Blu-ray HDMV PGS bitmap subtitle (muxer/demuxer: sup; codec: hdmv_pgs_subtitle)"},
	"idx":    {Formats: []string{"vobsub"}, TopicDemuxer: "vobsub", Hint: "DVD VobSub bitmap subtitle (demuxer: vobsub; codec: dvd_subtitle)"},

	// Raw Video Elementary Stream Aliases
	"avc":  {Formats: []string{"h264"}, TopicMuxer: "h264", TopicDemuxer: "h264", Hint: "raw H.264/AVC Annex B elementary stream (muxer/demuxer: h264; encoders: libx264/libopenh264/h264_nvenc)"},
	"264":  {Formats: []string{"h264"}, TopicMuxer: "h264", TopicDemuxer: "h264", Hint: "raw H.264/AVC Annex B elementary stream (muxer/demuxer: h264)"},
	"h265": {Formats: []string{"hevc"}, TopicMuxer: "hevc", TopicDemuxer: "hevc", Hint: "raw H.265/HEVC Annex B elementary stream (muxer/demuxer: hevc; encoders: libx265/hevc_nvenc)"},
	"265":  {Formats: []string{"hevc"}, TopicMuxer: "hevc", TopicDemuxer: "hevc", Hint: "raw H.265/HEVC Annex B elementary stream (muxer/demuxer: hevc)"},
	"h266": {Formats: []string{"vvc"}, TopicMuxer: "vvc", TopicDemuxer: "vvc", Hint: "raw H.266/VVC elementary stream (muxer/demuxer: vvc; encoder: libvvenc)"},
	"266":  {Formats: []string{"vvc"}, TopicMuxer: "vvc", TopicDemuxer: "vvc", Hint: "raw H.266/VVC elementary stream (muxer/demuxer: vvc)"},
	"av1":  {Formats: []string{"av1", "obu", "ivf"}, TopicMuxer: "obu", TopicDemuxer: "av1", Hint: "raw AV1 elementary stream (demuxer: av1; muxer/demuxer: obu/ivf; encoders: libsvtav1/libaom-av1/av1_nvenc)"},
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
