package input

import (
	"context"
	"encoding/json/v2"
	"slices"
	"strings"
	"time"

	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/infra/ffexec"
	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/infra/logging"
)

type inputProbeJSON struct {
	Streams []struct {
		Index       int    `json:"index"`
		CodecType   string `json:"codec_type"`
		CodecName   string `json:"codec_name"`
		Disposition struct {
			AttachedPic int `json:"attached_pic"`
		} `json:"disposition"`
	} `json:"streams"`
}

func inspectStagedInputStreams(
	ctx context.Context,
	runnerFn func(timeout time.Duration) ffexec.Runner,
	ffprobe string,
	staged *Staged,
	timeout time.Duration,
) {
	runner := runnerFn(max(timeout, 8*time.Second))
	args := []string{
		"-hide_banner", "-v", "error",
		"-show_entries", "stream=index,codec_type,codec_name:stream_disposition=attached_pic",
		"-of", "json",
		staged.StagedPath,
	}
	res, err := runner.Run(ffexec.WithCommandPhase(ctx, "input_ffprobe"), ffprobe, args...)
	if err != nil || res.ExitCode != 0 {
		return
	}
	var parsed inputProbeJSON
	if err := json.Unmarshal([]byte(res.Stdout), &parsed); err != nil {
		return
	}
	for _, st := range parsed.Streams {
		switch st.CodecType {
		case "video":
			if st.Disposition.AttachedPic == 1 {
				if !staged.HasAttachedPic {
					staged.HasAttachedPic = true
					staged.PicStreamIdx = st.Index
				}
				staged.Info.DetectedStreams = append(staged.Info.DetectedStreams, "image(attached_pic):"+st.CodecName)
			} else {
				if !staged.HasVideo {
					staged.HasVideo = true
					staged.VideoStreamIdx = st.Index
				}
				staged.Info.DetectedStreams = append(staged.Info.DetectedStreams, "video:"+st.CodecName)
			}
		case "audio":
			if !staged.HasAudio {
				staged.HasAudio = true
				staged.AudioStreamIdx = st.Index
			}
			staged.Info.DetectedStreams = append(staged.Info.DetectedStreams, "audio:"+st.CodecName)
		case "subtitle":
			if !staged.HasSubtitle {
				staged.HasSubtitle = true
				staged.SubStreamIdx = st.Index
			}
			staged.Info.DetectedStreams = append(staged.Info.DetectedStreams, "subtitle:"+st.CodecName)
		}
	}
	staged.Info.DetectedStreams = slices.Compact(staged.Info.DetectedStreams)
}

func checkStagedInputDecode(
	ctx context.Context,
	runnerFn func(timeout time.Duration) ffexec.Runner,
	ffmpeg string,
	staged *Staged,
	timeout time.Duration,
	classifyFn func(target, stderr string, err error) (reason, hint, summary string),
) {
	if staged == nil {
		return
	}
	runner := runnerFn(max(timeout, 8*time.Second))
	classify := func(target, stderr string, err error) (string, string, string) {
		if classifyFn != nil {
			return classifyFn(target, stderr, err)
		}
		return "input_decode_failed", "", strings.TrimSpace(stderr)
	}

	if staged.HasVideo {
		args := []string{
			"-hide_banner", "-v", "error", "-xerror",
			"-i", staged.StagedPath,
			"-map", "0:v:0",
			"-frames:v", "1",
			"-f", "null", "-",
		}
		res, err := runner.Run(ffexec.WithCommandPhase(ctx, "input_decode_video"), ffmpeg, args...)
		ok := err == nil && res.ExitCode == 0 && !HasSevereDecodeError(res.Stderr)
		staged.VideoDecodeOK = ok
		staged.Info.VideoDecodeOK = &ok
		if !ok {
			reason, hint, summary := classify("input_video", res.Stderr, err)
			staged.VideoDecodeReason = reason
			staged.VideoDecodeError = summary
			staged.VideoDecodeHint = hint
			staged.Info.DecodeReason = reason
			staged.Info.DecodeError = summary
			staged.Info.DecodeHint = hint
			logging.LogProbe(ctx, "preflight input video decode health check failed",
				"tool", "preflight", "phase", "input_decode_video",
				"reason", reason, "error", summary)
		}
	}

	if staged.HasAudio {
		args := []string{
			"-hide_banner", "-v", "error", "-xerror",
			"-i", staged.StagedPath,
			"-map", "0:a:0",
			"-t", "0.2",
			"-f", "null", "-",
		}
		res, err := runner.Run(ffexec.WithCommandPhase(ctx, "input_decode_audio"), ffmpeg, args...)
		ok := err == nil && res.ExitCode == 0 && !HasSevereDecodeError(res.Stderr)
		staged.AudioDecodeOK = ok
		staged.Info.AudioDecodeOK = &ok
		if !ok {
			reason, hint, summary := classify("input_audio", res.Stderr, err)
			staged.AudioDecodeReason = reason
			staged.AudioDecodeError = summary
			staged.AudioDecodeHint = hint
			if staged.Info.DecodeReason == "" {
				staged.Info.DecodeReason = reason
				staged.Info.DecodeError = summary
				staged.Info.DecodeHint = hint
			}
			logging.LogProbe(ctx, "preflight input audio decode health check failed",
				"tool", "preflight", "phase", "input_decode_audio",
				"reason", reason, "error", summary)
		}
	}
}

// HasSevereDecodeError reports whether FFmpeg decode stderr indicates a fatal
// decoder limitation (e.g. 8-bit libdavs2 rejecting 10-bit AVS2 streams).
func HasSevereDecodeError(stderr string) bool {
	lower := strings.ToLower(stderr)
	for _, needle := range []string{
		"un-supported bit-depth",
		"unsupported bit-depth",
		"unsupported bit depth",
		"bit-depth 10 in this version",
		"10-bit is not supported",
		"failed to update decoder",
		"could not open codec",
		"decoder not found",
	} {
		if strings.Contains(lower, needle) {
			return true
		}
	}
	return false
}
