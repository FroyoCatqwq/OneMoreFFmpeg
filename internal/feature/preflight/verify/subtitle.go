package verify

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

// SyntheticSubtitle describes a temporary generated subtitle fixture.
type SyntheticSubtitle struct {
	Path      string
	Format    string // "srt", "ass", "vtt", "pgs", "dvdsub", "dvbsub"
	IsBitmap  bool
	CodecName string // e.g. "subrip", "ass", "webvtt", "hdmv_pgs_subtitle", "dvd_subtitle", "dvb_subtitle"
	MIME      string
}

// IsBitmapSubtitleCodec reports whether codec is an image/bitmap subtitle codec.
func IsBitmapSubtitleCodec(codec string) bool {
	switch CanonicalCodecAlias(codec) {
	case "hdmv_pgs_subtitle", "pgssub", "dvd_subtitle", "dvb_subtitle", "xsub":
		return true
	default:
		return false
	}
}

// WriteSampleTextSubtitle generates a standards-compliant .srt, .ass, or .vtt
// subtitle file with a visible cue spanning 0.0s..0.3s.
func WriteSampleTextSubtitle(path, format string) error {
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
		alignment := 5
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

// WriteSampleSubtitle writes a minimal valid SubRip (.srt) cue via go-astisub.
func WriteSampleSubtitle(path string) error {
	return WriteSampleTextSubtitle(path, "srt")
}

// WriteSampleBitmapSubtitle writes a minimal valid Blu-ray HDMV PGS (.sup)
// bitmap subtitle stream containing a visible 96x24 white rectangle.
func WriteSampleBitmapSubtitle(path string) error {
	seg := func(pts uint32, stype byte, payload []byte) []byte {
		hdr := make([]byte, 13, 13+len(payload))
		hdr[0] = 'P'
		hdr[1] = 'G'
		binary.BigEndian.PutUint32(hdr[2:6], pts)
		hdr[10] = stype
		binary.BigEndian.PutUint16(hdr[11:13], uint16(min(len(payload), 0xFFFF))) // #nosec G115 -- clamped to 0xFFFF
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

	pcs := make([]byte, 19)
	binary.BigEndian.PutUint16(pcs[0:2], frameW)
	binary.BigEndian.PutUint16(pcs[2:4], frameH)
	pcs[4] = 0x10
	pcs[7] = 0x80
	pcs[10] = 1
	binary.BigEndian.PutUint16(pcs[15:17], rectX)
	binary.BigEndian.PutUint16(pcs[17:19], rectY)

	wds := make([]byte, 10)
	wds[0] = 1
	binary.BigEndian.PutUint16(wds[2:4], rectX)
	binary.BigEndian.PutUint16(wds[4:6], rectY)
	binary.BigEndian.PutUint16(wds[6:8], rectW)
	binary.BigEndian.PutUint16(wds[8:10], rectH)

	pds := []byte{0, 0, 1, 235, 128, 128, 255}

	rle := make([]byte, 0, rectH*6)
	for range rectH {
		rle = append(rle, 0x00, 0xC0|byte(rectW>>8), byte(rectW&0xFF), 1, 0x00, 0x00)
	}
	dataLen := 4 + len(rle)
	ods := make([]byte, 0, 11+len(rle))
	ods = append(ods,
		0, 0,
		0,
		0xC0,
		byte((dataLen>>16)&0xFF), byte((dataLen>>8)&0xFF), byte(dataLen&0xFF),
		byte(rectW>>8), byte(rectW),
		byte(rectH>>8), byte(rectH),
	)
	ods = append(ods, rle...)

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

// PrepareSyntheticSubtitle creates the requested subtitle fixture in tmpDir.
func PrepareSyntheticSubtitle(
	ctx context.Context,
	runner ffexec.Runner,
	ffmpeg, tmpDir, tag, format string,
	removeFile func(string),
	summarizeErr func(string) string,
) (SyntheticSubtitle, error) {
	norm := strings.ToLower(strings.TrimSpace(format))
	if norm == "" || norm == "auto" {
		norm = "srt"
	}
	if removeFile == nil {
		removeFile = func(p string) { _ = os.Remove(p) }
	}
	if summarizeErr == nil {
		summarizeErr = strings.TrimSpace
	}

	switch norm {
	case "srt":
		p := filepath.Join(tmpDir, fmt.Sprintf("sub-%s.srt", tag))
		if err := WriteSampleTextSubtitle(p, "srt"); err != nil {
			return SyntheticSubtitle{}, err
		}
		return SyntheticSubtitle{Path: p, Format: "srt", CodecName: "subrip", MIME: detectFileMIME(p)}, nil
	case "ass", "ssa":
		p := filepath.Join(tmpDir, fmt.Sprintf("sub-%s.ass", tag))
		if err := WriteSampleTextSubtitle(p, "ass"); err != nil {
			return SyntheticSubtitle{}, err
		}
		return SyntheticSubtitle{Path: p, Format: "ass", CodecName: "ass", MIME: detectFileMIME(p)}, nil
	case "vtt", "webvtt":
		p := filepath.Join(tmpDir, fmt.Sprintf("sub-%s.vtt", tag))
		if err := WriteSampleTextSubtitle(p, "vtt"); err != nil {
			return SyntheticSubtitle{}, err
		}
		return SyntheticSubtitle{Path: p, Format: "vtt", CodecName: "webvtt", MIME: detectFileMIME(p)}, nil
	case "pgs", "sup", "hdmv_pgs_subtitle":
		p := filepath.Join(tmpDir, fmt.Sprintf("sub-%s.sup", tag))
		if err := WriteSampleBitmapSubtitle(p); err != nil {
			return SyntheticSubtitle{}, err
		}
		return SyntheticSubtitle{Path: p, Format: "pgs", IsBitmap: true, CodecName: "hdmv_pgs_subtitle", MIME: detectFileMIME(p)}, nil
	case "dvdsub", "dvd_subtitle", "dvbsub", "dvb_subtitle":
		supPath := filepath.Join(tmpDir, fmt.Sprintf("sub-%s-src.sup", tag))
		if err := WriteSampleBitmapSubtitle(supPath); err != nil {
			return SyntheticSubtitle{}, err
		}
		defer removeFile(supPath)

		targetEnc := "dvdsub"
		codecName := "dvd_subtitle"
		fmtLabel := "dvdsub"
		if strings.HasPrefix(norm, "dvb") {
			targetEnc = "dvbsub"
			codecName = "dvb_subtitle"
			fmtLabel = "dvbsub"
		}
		mkvPath := filepath.Join(tmpDir, fmt.Sprintf("sub-%s-%s.mkv", tag, fmtLabel))
		res, err := runner.Run(ffexec.WithCommandPhase(ctx, "synthesize"), ffmpeg,
			"-hide_banner", "-loglevel", "error", "-y",
			"-fix_sub_duration", "-i", supPath, "-c:s", targetEnc, mkvPath,
		)
		if err != nil || res.ExitCode != 0 {
			return SyntheticSubtitle{}, fmt.Errorf("failed to synthesize %s bitmap subtitle fixture: %s", targetEnc, summarizeErr(res.Stderr))
		}
		mime := detectFileMIME(mkvPath)
		logging.LogProbe(ctx, "synthesized bitmap subtitle fixture", "tool", "preflight", "phase", "synthesize", "format", fmtLabel, "mime", mime)
		return SyntheticSubtitle{Path: mkvPath, Format: fmtLabel, IsBitmap: true, CodecName: codecName, MIME: mime}, nil
	default:
		p := filepath.Join(tmpDir, fmt.Sprintf("sub-%s.srt", tag))
		if err := WriteSampleTextSubtitle(p, "srt"); err != nil {
			return SyntheticSubtitle{}, err
		}
		return SyntheticSubtitle{Path: p, Format: "srt", CodecName: "subrip", MIME: detectFileMIME(p)}, nil
	}
}

func detectFileMIME(path string) string {
	mtype, err := mimetype.DetectFile(path)
	if err != nil || mtype == nil {
		return ""
	}
	return mtype.String()
}

// ValidateExtractedTextSubtitle parses FFmpeg-extracted SRT output with
// go-astisub and confirms at least one non-empty subtitle cue survived muxing.
func ValidateExtractedTextSubtitle(rawSRT string) (int, error) {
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

// EscapeFFmpegFilterPath escapes a local file path for FFmpeg's subtitles=/ass=
// libavfilter option parser (including Windows drive-letter colons).
func EscapeFFmpegFilterPath(path string) string {
	s := filepath.ToSlash(path)
	s = strings.ReplaceAll(s, `\`, `\\`)
	s = strings.ReplaceAll(s, `:`, `\:`)
	s = strings.ReplaceAll(s, `'`, `\'`)
	s = strings.ReplaceAll(s, `[`, `\[`)
	s = strings.ReplaceAll(s, `]`, `\]`)
	return s
}
