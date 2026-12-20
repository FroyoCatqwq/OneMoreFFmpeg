package preflight

import (
	"context"
	"fmt"
	"path/filepath"
	"strings"

	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/infra/ffexec"
)

type formatExecRequest struct {
	FFmpeg      string
	TmpDir      string
	Index       int
	Suffix      string
	Phase       string
	CodecKey    string
	Encoders    []string
	Spec        resolvedFormat
	MediaTypes  []string
	Profiles    []encoderProbeProfile
	SubFormat   string
	AttachedPic bool
	UseNoise    bool
	Opts        Options
	Staged      *stagedInput
}

func (r *Runner) execFormatProbe(ctx context.Context, req formatExecRequest) (ffexec.Result, []string, string, []string, string, error) {
	ext := req.Spec.FileExt
	if ext == "" {
		ext = ".out"
	}
	outPath := filepath.Join(req.TmpDir, fmt.Sprintf("probe-%03d-%s-%s%s", req.Index, req.Suffix, strings.ReplaceAll(req.CodecKey, "+", "_"), ext))
	args := []string{"-hide_banner", "-loglevel", "error", "-y"}

	var outputOpts []string
	var mapOpts []string
	var tmpFiles []string
	inputCount := 0
	stagedInputIdx := -1
	videoInputIdx := -1
	audioInputIdx := -1
	subInputIdx := -1

	ensureStagedInput := func() int {
		if stagedInputIdx >= 0 {
			return stagedInputIdx
		}
		stagedInputIdx = inputCount
		args = append(args, "-i", req.Staged.StagedPath)
		inputCount++
		return stagedInputIdx
	}

	for i, enc := range req.Encoders {
		mtype := "video"
		if i < len(req.MediaTypes) {
			mtype = req.MediaTypes[i]
		}
		var prof encoderProbeProfile
		if i < len(req.Profiles) {
			prof = req.Profiles[i]
		}
		switch mtype {
		case "audio":
			if req.Staged != nil && req.Staged.HasAudio {
				inIdx := ensureStagedInput()
				mapOpts = append(mapOpts, "-map", fmt.Sprintf("%d:a:0", inIdx))
			} else {
				if audioInputIdx < 0 {
					audioInputIdx = inputCount
					args = append(args, "-f", "lavfi", "-i", prof.audioLavfiSource())
					inputCount++
				}
				mapOpts = append(mapOpts, "-map", fmt.Sprintf("%d:a:0", audioInputIdx))
			}
			outputOpts = append(outputOpts, "-t", defaultProbeAudioDuration)
			outputOpts = append(outputOpts, prof.audioChannelArgs()...)
			outputOpts = append(outputOpts, prof.audioBitrateArgs()...)
			outputOpts = append(outputOpts, prof.ExtraOutputArgs...)
			outputOpts = append(outputOpts, "-c:a", enc)
		case "subtitle":
			if req.Staged != nil && req.Staged.HasSubtitle && req.SubFormat == "" {
				inIdx := ensureStagedInput()
				mapOpts = append(mapOpts, "-map", fmt.Sprintf("%d:s:0", inIdx))
			} else {
				if subInputIdx < 0 {
					chosenFmt := req.SubFormat
					if chosenFmt == "" {
						if prof.BitmapSubtitle {
							chosenFmt = "pgs"
							if strings.EqualFold(enc, "xsub") {
								chosenFmt = "dvdsub"
							}
						} else {
							chosenFmt = "srt"
						}
					}
					if (strings.EqualFold(enc, "dvdsub") || strings.EqualFold(enc, "dvbsub")) &&
						(chosenFmt == "dvdsub" || chosenFmt == "dvbsub") {
						chosenFmt = "pgs"
					}
					subFixture, wErr := r.prepareSyntheticSubtitle(ctx, req.FFmpeg, req.TmpDir, fmt.Sprintf("%03d-%s", req.Index, req.Suffix), chosenFmt, req.Opts)
					if wErr != nil {
						return ffexec.Result{}, nil, outPath, tmpFiles, "Unable to write sample subtitle file for format probe: " + wErr.Error(), nil
					}
					tmpFiles = append(tmpFiles, subFixture.Path)
					if subFixture.Format == "pgs" {
						args = append(args, "-fix_sub_duration")
					}
					subInputIdx = inputCount
					args = append(args, "-i", subFixture.Path)
					inputCount++
				}
				mapOpts = append(mapOpts, "-map", fmt.Sprintf("%d:s:0", subInputIdx))
			}
			outputOpts = append(outputOpts, "-c:s", enc)
		default: // video or image
			usedStagedPic := false
			if mtype == "image" && req.Staged != nil && req.Staged.HasAttachedPic && req.Staged.PicStreamIdx >= 0 {
				inIdx := ensureStagedInput()
				mapOpts = append(mapOpts, "-map", fmt.Sprintf("%d:%d", inIdx, req.Staged.PicStreamIdx))
				usedStagedPic = true
			} else if req.Staged != nil && req.Staged.HasVideo {
				inIdx := ensureStagedInput()
				mapOpts = append(mapOpts, "-map", fmt.Sprintf("%d:v:0", inIdx))
			} else {
				if videoInputIdx < 0 {
					videoInputIdx = inputCount
					args = append(args, "-f", "lavfi", "-i", prof.videoLavfiSource(req.UseNoise))
					inputCount++
				}
				mapOpts = append(mapOpts, "-map", fmt.Sprintf("%d:v:0", videoInputIdx))
			}
			frames := defaultProbeImageFrames
			if mtype == "video" {
				frames = defaultProbeVideoFrames
			}
			if !usedStagedPic {
				outputOpts = append(outputOpts, "-frames:v", frames)
			}
			if prof.PixelFormat != "" {
				outputOpts = append(outputOpts, "-pix_fmt", prof.PixelFormat)
			} else if isHardwareEncoder(enc) {
				outputOpts = append(outputOpts, "-pix_fmt", "nv12")
			}
			outputOpts = append(outputOpts, prof.colorOutputArgs()...)
			outputOpts = append(outputOpts, prof.videoBitrateArgs()...)
			outputOpts = append(outputOpts, prof.ExtraOutputArgs...)
			outputOpts = append(outputOpts, "-c:v", enc)
			if req.AttachedPic {
				outputOpts = append(outputOpts, "-disposition:v:0", "attached_pic")
			}
		}
	}

	if stagedInputIdx >= 0 || req.AttachedPic {
		args = append(args, mapOpts...)
	}
	args = append(args, outputOpts...)
	if strings.EqualFold(req.Spec.MuxerName, "image2") {
		args = append(args, "-update", "1")
	}
	args = append(args, "-f", req.Spec.MuxerName, outPath)

	runner := r.execRunner(req.Opts.Timeout)
	res, runErr := runner.Run(ffexec.WithCommandPhase(ctx, req.Phase), req.FFmpeg, args...)
	return res, args, outPath, tmpFiles, "", runErr
}
