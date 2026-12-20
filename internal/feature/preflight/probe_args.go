package preflight

import (
	"fmt"

	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/core/model"
)

func buildProbeArgs(task probeTask, hw *model.HardwareData, profile encoderProbeProfile, useNoise bool, staged *stagedInput) []string {
	switch task.Kind {
	case "hwaccel":
		devSpec := task.Name
		if task.Name == "vaapi" {
			if node := firstRenderNode(hw); node != "" {
				devSpec = "vaapi=va:" + node
			}
		}
		return []string{
			"-hide_banner", "-loglevel", "error",
			"-init_hw_device", devSpec,
			"-f", "lavfi", "-i", profile.videoLavfiSource(useNoise),
			"-frames:v", "1", "-f", "null", "-",
		}
	case "encoder":
		return buildEncoderProbeArgs(task, hw, profile, useNoise, staged)
	case "filter":
		return buildFilterProbeArgs(task, hw, profile, useNoise)
	default:
		return []string{"-hide_banner", "-version"}
	}
}

func buildEncoderProbeArgs(task probeTask, hw *model.HardwareData, profile encoderProbeProfile, useNoise bool, staged *stagedInput) []string {
	if task.MediaType == "audio" {
		var args []string
		if staged != nil && staged.HasAudio {
			args = []string{"-hide_banner", "-loglevel", "error", "-i", staged.StagedPath, "-map", "0:a:0", "-t", defaultProbeAudioDuration}
		} else {
			args = []string{"-hide_banner", "-loglevel", "error", "-f", "lavfi", "-i", profile.audioLavfiSource(), "-t", defaultProbeAudioDuration}
		}
		args = append(args, profile.audioChannelArgs()...)
		args = append(args, profile.audioBitrateArgs()...)
		args = append(args, profile.ExtraOutputArgs...)
		return append(args, "-c:a", task.Name, "-f", "null", "-")
	}
	if task.MediaType == "image" {
		var args []string
		if staged != nil && staged.HasAttachedPic && staged.PicStreamIdx >= 0 {
			args = []string{"-hide_banner", "-loglevel", "error", "-i", staged.StagedPath, "-map", fmt.Sprintf("0:%d", staged.PicStreamIdx)}
		} else if staged != nil && staged.HasVideo {
			args = []string{"-hide_banner", "-loglevel", "error", "-i", staged.StagedPath, "-map", "0:v:0", "-frames:v", defaultProbeImageFrames}
		} else {
			args = []string{"-hide_banner", "-loglevel", "error", "-f", "lavfi", "-i", profile.videoLavfiSource(useNoise), "-frames:v", defaultProbeImageFrames}
		}
		if profile.PixelFormat != "" {
			args = append(args, "-pix_fmt", profile.PixelFormat)
		}
		args = append(args, profile.colorOutputArgs()...)
		args = append(args, profile.videoBitrateArgs()...)
		args = append(args, profile.ExtraOutputArgs...)
		return append(args, "-c:v", task.Name, "-f", "null", "-")
	}

	videoSrc := profile.videoLavfiSource(useNoise)
	switch task.Backend {
	case "vaapi":
		node := firstRenderNode(hw)
		if node == "" {
			node = "/dev/dri/renderD128"
		}
		return []string{
			"-hide_banner", "-loglevel", "error", "-vaapi_device", node,
			"-f", "lavfi", "-i", videoSrc,
			"-frames:v", defaultProbeVideoFrames, "-vf", "format=nv12,hwupload",
			"-c:v", task.Name, "-f", "null", "-",
		}
	case "vulkan":
		return []string{
			"-hide_banner", "-loglevel", "error", "-init_hw_device", "vulkan=vk:0", "-filter_hw_device", "vk",
			"-f", "lavfi", "-i", videoSrc,
			"-frames:v", defaultProbeVideoFrames, "-vf", "format=nv12,hwupload",
			"-c:v", task.Name, "-f", "null", "-",
		}
	case "d3d12va":
		return []string{
			"-hide_banner", "-loglevel", "error", "-init_hw_device", "d3d12va=d12", "-filter_hw_device", "d12",
			"-f", "lavfi", "-i", videoSrc,
			"-frames:v", defaultProbeVideoFrames, "-vf", "format=nv12,hwupload",
			"-c:v", task.Name, "-f", "null", "-",
		}
	default:
		var args []string
		if staged != nil && staged.HasVideo && profile.VideoSize == "" && profile.VideoRate == "" {
			args = []string{"-hide_banner", "-loglevel", "error", "-i", staged.StagedPath, "-map", "0:v:0", "-frames:v", defaultProbeVideoFrames}
		} else {
			args = []string{"-hide_banner", "-loglevel", "error", "-f", "lavfi", "-i", videoSrc, "-frames:v", defaultProbeVideoFrames}
		}
		if profile.PixelFormat != "" {
			args = append(args, "-pix_fmt", profile.PixelFormat)
		} else if isHardwareEncoder(task.Name) {
			args = append(args, "-pix_fmt", "nv12")
		}
		args = append(args, profile.colorOutputArgs()...)
		args = append(args, profile.videoBitrateArgs()...)
		args = append(args, profile.ExtraOutputArgs...)
		return append(args, "-c:v", task.Name, "-f", "null", "-")
	}
}

