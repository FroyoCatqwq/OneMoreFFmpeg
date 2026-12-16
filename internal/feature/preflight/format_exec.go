package preflight

import (
	"context"
	"fmt"
	"path/filepath"
	"strings"

	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/infra/ffexec"
)

func (r *Runner) execFormatProbe(
	ctx context.Context,
	ffmpeg, tmpDir string,
	idx int,
	suffix, phase, codecKey string,
	encoders []string,
	spec resolvedFormat,
	mediaTypes []string,
	profiles []encoderProbeProfile,
	subFormat string,
	attachedPic bool,
	useNoise bool,
	opts Options,
	staged *stagedInput,
) (ffexec.Result, []string, string, []string, string, error) {
	ext := spec.FileExt
	if ext == "" {
		ext = ".out"
	}
	outPath := filepath.Join(tmpDir, fmt.Sprintf("probe-%03d-%s-%s%s", idx, suffix, strings.ReplaceAll(codecKey, "+", "_"), ext))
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
		args = append(args, "-i", staged.StagedPath)
		inputCount++
		return stagedInputIdx
	}

	for i, enc := range encoders {
		mtype := "video"
		if i < len(mediaTypes) {
			mtype = mediaTypes[i]
		}
		var prof encoderProbeProfile
		if i < len(profiles) {
			prof = profiles[i]
		}
		switch mtype {
		case "audio":
			if staged != nil && staged.HasAudio {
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
			if staged != nil && staged.HasSubtitle && subFormat == "" {
				inIdx := ensureStagedInput()
				mapOpts = append(mapOpts, "-map", fmt.Sprintf("%d:s:0", inIdx))
			} else {
				if subInputIdx < 0 {
					chosenFmt := subFormat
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
					subFixture, wErr := r.prepareSyntheticSubtitle(ctx, ffmpeg, tmpDir, fmt.Sprintf("%03d-%s", idx, suffix), chosenFmt, opts)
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
			if mtype == "image" && staged != nil && staged.HasAttachedPic && staged.PicStreamIdx >= 0 {
				inIdx := ensureStagedInput()
				mapOpts = append(mapOpts, "-map", fmt.Sprintf("%d:%d", inIdx, staged.PicStreamIdx))
				usedStagedPic = true
			} else if staged != nil && staged.HasVideo {
				inIdx := ensureStagedInput()
				mapOpts = append(mapOpts, "-map", fmt.Sprintf("%d:v:0", inIdx))
			} else {
				if videoInputIdx < 0 {
					videoInputIdx = inputCount
					args = append(args, "-f", "lavfi", "-i", prof.videoLavfiSource(useNoise))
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
			if attachedPic {
				outputOpts = append(outputOpts, "-disposition:v:0", "attached_pic")
			}
		}
	}

	if stagedInputIdx >= 0 || attachedPic {
		args = append(args, mapOpts...)
	}
	args = append(args, outputOpts...)
	if strings.EqualFold(spec.MuxerName, "image2") {
		args = append(args, "-update", "1")
	}
	args = append(args, "-f", spec.MuxerName, outPath)

	runner := r.execRunner(opts.Timeout)
	res, runErr := runner.Run(ffexec.WithCommandPhase(ctx, phase), ffmpeg, args...)
	return res, args, outPath, tmpFiles, "", runErr
}
