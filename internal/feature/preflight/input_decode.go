package preflight

import (
	"context"
	"encoding/json"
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

func (r *Runner) inspectStagedInputStreams(ctx context.Context, ffprobe string, staged *stagedInput, timeout time.Duration) {
	runner := r.execRunner(max(timeout, 8*time.Second))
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

// checkStagedInputDecode runs a fast 1-frame video decode and 0.2s audio decode
// health check on the staged input so decoder incompatibilities (e.g. 8-bit
// libdavs2 failing on 10-bit AVS2 with "Un-supported bit-depth 10 in this
// version") are diagnosed explicitly instead of being misreported as encoder
// failures.
func (r *Runner) checkStagedInputDecode(ctx context.Context, ffmpeg string, staged *stagedInput, timeout time.Duration) {
	if staged == nil {
		return
	}
	runner := r.execRunner(max(timeout, 8*time.Second))

	if staged.HasVideo {
		args := []string{
			"-hide_banner", "-v", "error", "-xerror",
			"-i", staged.StagedPath,
			"-map", "0:v:0",
			"-frames:v", "1",
			"-f", "null", "-",
		}
		res, err := runner.Run(ffexec.WithCommandPhase(ctx, "input_decode_video"), ffmpeg, args...)
		ok := err == nil && res.ExitCode == 0 && !hasSevereDecodeError(res.Stderr)
		staged.VideoDecodeOK = ok
		staged.Info.VideoDecodeOK = &ok
		if !ok {
			reason, hint := ClassifyFailure("decoder", "input_video", "cpu", res.Stderr, err, nil)
			if reason == ReasonUnknownError {
				reason = ReasonInputDecodeFailed
			}
			staged.VideoDecodeReason = reason
			staged.VideoDecodeError = stderrSummary(res.Stderr)
			staged.VideoDecodeHint = hint
			staged.Info.DecodeReason = reason
			staged.Info.DecodeError = staged.VideoDecodeError
			staged.Info.DecodeHint = hint
			logging.LogProbe(ctx, "preflight input video decode health check failed",
				"tool", "preflight", "phase", "input_decode_video",
				"reason", reason, "error", staged.VideoDecodeError)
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
		ok := err == nil && res.ExitCode == 0 && !hasSevereDecodeError(res.Stderr)
		staged.AudioDecodeOK = ok
		staged.Info.AudioDecodeOK = &ok
		if !ok {
			reason, hint := ClassifyFailure("decoder", "input_audio", "cpu", res.Stderr, err, nil)
			if reason == ReasonUnknownError {
				reason = ReasonInputDecodeFailed
			}
			staged.AudioDecodeReason = reason
			staged.AudioDecodeError = stderrSummary(res.Stderr)
			staged.AudioDecodeHint = hint
			if staged.Info.DecodeReason == "" {
				staged.Info.DecodeReason = reason
				staged.Info.DecodeError = staged.AudioDecodeError
				staged.Info.DecodeHint = hint
			}
			logging.LogProbe(ctx, "preflight input audio decode health check failed",
				"tool", "preflight", "phase", "input_decode_audio",
				"reason", reason, "error", staged.AudioDecodeError)
		}
	}
}

func hasSevereDecodeError(stderr string) bool {
	lower := strings.ToLower(stderr)
	return matchesAny(lower,
		"un-supported bit-depth",
		"unsupported bit-depth",
		"unsupported bit depth",
		"bit-depth 10 in this version",
		"10-bit is not supported",
		"failed to update decoder",
		"could not open codec",
		"decoder not found",
	)
}