func buildFilterProbeArgs(task probeTask, hw *model.HardwareData, profile encoderProbeProfile, useNoise bool) []string {
	if task.MediaType == "audio" {
		return []string{
			"-hide_banner", "-loglevel", "error",
			"-f", "lavfi", "-i", profile.audioLavfiSource(),
			"-t", defaultProbeAudioDuration, "-ac", "2", "-af", task.Name, "-f", "null", "-",
		}
	}
	videoSrc := profile.videoLavfiSource(useNoise)
	switch task.Backend {
	case "cuda":
		return []string{
			"-hide_banner", "-loglevel", "error", "-init_hw_device", "cuda=cu:0", "-filter_hw_device", "cu",
			"-f", "lavfi", "-i", videoSrc,
			"-frames:v", defaultProbeVideoFrames, "-vf", "format=nv12,hwupload_cuda," + task.Name + ",hwdownload,format=nv12",
			"-f", "null", "-",
		}
	case "vaapi":
		node := firstRenderNode(hw)
		if node == "" {
			node = "/dev/dri/renderD128"
		}
		return []string{
			"-hide_banner", "-loglevel", "error", "-vaapi_device", node,
			"-f", "lavfi", "-i", videoSrc,
			"-frames:v", defaultProbeVideoFrames, "-vf", "format=nv12,hwupload," + task.Name + ",hwdownload,format=nv12",
			"-f", "null", "-",
		}
	case "qsv":
		return []string{
			"-hide_banner", "-loglevel", "error", "-init_hw_device", "qsv=qs", "-filter_hw_device", "qs",
			"-f", "lavfi", "-i", videoSrc,
			"-frames:v", defaultProbeVideoFrames, "-vf", "format=nv12,hwupload=extra_hw_frames=16," + task.Name + ",hwdownload,format=nv12",
			"-f", "null", "-",
		}
	case "vulkan":
		return []string{
			"-hide_banner", "-loglevel", "error", "-init_hw_device", "vulkan=vk:0", "-filter_hw_device", "vk",
			"-f", "lavfi", "-i", videoSrc,
			"-frames:v", defaultProbeVideoFrames, "-vf", "format=nv12,hwupload," + task.Name + ",hwdownload,format=nv12",
			"-f", "null", "-",
		}
	default:
		return []string{
			"-hide_banner", "-loglevel", "error",
			"-f", "lavfi", "-i", videoSrc,
			"-frames:v", defaultProbeVideoFrames, "-vf", task.Name, "-f", "null", "-",
		}
	}
}
