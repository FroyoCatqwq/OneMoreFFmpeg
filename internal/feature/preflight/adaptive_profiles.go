package preflight

import (
	"fmt"
	"strings"
)

const (
	defaultProbeVideoFrames   = "10"
	defaultProbeImageFrames   = "1"
	defaultProbeAudioDuration = "0.4"
)

// encoderProbeProfile describes input/output parameter overrides required to
// open a codec with strict standard constraints (dimensions, frame rate, pixel
// format, color space/range, sample rate, channel layout, bitrate, or bitmap
// subtitle input).
type encoderProbeProfile struct {
	VideoSize       string // e.g. "352x288", "720x576", "1280x720", "48x48"
	VideoRate       string // e.g. "25", "30"
	PixelFormat     string // e.g. "yuv420p", "yuv420p10le", "yuv422p10le", "rgb24", "rgba"
	ColorSpace      string // e.g. "bt709", "bt470bg", "smpte170m"
	ColorPrimaries  string // e.g. "bt709"
	ColorTrc        string // e.g. "bt709"
	ColorRange      string // e.g. "tv", "pc"
	VideoBitrate    string // e.g. "90M", "500k"
	SampleRate      int    // e.g. 8000, 16000, 22050, 44100, 48000
	ChannelLayout   string // e.g. "mono", "stereo"
	AudioBitrate    string // e.g. "6300", "12.2k", "23.85k", "192k"
	ExtraOutputArgs []string
	BitmapSubtitle  bool
	Note            string // concise human-readable constraint note when non-default
}

func (p encoderProbeProfile) colorOutputArgs() []string {
	var args []string
	if p.ColorSpace != "" {
		args = append(args, "-colorspace", p.ColorSpace)
	}
	if p.ColorPrimaries != "" {
		args = append(args, "-color_primaries", p.ColorPrimaries)
	}
	if p.ColorTrc != "" {
		args = append(args, "-color_trc", p.ColorTrc)
	}
	if p.ColorRange != "" {
		args = append(args, "-color_range", p.ColorRange)
	}
	return args
}

func (p encoderProbeProfile) videoBitrateArgs() []string {
	if strings.TrimSpace(p.VideoBitrate) == "" {
		return nil
	}
	return []string{"-b:v", strings.TrimSpace(p.VideoBitrate)}
}

func (p encoderProbeProfile) audioBitrateArgs() []string {
	if strings.TrimSpace(p.AudioBitrate) == "" {
		return nil
	}
	return []string{"-b:a", strings.TrimSpace(p.AudioBitrate)}
}

func (p encoderProbeProfile) audioChannelArgs() []string {
	switch strings.ToLower(strings.TrimSpace(p.ChannelLayout)) {
	case "mono", "1", "1c":
		return []string{"-ac", "1"}
	default:
		return []string{"-ac", "2"}
	}
}

// videoLavfiSource synthesizes high-entropy noisy YUY2 (yuyv422) test video so
// rate control, pixel-format conversion, and visual decode checks are exercised
// against realistic noisy frames rather than trivial flat colors.
func (p encoderProbeProfile) videoLavfiSource(useNoise bool) string {
	size := p.VideoSize
	if size == "" {
		size = "256x256"
	}
	rate := p.VideoRate
	if rate == "" {
		rate = "30"
	}
	if useNoise {
		return fmt.Sprintf("testsrc2=size=%s:rate=%s,noise=alls=20:allf=t+u,format=yuyv422", size, rate)
	}
	return fmt.Sprintf("testsrc2=size=%s:rate=%s,format=yuyv422", size, rate)
}

// audioLavfiSource synthesizes a high-pitched (1760Hz, safe below 8kHz Nyquist),
// high-amplitude audible sine tone so real audio output can be verified via
// volumedetect instead of silent anullsrc.
func (p encoderProbeProfile) audioLavfiSource() string {
	sr := p.SampleRate
	if sr <= 0 {
		sr = 48000
	}
	return fmt.Sprintf("sine=frequency=1760:sample_rate=%d:duration=1", sr)
}

