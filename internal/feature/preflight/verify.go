package preflight

import (
	"context"

	preflightverify "github.com/FroyoCatqwq/OneMoreFFmpeg/internal/feature/preflight/verify"
)

const (
	SubtitleModeSoft = preflightverify.SubtitleModeSoft
	SubtitleModeBurn = preflightverify.SubtitleModeBurn
	SubtitleModeBoth = preflightverify.SubtitleModeBoth
	SubtitleModeNone = preflightverify.SubtitleModeNone
)

var (
	validSubtitleModes   = []string{SubtitleModeSoft, SubtitleModeBurn, SubtitleModeBoth, SubtitleModeNone}
	validSubtitleFormats = []string{"auto", "srt", "ass", "vtt", "pgs", "dvdsub", "dvbsub"}
)

type (
	syntheticSubtitle = preflightverify.SyntheticSubtitle
	verifyResult      = preflightverify.Result
)

type verifyOutputRequest struct {
	FFmpeg            string
	FFprobe           string
	FFplay            string
	OutPath           string
	PrimaryEncoders   []string
	PrimaryMediaTypes []string
	AllEncoders       []string
	AllMediaTypes     []string
	AttachedPic       bool
	HasCustomInput    bool
	Declared          declaredCatalog
	Opts              Options
}

type subtitleBurnInRequest struct {
	FFmpeg   string
	TmpDir   string
	Tag      string
	VideoEnc string
	Spec     resolvedFormat
	Profile  encoderProbeProfile
	Sub      syntheticSubtitle
	Declared declaredCatalog
	Opts     Options
}

type verifyCatalogAdapter struct {
	d declaredCatalog
}

func (a verifyCatalogAdapter) HasFilter(name string) bool {
	return a.d.hasFilter(name)
}

func (a verifyCatalogAdapter) EncoderCodecFamily(encoder string) string {
	return a.d.encoderCodecFamily(encoder)
}

func resolveSiblingTool(explicit, ffmpegPath, toolName string) string {
	return preflightverify.ResolveSiblingTool(explicit, ffmpegPath, toolName)
}

func writeSampleSubtitle(path string) error {
	return preflightverify.WriteSampleSubtitle(path)
}

func writeSampleBitmapSubtitle(path string) error {
	return preflightverify.WriteSampleBitmapSubtitle(path)
}

func (r *Runner) prepareSyntheticSubtitle(
	ctx context.Context,
	ffmpeg, tmpDir, tag, format string,
	opts Options,
) (syntheticSubtitle, error) {
	return preflightverify.PrepareSyntheticSubtitle(
		ctx,
		r.execRunner(opts.Timeout),
		ffmpeg,
		tmpDir,
		tag,
		format,
		removeProbeFile,
		stderrSummary,
	)
}

func (r *Runner) verifyFormatOutput(ctx context.Context, req verifyOutputRequest) verifyResult {
	return preflightverify.FormatOutput(ctx, preflightverify.OutputRequest{
		FFmpeg:            req.FFmpeg,
		FFprobe:           req.FFprobe,
		FFplay:            req.FFplay,
		OutPath:           req.OutPath,
		PrimaryEncoders:   req.PrimaryEncoders,
		PrimaryMediaTypes: req.PrimaryMediaTypes,
		AllEncoders:       req.AllEncoders,
		AllMediaTypes:     req.AllMediaTypes,
		AttachedPic:       req.AttachedPic,
		HasCustomInput:    req.HasCustomInput,
		VerifyPlay:        req.Opts.VerifyPlay,
		Catalog:           verifyCatalogAdapter{d: req.Declared},
		Runner:            r.execRunner(req.Opts.Timeout),
	})
}

func (r *Runner) verifySubtitleBurnIn(ctx context.Context, req subtitleBurnInRequest) verifyResult {
	pixFmt := req.Profile.PixelFormat
	if pixFmt == "" && isHardwareEncoder(req.VideoEnc) {
		pixFmt = "nv12"
	}
	var extra []string
	extra = append(extra, req.Profile.colorOutputArgs()...)
	extra = append(extra, req.Profile.videoBitrateArgs()...)
	extra = append(extra, req.Profile.ExtraOutputArgs...)

	return preflightverify.VerifySubtitleBurnIn(ctx, preflightverify.BurnInRequest{
		FFmpeg:          req.FFmpeg,
		TmpDir:          req.TmpDir,
		Tag:             req.Tag,
		VideoEnc:        req.VideoEnc,
		MuxerName:       req.Spec.MuxerName,
		FileExt:         req.Spec.FileExt,
		DetVideoSource:  req.Profile.videoLavfiSource(false),
		PixelFormat:     pixFmt,
		ExtraOutputArgs: extra,
		Sub:             req.Sub,
		Catalog:         verifyCatalogAdapter{d: req.Declared},
		Runner:          r.execRunner(req.Opts.Timeout),
		RemoveFile:      removeProbeFile,
	})
}
