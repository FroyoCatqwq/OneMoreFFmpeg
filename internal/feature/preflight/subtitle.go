package preflight

import (
	"bytes"
	"context"
	"encoding/binary"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/asticode/go-astisub"
	"github.com/gabriel-vasile/mimetype"

	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/infra/ffexec"
	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/infra/logging"
)

const (
	SubtitleModeSoft = "soft"
	SubtitleModeBurn = "burn"
	SubtitleModeBoth = "both"
	SubtitleModeNone = "none"
)

var (
	validSubtitleModes   = []string{SubtitleModeSoft, SubtitleModeBurn, SubtitleModeBoth, SubtitleModeNone}
	validSubtitleFormats = []string{"auto", "srt", "ass", "vtt", "pgs", "dvdsub", "dvbsub"}
)

type syntheticSubtitle struct {
	Path      string
	Format    string // "srt", "ass", "vtt", "pgs", "dvdsub", "dvbsub"
	IsBitmap  bool
	CodecName string // e.g. "subrip", "ass", "webvtt", "hdmv_pgs_subtitle", "dvd_subtitle", "dvb_subtitle"
	MIME      string
}

func isBitmapSubtitleCodec(codec string) bool {
	switch canonicalCodecAlias(codec) {
	case "hdmv_pgs_subtitle", "pgssub", "dvd_subtitle", "dvb_subtitle", "xsub":
		return true
	default:
		return false
	}
}

// writeSampleTextSubtitle uses github.com/asticode/go-astisub to generate a
// standards-compliant .srt, .ass, or .vtt subtitle file with a visible cue
// spanning 0.0s..1.5s so both soft-muxing and burn-in probes can verify display.
func writeSampleTextSubtitle(path, format string) error {
	subs := astisub.NewSubtitles()
	subs.Items = []*astisub.Item{
		{
			Index:   1,
			StartAt: 0,
			EndAt:   300 * time.Millisecond,
			Lines: []astisub.Line{
				{
					Items: []astisub.LineItem{
						{Text: "OneMoreFFmpeg Preflight Subtitle"},
					},
				},
			},
		},
	}

	var buf bytes.Buffer
	switch strings.ToLower(strings.TrimSpace(format)) {
	case "ass", "ssa":
		subs.Metadata = &astisub.Metadata{
			Title:       "OneMoreFFmpeg Preflight",
			SSAPlayResX: new(256),
			SSAPlayResY: new(256),
		}
		fontSize := 28.0
		outline := 2.0
		alignment := 5 // middle-center so burn-in pixels are guaranteed inside any frame
		bold := true
		subs.Styles["Default"] = &astisub.Style{
			ID: "Default",
			InlineStyle: &astisub.StyleAttributes{
				SSAFontName:      "Sans",
				SSAFontSize:      &fontSize,
				SSAPrimaryColour: &astisub.Color{Red: 255, Green: 255, Blue: 255},
				SSAOutlineColour: &astisub.Color{Red: 0, Green: 0, Blue: 0},
				SSAOutline:       &outline,
				SSAAlignment:     &alignment,
				SSABold:          &bold,
			},
		}
		subs.Items[0].Style = subs.Styles["Default"]
		if err := subs.WriteToSSA(&buf); err != nil {
			return err
		}
	case "vtt", "webvtt":
		if err := subs.WriteToWebVTT(&buf); err != nil {
			return err
		}
	default:
		if err := subs.WriteToSRT(&buf); err != nil {
			return err
		}
	}
	return os.WriteFile(path, buf.Bytes(), 0o600)
}

// writeSampleSubtitle writes a minimal valid SubRip (.srt) cue via go-astisub.
func writeSampleSubtitle(path string) error {
	return writeSampleTextSubtitle(path, "srt")
}

