package preflight

import (
	"context"
	"encoding/binary"
	"fmt"
	"os"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/feature/capabilities"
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
	SampleRate      int    // e.g. 8000, 16000, 22050, 44100, 48000
	ChannelLayout   string // e.g. "mono", "stereo"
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

func (p encoderProbeProfile) videoLavfiSource() string {
	size := p.VideoSize
	if size == "" {
		size = "256x256"
	}
	rate := p.VideoRate
	if rate == "" {
		rate = "30"
	}
	return fmt.Sprintf("testsrc2=size=%s:rate=%s", size, rate)
}

func (p encoderProbeProfile) audioLavfiSource() string {
	sr := p.SampleRate
	if sr <= 0 {
		sr = 48000
	}
	cl := p.ChannelLayout
	if cl == "" {
		cl = "stereo"
	}
	return fmt.Sprintf("anullsrc=r=%d:cl=%s", sr, cl)
}

// knownEncoderProfile returns standard-mandated probe parameters for codecs
// that reject FFmpeg's generic 256x256@30fps / 48kHz stereo / text-subtitle
// defaults by specification.
func knownEncoderProfile(enc, mediaType string) encoderProbeProfile {
	switch strings.ToLower(strings.TrimSpace(enc)) {
	case "h261":
		return encoderProbeProfile{
			VideoSize: "352x288",
			VideoRate: "30000/1001",
			Note:      "requires standard H.261 size (176x144 or 352x288) and standard H.261 frame rate (e.g. 30000/1001)",
		}
	case "h263":
		return encoderProbeProfile{
			VideoSize: "352x288",
			VideoRate: "30000/1001",
			Note:      "requires standard H.263 size (128x96, 176x144, 352x288, 704x576, or 1408x1152) and standard frame rate",
		}
	case "h263p":
		return encoderProbeProfile{
			VideoSize: "352x288",
			VideoRate: "30000/1001",
			Note:      "requires dimensions divisible by 4 (<=2048x1152) and H.263+ compatible frame rate",
		}
	case "mpeg1video":
		return encoderProbeProfile{
			VideoSize: "352x288",
			VideoRate: "25",
			Note:      "requires MPEG-1 compliant frame rate (23.976/24/25/29.97/30/50/59.94/60 fps) and even dimensions (<=4095x4095)",
		}
	case "mpeg2video", "mpeg2_qsv", "mpeg2_vaapi":
		return encoderProbeProfile{
			VideoSize: "720x576",
			VideoRate: "25",
			Note:      "requires MPEG-2 compliant frame rate (23.976/24/25/29.97/30/50/59.94/60 fps) and even dimensions",
		}
	case "libvvenc":
		return encoderProbeProfile{
			VideoSize:      "256x256",
			VideoRate:      "25",
			PixelFormat:    "yuv420p10le",
			ColorSpace:     "bt709",
			ColorPrimaries: "bt709",
			ColorTrc:       "bt709",
			ColorRange:     "tv",
			Note:           "requires 10-bit pixel format (yuv420p10le), BT.709 color space metadata, and >=64x64 even dimensions",
		}
	case "libx264rgb":
		return encoderProbeProfile{
			PixelFormat: "rgb24",
			Note:        "requires RGB pixel format (rgb24, bgr24, or bgr0)",
		}
	case "prores", "prores_aw", "prores_ks":
		return encoderProbeProfile{
			PixelFormat: "yuv422p10le",
			ColorSpace:  "bt709",
			ColorRange:  "tv",
			Note:        "requires 10-bit 4:2:2/4:4:4 pixel format (e.g. yuv422p10le)",
		}
	case "cfhd":
		return encoderProbeProfile{
			PixelFormat: "yuv422p10le",
			Note:        "requires 10-bit 4:2:2 or RGB pixel format (e.g. yuv422p10le)",
		}
	case "liboapv":
		return encoderProbeProfile{
			PixelFormat: "yuv422p10le",
			ColorSpace:  "bt709",
			ColorRange:  "tv",
			Note:        "requires 10-bit 4:2:2 pixel format (yuv422p10le)",
		}
	case "dvvideo":
		return encoderProbeProfile{
			VideoSize:   "720x576",
			VideoRate:   "25",
			PixelFormat: "yuv420p",
			Note:        "requires standard DV profile (e.g. 720x576@25fps yuv420p)",
		}
	case "dnxhd":
		return encoderProbeProfile{
			VideoSize:       "1280x720",
			VideoRate:       "25",
			PixelFormat:     "yuv422p",
			ExtraOutputArgs: []string{"-b:v", "90M"},
			Note:            "requires valid DNxHD profile (e.g. 1280x720@25fps yuv422p -b:v 90M)",
		}
	case "xface":
		return encoderProbeProfile{
			VideoSize: "48x48",
			VideoRate: "30",
			Note:      "requires fixed 48x48 image size",
		}
	case "vbn":
		return encoderProbeProfile{
			PixelFormat: "rgba",
			Note:        "requires RGBA pixel format",
		}
	case "ljpeg":
		return encoderProbeProfile{
			PixelFormat:     "yuvj420p",
			ExtraOutputArgs: []string{"-strict", "unofficial"},
			Note:            "requires full-range YUV (e.g. yuvj420p) or -strict unofficial",
		}
	case "libopencore_amrnb", "amr_nb":
		return encoderProbeProfile{
			SampleRate:    8000,
			ChannelLayout: "mono",
			Note:          "requires 8000Hz mono audio",
		}
	case "libvo_amrwbenc", "amr_wb", "g722":
		return encoderProbeProfile{
			SampleRate:    16000,
			ChannelLayout: "mono",
			Note:          "requires 16000Hz mono audio",
		}
	case "g726", "g726le":
		return encoderProbeProfile{
			SampleRate:    8000,
			ChannelLayout: "mono",
			Note:          "requires 8000Hz audio under strict compliance",
		}
	case "g723_1":
		return encoderProbeProfile{
			SampleRate:      8000,
			ChannelLayout:   "mono",
			ExtraOutputArgs: []string{"-b:a", "6300"},
			Note:            "requires 8000Hz mono audio with valid G.723.1 bitrate (6300 or 5300)",
		}
	case "nellymoser":
		return encoderProbeProfile{
			SampleRate:    44100,
			ChannelLayout: "mono",
			Note:          "requires mono audio at 8000/11025/16000/22050/44100Hz",
		}
	case "roq_dpcm":
		return encoderProbeProfile{
			SampleRate:    22050,
			ChannelLayout: "stereo",
			Note:          "requires 22050Hz audio",
		}
	case "dvbsub", "dvdsub", "xsub":
		return encoderProbeProfile{
			BitmapSubtitle: true,
			Note:           "requires bitmap subtitle input stream (cannot encode directly from text subtitles)",
		}
	default:
		_ = mediaType
		return encoderProbeProfile{}
	}
}

var (
	stderrSizePattern       = regexp.MustCompile(`\b(\d{2,4}x\d{2,4})\b`)
	stderrSampleRatePattern = regexp.MustCompile(`\b(8000|11025|12000|16000|22050|24000|32000|44100|48000)\s*(?:hz|khz)?\b`)
	stderrKHzPattern        = regexp.MustCompile(`\b(\d+)\s*khz\b`)
)

// deriveRetryProfileFromFailure inspects FFmpeg stderr (and optionally
// `-h encoder=<name>`) when an initial probe fails due to codec parameter
// constraints, returning an adapted profile for one automatic retry.
func (r *Runner) deriveRetryProfileFromFailure(
	ctx context.Context,
	opts Options,
	enc, mediaType, stderr string,
	prev encoderProbeProfile,
) (encoderProbeProfile, bool) {
	lower := strings.ToLower(stderr)
	next := prev
	var notes []string
	changed := false

	// 1. Bitmap subtitle constraint.
	if mediaType == "subtitle" && !prev.BitmapSubtitle && strings.Contains(lower, "bitmap to bitmap") {
		next.BitmapSubtitle = true
		notes = append(notes, "bitmap subtitle input stream")
		changed = true
	}

	// 2. Video/image dimensions suggested in stderr (e.g. "Valid sizes are 176x144, 352x288").
	if (mediaType == "video" || mediaType == "image") &&
		(strings.Contains(lower, "size") || strings.Contains(lower, "dimension") || strings.Contains(lower, "width") || strings.Contains(lower, "height")) {
		for _, m := range stderrSizePattern.FindAllStringSubmatch(stderr, -1) {
			candidate := m[1]
			if candidate != "256x256" && candidate != prev.VideoSize {
				next.VideoSize = candidate
				notes = append(notes, "size="+candidate)
				changed = true
				break
			}
		}
	}

	// 2b. Video frame rate constraint in stderr (e.g. MPEG-1/2 or H.261/H.263 non-standard fps).
	if (mediaType == "video" || mediaType == "image") &&
		(strings.Contains(lower, "fps") || strings.Contains(lower, "frame rate") || strings.Contains(lower, "framerate")) &&
		prev.VideoRate != "25" {
		next.VideoRate = "25"
		notes = append(notes, "rate=25")
		changed = true
	}

	// 3. Audio sample rate & mono constraints from stderr.
	if mediaType == "audio" {
		if strings.Contains(lower, "sample rate") || strings.Contains(lower, "hz") {
			if m := stderrKHzPattern.FindStringSubmatch(lower); len(m) == 2 {
				if khz, err := strconv.Atoi(m[1]); err == nil && khz > 0 {
					sr := khz * 1000
					if sr != prev.SampleRate && sr != 48000 {
						next.SampleRate = sr
						notes = append(notes, fmt.Sprintf("sample_rate=%dHz", sr))
						changed = true
					}
				}
			}
			if !changed {
				for _, m := range stderrSampleRatePattern.FindAllStringSubmatch(lower, -1) {
					if sr, err := strconv.Atoi(m[1]); err == nil && sr != 48000 && sr != prev.SampleRate {
						next.SampleRate = sr
						notes = append(notes, fmt.Sprintf("sample_rate=%dHz", sr))
						changed = true
						break
					}
				}
			}
		}
		if (strings.Contains(lower, "mono") || strings.Contains(lower, "1 channel") || strings.Contains(lower, "channel layout")) &&
			prev.ChannelLayout != "mono" {
			next.ChannelLayout = "mono"
			notes = append(notes, "layout=mono")
			changed = true
		}
	}

	// 4. Pixel format, color space/range, bit depth, or strict_std_compliance constraints from stderr.
	if strings.Contains(lower, "only support rgba") && prev.PixelFormat != "rgba" {
		next.PixelFormat = "rgba"
		notes = append(notes, "pix_fmt=rgba")
		changed = true
	}
	if (strings.Contains(lower, "10-bit") || strings.Contains(lower, "10bit") || strings.Contains(lower, "yuv420p10")) &&
		prev.PixelFormat != "yuv420p10le" {
		next.PixelFormat = "yuv420p10le"
		notes = append(notes, "pix_fmt=yuv420p10le")
		changed = true
	}
	if (strings.Contains(lower, "color space") || strings.Contains(lower, "colorspace") || strings.Contains(lower, "color_primaries") || strings.Contains(lower, "color_trc")) &&
		prev.ColorSpace == "" {
		next.ColorSpace = "bt709"
		next.ColorPrimaries = "bt709"
		next.ColorTrc = "bt709"
		next.ColorRange = "tv"
		notes = append(notes, "colorspace=bt709")
		changed = true
	}
	if (strings.Contains(lower, "full range") || strings.Contains(lower, "color range") || strings.Contains(lower, "yuvj")) &&
		prev.ColorRange != "pc" {
		next.ColorRange = "pc"
		if prev.PixelFormat == "" {
			next.PixelFormat = "yuvj420p"
			notes = append(notes, "pix_fmt=yuvj420p")
		}
		notes = append(notes, "color_range=pc")
		changed = true
	}
	if strings.Contains(lower, "strict_std_compliance") && !slices.Contains(prev.ExtraOutputArgs, "unofficial") {
		next.ExtraOutputArgs = append(slices.Clone(prev.ExtraOutputArgs), "-strict", "unofficial")
		notes = append(notes, "-strict unofficial")
		changed = true
	}

	// 5. Fallback: inspect `-h encoder=<enc>` via capabilities for supported
	// pixel formats / sample rates / channel layouts when stderr hints parameter
	// rejection without listing a value explicitly.
	if !changed && !isHardwareEncoder(enc) &&
		(strings.Contains(lower, "error while opening encoder") ||
			strings.Contains(lower, "not supported by the encoder") ||
			strings.Contains(lower, "incompatible pixel format") ||
			strings.Contains(lower, "unsupported pixel format") ||
			strings.Contains(lower, "pixel format") ||
			strings.Contains(lower, "color space") ||
			strings.Contains(lower, "specified sample rate") ||
			strings.Contains(lower, "specified channel layout")) {
		if helpProf, helpNotes, ok := r.profileFromEncoderHelp(ctx, opts, enc, mediaType, prev); ok {
			next = helpProf
			notes = append(notes, helpNotes...)
			changed = true
		}
	}

	if !changed {
		return prev, false
	}
	next.Note = "requires specific parameters: " + strings.Join(notes, ", ")
	return next, true
}

func (r *Runner) profileFromEncoderHelp(
	ctx context.Context,
	opts Options,
	enc, mediaType string,
	prev encoderProbeProfile,
) (encoderProbeProfile, []string, bool) {
	collector := r.Collector
	if collector == nil {
		collector = capabilities.New()
	}
	help, err := collector.CollectHelp(ctx, capabilities.Options{
		Installation: opts.Installation,
		NoCache:      opts.NoCache,
		Refresh:      opts.Refresh,
		CacheDir:     opts.CacheDir,
	}, "encoder="+enc)
	if err != nil || !help.Found {
		return prev, nil, false
	}

	next := prev
	var notes []string
	changed := false
	text := help.Summary + "\n" + help.Raw
	for line := range strings.SplitSeq(strings.ReplaceAll(text, "\r\n", "\n"), "\n") {
		trimmed := strings.TrimSpace(line)
		lower := strings.ToLower(trimmed)
		switch {
		case (mediaType == "video" || mediaType == "image") && strings.HasPrefix(lower, "supported pixel formats:"):
			rest := strings.TrimSpace(trimmed[len("supported pixel formats:"):])
			for _, pf := range strings.Fields(rest) {
				if isHardwareOnlyPixFmt(pf) {
					continue
				}
				if pf != prev.PixelFormat {
					next.PixelFormat = pf
					notes = append(notes, "pix_fmt="+pf)
					changed = true
					break
				}
			}
		case (mediaType == "video" || mediaType == "image") && strings.HasPrefix(lower, "supported framerates:"):
			rest := strings.TrimSpace(trimmed[len("supported framerates:"):])
			if fields := strings.Fields(rest); len(fields) > 0 && fields[0] != prev.VideoRate {
				next.VideoRate = fields[0]
				notes = append(notes, "rate="+fields[0])
				changed = true
			}
		case mediaType == "audio" && strings.HasPrefix(lower, "supported sample rates:"):
			rest := strings.TrimSpace(trimmed[len("supported sample rates:"):])
			for _, tok := range strings.Fields(rest) {
				if sr, err := strconv.Atoi(tok); err == nil && sr > 0 && sr != 48000 && sr != prev.SampleRate {
					next.SampleRate = sr
					notes = append(notes, fmt.Sprintf("sample_rate=%dHz", sr))
					changed = true
					break
				}
			}
		case mediaType == "audio" && strings.HasPrefix(lower, "supported channel layouts:"):
			rest := strings.TrimSpace(trimmed[len("supported channel layouts:"):])
			if fields := strings.Fields(rest); len(fields) > 0 && fields[0] != prev.ChannelLayout {
				next.ChannelLayout = fields[0]
				notes = append(notes, "layout="+fields[0])
				changed = true
			}
		}
	}
	return next, notes, changed
}

func isHardwareOnlyPixFmt(pf string) bool {
	switch strings.ToLower(strings.TrimSpace(pf)) {
	case "cuda", "vaapi", "vulkan", "qsv", "d3d11", "d3d12", "dxva2_vld",
		"drm_prime", "opencl", "vdpau", "videotoolbox_vld", "mediacodec", "mmal", "amf_surface":
		return true
	default:
		return false
	}
}

// isNativeFormatOnlyAudioFailure detects encoders (such as DSD) whose input
// format cannot be converted from synthetic PCM via libswresample.
func isNativeFormatOnlyAudioFailure(stderr string) bool {
	lower := strings.ToLower(stderr)
	return strings.Contains(lower, "conversion to dsd is not supported")
}

// writeSampleBitmapSubtitle writes a minimal valid 1x1 Blu-ray PGS (.sup)
// bitmap subtitle stream (~90 bytes) so bitmap subtitle encoders (dvdsub,
// dvbsub, xsub) can be verified end-to-end without external test fixtures.
func writeSampleBitmapSubtitle(path string) error {
	seg := func(pts uint32, stype byte, payload []byte) []byte {
		hdr := make([]byte, 13, 13+len(payload))
		hdr[0] = 'P'
		hdr[1] = 'G'
		binary.BigEndian.PutUint32(hdr[2:6], pts)
		hdr[10] = stype
		binary.BigEndian.PutUint16(hdr[11:13], uint16(len(payload)))
		return append(hdr, payload...)
	}

	// Display-start PCS (PTS=0): 1920x1080, epoch start (0x80), 1 object at (0,0)
	pcs := make([]byte, 19)
	binary.BigEndian.PutUint16(pcs[0:2], 1920)
	binary.BigEndian.PutUint16(pcs[2:4], 1080)
	pcs[4] = 0x10
	pcs[7] = 0x80
	pcs[10] = 1

	// WDS: 1 window at (0,0) 2x2 (even width satisfies xsub/dvdsub/dvbsub)
	wds := make([]byte, 10)
	wds[0] = 1
	binary.BigEndian.PutUint16(wds[6:8], 2)
	binary.BigEndian.PutUint16(wds[8:10], 2)

	// PDS: palette 0, entry 1 = opaque white (Y=235, Cr=128, Cb=128, A=255)
	pds := []byte{0, 0, 1, 235, 128, 128, 255}

	// ODS: object 0, first+last (0xC0), 2x2 pixels with palette index 1 + EOL per row
	ods := []byte{0, 0, 0, 0xC0, 0, 0, 12, 0, 2, 0, 2, 1, 1, 0, 0, 1, 1, 0, 0}

	// Display-end PCS (PTS=90000 = 1s): 0 objects to provide non-zero duration for xsub
	endPCS := make([]byte, 11)
	binary.BigEndian.PutUint16(endPCS[0:2], 1920)
	binary.BigEndian.PutUint16(endPCS[2:4], 1080)
	endPCS[4] = 0x10
	binary.BigEndian.PutUint16(endPCS[5:7], 1)

	var buf []byte
	buf = append(buf, seg(0, 0x16, pcs)...)
	buf = append(buf, seg(0, 0x17, wds)...)
	buf = append(buf, seg(0, 0x14, pds)...)
	buf = append(buf, seg(0, 0x15, ods)...)
	buf = append(buf, seg(0, 0x80, nil)...)
	buf = append(buf, seg(90000, 0x16, endPCS)...)
	buf = append(buf, seg(90000, 0x80, nil)...)
	return os.WriteFile(path, buf, 0o600)
}