var (
	mpeg2ProbeProfile = encoderProbeProfile{
		VideoSize: "720x576",
		VideoRate: "25",
		Note:      "requires MPEG-2 compliant frame rate (23.976/24/25/29.97/30/50/59.94/60 fps) and even dimensions",
	}
	proresProbeProfile = encoderProbeProfile{
		PixelFormat: "yuv422p10le",
		ColorSpace:  "bt709",
		ColorRange:  "tv",
		Note:        "requires 10-bit 4:2:2/4:4:4 pixel format (e.g. yuv422p10le)",
	}
	amrNBProbeProfile = encoderProbeProfile{
		SampleRate:    8000,
		ChannelLayout: "mono",
		AudioBitrate:  "12.2k",
		Note:          "requires 8000Hz mono audio with AMR-NB bitrate (4.75k..12.2k, e.g. 12.2k)",
	}
	amrWBProbeProfile = encoderProbeProfile{
		SampleRate:    16000,
		ChannelLayout: "mono",
		AudioBitrate:  "23.85k",
		Note:          "requires 16000Hz mono audio with AMR-WB bitrate (6.6k..23.85k, e.g. 23.85k)",
	}
	g726ProbeProfile = encoderProbeProfile{
		SampleRate:    8000,
		ChannelLayout: "mono",
		AudioBitrate:  "32k",
		Note:          "requires 8000Hz audio with G.726 bitrate (16k/24k/32k/40k)",
	}
	gsmProbeProfile = encoderProbeProfile{
		SampleRate:    8000,
		ChannelLayout: "mono",
		AudioBitrate:  "13k",
		Note:          "requires 8000Hz mono audio with 13k GSM bitrate",
	}
	ac3ProbeProfile = encoderProbeProfile{
		SampleRate:    48000,
		ChannelLayout: "stereo",
		AudioBitrate:  "192k",
		Note:          "requires standard AC-3 sample rate (32/44.1/48kHz) and standard bitrate (e.g. 192k)",
	}
	mp2ProbeProfile = encoderProbeProfile{
		SampleRate:    48000,
		ChannelLayout: "stereo",
		AudioBitrate:  "192k",
		Note:          "requires MPEG Layer II sample rate and standard bitrate (e.g. 192k)",
	}
	bitmapSubProbeProfile = encoderProbeProfile{
		BitmapSubtitle: true,
		Note:           "requires bitmap subtitle input stream (cannot encode directly from text subtitles)",
	}
)