// writeSampleBitmapSubtitle writes a minimal valid Blu-ray HDMV PGS (.sup)
// bitmap subtitle stream containing a 96x24 solid white rectangle positioned
// inside the 256x256 video frame so both bitmap encoders (dvdsub/dvbsub/xsub)
// and burn-in overlay verification see genuine visible subtitle pixels.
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

	const (
		frameW = 256
		frameH = 256
		rectX  = 40
		rectY  = 180
		rectW  = 96
		rectH  = 24
	)

	// Display-start PCS (PTS=0): 256x256, epoch start (0x80), 1 composition object at (40,180)
	pcs := make([]byte, 19)
	binary.BigEndian.PutUint16(pcs[0:2], frameW)
	binary.BigEndian.PutUint16(pcs[2:4], frameH)
	pcs[4] = 0x10
	pcs[7] = 0x80
	pcs[10] = 1
	binary.BigEndian.PutUint16(pcs[15:17], rectX)
	binary.BigEndian.PutUint16(pcs[17:19], rectY)

	// WDS: 1 window covering (40,180) 96x24 (even dimensions satisfy dvdsub/dvbsub/xsub)
	wds := make([]byte, 10)
	wds[0] = 1
	binary.BigEndian.PutUint16(wds[2:4], rectX)
	binary.BigEndian.PutUint16(wds[4:6], rectY)
	binary.BigEndian.PutUint16(wds[6:8], rectW)
	binary.BigEndian.PutUint16(wds[8:10], rectH)

	// PDS: palette 0, entry 1 = opaque bright white (Y=235, Cr=128, Cb=128, A=255)
	pds := []byte{0, 0, 1, 235, 128, 128, 255}

	// ODS: object 0, first+last (0xC0), 96x24 RLE-encoded solid white bar:
	// Each row: 0x00, 0xC0 | (len>>8), len&0xFF, color(1), then 0x00, 0x00 (EOL).
	rle := make([]byte, 0, rectH*6)
	for range rectH {
		rle = append(rle, 0x00, 0xC0|byte(rectW>>8), byte(rectW&0xFF), 1, 0x00, 0x00)
	}
	dataLen := 4 + len(rle)
	ods := make([]byte, 0, 11+len(rle))
	ods = append(ods,
		0, 0, // object ID = 0
		0,    // version = 0
		0xC0, // first + last in sequence
		byte(dataLen>>16), byte(dataLen>>8), byte(dataLen),
		byte(rectW>>8), byte(rectW),
		byte(rectH>>8), byte(rectH),
	)
	ods = append(ods, rle...)

	// Display-end PCS (PTS=27000 = 0.3s, inside the 10-frame 30fps 0.33s video window):
	// 0 objects to provide non-zero duration for dvdsub/dvbsub/xsub under -fix_sub_duration.
	endPCS := make([]byte, 11)
	binary.BigEndian.PutUint16(endPCS[0:2], frameW)
	binary.BigEndian.PutUint16(endPCS[2:4], frameH)
	endPCS[4] = 0x10
	binary.BigEndian.PutUint16(endPCS[5:7], 1)

	var buf []byte
	buf = append(buf, seg(0, 0x16, pcs)...)
	buf = append(buf, seg(0, 0x17, wds)...)
	buf = append(buf, seg(0, 0x14, pds)...)
	buf = append(buf, seg(0, 0x15, ods)...)
	buf = append(buf, seg(0, 0x80, nil)...)
	buf = append(buf, seg(27000, 0x16, endPCS)...)
	buf = append(buf, seg(27000, 0x80, nil)...)
	return os.WriteFile(path, buf, 0o600)
}