var knownEncoderProfileTable = map[string]encoderProbeProfile{
	"h261": {
		VideoSize: "352x288",
		VideoRate: "30000/1001",
		Note:      "requires standard H.261 size (176x144 or 352x288) and standard H.261 frame rate (e.g. 30000/1001)",
	},
	"h263": {
		VideoSize: "352x288",
		VideoRate: "30000/1001",
		Note:      "requires standard H.263 size (128x96, 176x144, 352x288, 704x576, or 1408x1152) and standard frame rate",
	},
	"h263p": {
		VideoSize: "352x288",
		VideoRate: "30000/1001",
		Note:      "requires dimensions divisible by 4 (<=2048x1152) and H.263+ compatible frame rate",
	},
	"mpeg1video": {
		VideoSize: "352x288",
		VideoRate: "25",
		Note:      "requires MPEG-1 compliant frame rate (23.976/24/25/29.97/30/50/59.94/60 fps) and even dimensions (<=4095x4095)",
	},
	"mpeg2video":  mpeg2ProbeProfile,
	"mpeg2_qsv":   mpeg2ProbeProfile,
	"mpeg2_vaapi": mpeg2ProbeProfile,
	"libvvenc": {
		VideoSize:      "256x256",
		VideoRate:      "25",
		PixelFormat:    "yuv420p10le",
		ColorSpace:     "bt709",
		ColorPrimaries: "bt709",
		ColorTrc:       "bt709",
		ColorRange:     "tv",
		Note:           "requires 10-bit pixel format (yuv420p10le), BT.709 color space metadata, and >=64x64 even dimensions",
	},
	"libx264rgb": {
		PixelFormat: "rgb24",
		Note:        "requires RGB pixel format (rgb24, bgr24, or bgr0)",
	},
	"prores":    proresProbeProfile,
	"prores_aw": proresProbeProfile,
	"prores_ks": proresProbeProfile,
	"cfhd": {
		PixelFormat: "yuv422p10le",
		Note:        "requires 10-bit 4:2:2 or RGB pixel format (e.g. yuv422p10le)",
	},
	"liboapv": {
		PixelFormat: "yuv422p10le",
		ColorSpace:  "bt709",
		ColorRange:  "tv",
		Note:        "requires 10-bit 4:2:2 pixel format (yuv422p10le)",
	},
	"dvvideo": {
		VideoSize:   "720x576",
		VideoRate:   "25",
		PixelFormat: "yuv420p",
		Note:        "requires standard DV profile (e.g. 720x576@25fps yuv420p)",
	},
	"dnxhd": {
		VideoSize:    "1280x720",
		VideoRate:    "25",
		PixelFormat:  "yuv422p",
		VideoBitrate: "90M",
		Note:         "requires valid DNxHD profile (e.g. 1280x720@25fps yuv422p -b:v 90M)",
	},
	"libopenh264": {
		VideoBitrate: "500k",
		Note:         "bitrate-controlled H.264 encoder (e.g. -b:v 500k)",
	},
	"libxavs2": {
		VideoSize:   "256x256",
		VideoRate:   "25",
		PixelFormat: "yuv420p",
		Note:        "requires 8-bit yuv420p (or 10-bit build for yuv420p10le) and standard AVS2 frame rate",
	},
	"xface": {
		VideoSize: "48x48",
		VideoRate: "30",
		Note:      "requires fixed 48x48 image size",
	},
	"vbn": {
		PixelFormat: "rgba",
		Note:        "requires RGBA pixel format",
	},
	"ljpeg": {
		PixelFormat:     "yuvj420p",
		ExtraOutputArgs: []string{"-strict", "unofficial"},
		Note:            "requires full-range YUV (e.g. yuvj420p) or -strict unofficial",
	},
	"libopencore_amrnb": amrNBProbeProfile,
	"amr_nb":            amrNBProbeProfile,
	"libvo_amrwbenc":    amrWBProbeProfile,
	"amr_wb":            amrWBProbeProfile,
	"g722": {
		SampleRate:    16000,
		ChannelLayout: "mono",
		AudioBitrate:  "64k",
		Note:          "requires 16000Hz mono audio (64k)",
	},
	"g726":   g726ProbeProfile,
	"g726le": g726ProbeProfile,
	"g723_1": {
		SampleRate:    8000,
		ChannelLayout: "mono",
		AudioBitrate:  "6300",
		Note:          "requires 8000Hz mono audio with valid G.723.1 bitrate (6300 or 5300)",
	},
	"libgsm":    gsmProbeProfile,
	"libgsm_ms": gsmProbeProfile,
	"libilbc": {
		SampleRate:    8000,
		ChannelLayout: "mono",
		AudioBitrate:  "15.2k",
		Note:          "requires 8000Hz mono audio with iLBC bitrate (13.33k or 15.2k)",
	},
	"sbc": {
		SampleRate:    48000,
		ChannelLayout: "stereo",
		AudioBitrate:  "328k",
		Note:          "requires Bluetooth SBC sample rate (16/32/44.1/48kHz) and valid bitrate (e.g. 328k)",
	},
	"dca": {
		SampleRate:    48000,
		ChannelLayout: "stereo",
		AudioBitrate:  "384k",
		Note:          "requires DTS sample rate and valid bitrate (e.g. 384k)",
	},
	"real_144": {
		SampleRate:    8000,
		ChannelLayout: "mono",
		AudioBitrate:  "8k",
		Note:          "requires 8000Hz mono audio (8k)",
	},
	"ac3":        ac3ProbeProfile,
	"ac3_fixed":  ac3ProbeProfile,
	"eac3":       ac3ProbeProfile,
	"mp2":        mp2ProbeProfile,
	"mp2fixed":   mp2ProbeProfile,
	"libtwolame": mp2ProbeProfile,
	"nellymoser": {
		SampleRate:    44100,
		ChannelLayout: "mono",
		Note:          "requires mono audio at 8000/11025/16000/22050/44100Hz",
	},
	"roq_dpcm": {
		SampleRate:    22050,
		ChannelLayout: "stereo",
		Note:          "requires 22050Hz audio",
	},
	"dvbsub": bitmapSubProbeProfile,
	"dvdsub": bitmapSubProbeProfile,
	"xsub":   bitmapSubProbeProfile,
}

// knownEncoderProfile returns standard-mandated probe parameters for codecs
// that reject FFmpeg's generic 256x256@30fps / 48kHz stereo / text-subtitle
// defaults by specification.
func knownEncoderProfile(enc, mediaType string) encoderProbeProfile {
	_ = mediaType
	return knownEncoderProfileTable[strings.ToLower(strings.TrimSpace(enc))]
}