// prepareSyntheticSubtitle creates the requested subtitle fixture (SRT, ASS,
// WebVTT, HDMV PGS .sup, DVD dvdsub .mkv, or DVB dvbsub .mkv) in tmpDir and
// records its MIME type via github.com/gabriel-vasile/mimetype.
func (r *Runner) prepareSyntheticSubtitle(
	ctx context.Context,
	ffmpeg, tmpDir, tag, format string,
	opts Options,
) (syntheticSubtitle, error) {
	norm := strings.ToLower(strings.TrimSpace(format))
	if norm == "" || norm == "auto" {
		norm = "srt"
	}

	switch norm {
	case "srt":
		p := filepath.Join(tmpDir, fmt.Sprintf("sub-%s.srt", tag))
		if err := writeSampleTextSubtitle(p, "srt"); err != nil {
			return syntheticSubtitle{}, err
		}
		return syntheticSubtitle{Path: p, Format: "srt", CodecName: "subrip", MIME: detectFileMIME(p)}, nil
	case "ass", "ssa":
		p := filepath.Join(tmpDir, fmt.Sprintf("sub-%s.ass", tag))
		if err := writeSampleTextSubtitle(p, "ass"); err != nil {
			return syntheticSubtitle{}, err
		}
		return syntheticSubtitle{Path: p, Format: "ass", CodecName: "ass", MIME: detectFileMIME(p)}, nil
	case "vtt", "webvtt":
		p := filepath.Join(tmpDir, fmt.Sprintf("sub-%s.vtt", tag))
		if err := writeSampleTextSubtitle(p, "vtt"); err != nil {
			return syntheticSubtitle{}, err
		}
		return syntheticSubtitle{Path: p, Format: "vtt", CodecName: "webvtt", MIME: detectFileMIME(p)}, nil
	case "pgs", "sup", "hdmv_pgs_subtitle":
		p := filepath.Join(tmpDir, fmt.Sprintf("sub-%s.sup", tag))
		if err := writeSampleBitmapSubtitle(p); err != nil {
			return syntheticSubtitle{}, err
		}
		return syntheticSubtitle{Path: p, Format: "pgs", IsBitmap: true, CodecName: "hdmv_pgs_subtitle", MIME: detectFileMIME(p)}, nil
	case "dvdsub", "dvd_subtitle", "dvbsub", "dvb_subtitle":
		supPath := filepath.Join(tmpDir, fmt.Sprintf("sub-%s-src.sup", tag))
		if err := writeSampleBitmapSubtitle(supPath); err != nil {
			return syntheticSubtitle{}, err
		}
		defer removeProbeFile(supPath)

		targetEnc := "dvdsub"
		codecName := "dvd_subtitle"
		fmtLabel := "dvdsub"
		if strings.HasPrefix(norm, "dvb") {
			targetEnc = "dvbsub"
			codecName = "dvb_subtitle"
			fmtLabel = "dvbsub"
		}
		mkvPath := filepath.Join(tmpDir, fmt.Sprintf("sub-%s-%s.mkv", tag, fmtLabel))
		runner := r.execRunner(opts.Timeout)
		res, err := runner.Run(ffexec.WithCommandPhase(ctx, "synthesize"), ffmpeg,
			"-hide_banner", "-loglevel", "error", "-y",
			"-fix_sub_duration", "-i", supPath, "-c:s", targetEnc, mkvPath,
		)
		if err != nil || res.ExitCode != 0 {
			return syntheticSubtitle{}, fmt.Errorf("failed to synthesize %s bitmap subtitle fixture: %s", targetEnc, stderrSummary(res.Stderr))
		}
		mime := detectFileMIME(mkvPath)
		logging.LogProbe(ctx, "synthesized bitmap subtitle fixture", "tool", "preflight", "phase", "synthesize", "format", fmtLabel, "mime", mime)
		return syntheticSubtitle{Path: mkvPath, Format: fmtLabel, IsBitmap: true, CodecName: codecName, MIME: mime}, nil
	default:
		p := filepath.Join(tmpDir, fmt.Sprintf("sub-%s.srt", tag))
		if err := writeSampleTextSubtitle(p, "srt"); err != nil {
			return syntheticSubtitle{}, err
		}
		return syntheticSubtitle{Path: p, Format: "srt", CodecName: "subrip", MIME: detectFileMIME(p)}, nil
	}
}

func detectFileMIME(path string) string {
	mtype, err := mimetype.DetectFile(path)
	if err != nil || mtype == nil {
		return ""
	}
	return mtype.String()
}

// validateExtractedTextSubtitle parses FFmpeg-extracted SRT output with
// go-astisub and confirms at least one non-empty subtitle cue survived muxing.
func validateExtractedTextSubtitle(rawSRT string) (int, error) {
	trimmed := strings.TrimSpace(rawSRT)
	if trimmed == "" {
		return 0, fmt.Errorf("extracted subtitle stream is empty")
	}
	subs, err := astisub.ReadFromSRT(strings.NewReader(trimmed))
	if err != nil {
		return 0, fmt.Errorf("extracted subtitle is not valid SRT: %w", err)
	}
	nonEmpty := 0
	for _, item := range subs.Items {
		if strings.TrimSpace(item.String()) != "" {
			nonEmpty++
		}
	}
	if nonEmpty == 0 {
		return 0, fmt.Errorf("extracted subtitle stream contains 0 displayable cues")
	}
	return nonEmpty, nil
}

// escapeFFmpegFilterPath escapes a local file path for FFmpeg's subtitles=/ass=
// libavfilter option parser (including Windows drive-letter colons).
func escapeFFmpegFilterPath(path string) string {
	s := filepath.ToSlash(path)
	s = strings.ReplaceAll(s, `\`, `\\`)
	s = strings.ReplaceAll(s, `:`, `\:`)
	s = strings.ReplaceAll(s, `'`, `\'`)
	s = strings.ReplaceAll(s, `[`, `\[`)
	s = strings.ReplaceAll(s, `]`, `\]`)
	return s
}
