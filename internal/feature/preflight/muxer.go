package preflight

import (
	"context"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"

	"golang.org/x/sync/errgroup"

	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/core/model"
	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/infra/ffexec"
)

type muxerCodecCandidate struct {
	CodecID   string
	MediaType string // video | audio
	Encoders  []string
	IsAudio   bool
}

// commonMuxerCodecMatrix lists canonical codec families probed by
// `--muxer <fmt> --codecs common`, deduplicated by CodecID and preferring fast
// software encoders so container compatibility checks stay deterministic and quick.
var commonMuxerCodecMatrix = []muxerCodecCandidate{
	{CodecID: "h264", MediaType: "video", Encoders: []string{"libx264", "libopenh264", "h264_nvenc", "h264_amf", "h264_qsv"}},
	{CodecID: "hevc", MediaType: "video", Encoders: []string{"libx265", "hevc_nvenc", "hevc_amf", "hevc_qsv"}},
	{CodecID: "av1", MediaType: "video", Encoders: []string{"libsvtav1", "av1_nvenc", "libaom-av1"}},
	{CodecID: "vp9", MediaType: "video", Encoders: []string{"libvpx-vp9"}},
	{CodecID: "mpeg4", MediaType: "video", Encoders: []string{"mpeg4", "libxvid"}},
	{CodecID: "flv1", MediaType: "video", Encoders: []string{"flv"}},
	{CodecID: "aac", MediaType: "audio", IsAudio: true, Encoders: []string{"aac", "libfdk_aac"}},
	{CodecID: "mp3", MediaType: "audio", IsAudio: true, Encoders: []string{"libmp3lame"}},
	{CodecID: "opus", MediaType: "audio", IsAudio: true, Encoders: []string{"libopus", "opus"}},
	{CodecID: "flac", MediaType: "audio", IsAudio: true, Encoders: []string{"flac"}},
	{CodecID: "vorbis", MediaType: "audio", IsAudio: true, Encoders: []string{"libvorbis", "vorbis"}},
}

type muxerProbeTask struct {
	Muxer        string
	VideoEncoder string
	AudioEncoder string
	CodecKey     string
}

func (r *Runner) runMuxerProbes(
	ctx context.Context,
	ffmpeg string,
	opts Options,
	declared declaredCatalog,
	hw *model.HardwareData,
) ([]model.PreflightMuxerProbe, error) {
	muxer := strings.TrimSpace(opts.Muxer)
	if muxer == "" {
		return nil, nil
	}

	tasks := buildMuxerProbeTasks(muxer, opts, declared)
	if len(tasks) == 0 {
		return nil, nil
	}

	// Seekable containers (mp4/mov/avi/mkv/flv) require a real seekable output
	// file rather than a pipe or -f null -. Write 1 frame to an auto-cleaned
	// temporary directory and remove it immediately after probing.
	tmpDir, err := createProbeTempDir(opts, "omf-preflight-muxer-*")
	if err != nil {
		return nil, err
	}
	defer func() { _ = os.RemoveAll(tmpDir) }()

	results := make([]model.PreflightMuxerProbe, len(tasks))
	var mu sync.Mutex
	var group errgroup.Group
	limit := opts.MaxParallel
	if limit <= 0 {
		limit = defaultMaxParallel
	}
	group.SetLimit(limit)

	muxerDeclared := declared.hasMuxer(muxer)

	for i, task := range tasks {
		group.Go(func() error {
			probe := r.probeOneMuxer(ctx, ffmpeg, tmpDir, i, task, muxerDeclared, declared, opts, hw)
			mu.Lock()
			results[i] = probe
			mu.Unlock()
			return nil
		})
	}
	_ = group.Wait()
	return results, nil
}

func buildMuxerProbeTasks(muxer string, opts Options, declared declaredCatalog) []muxerProbeTask {
	// Case 1: explicit --encoder and/or --audio-encoder combination(s).
	if len(opts.Encoders) > 0 || strings.TrimSpace(opts.AudioEncoder) != "" {
		audioEnc := strings.TrimSpace(opts.AudioEncoder)
		if len(opts.Encoders) == 0 {
			return []muxerProbeTask{{
				Muxer:        muxer,
				AudioEncoder: audioEnc,
				CodecKey:     canonicalCodecID(audioEnc),
			}}
		}
		tasks := make([]muxerProbeTask, 0, len(opts.Encoders))
		for _, enc := range opts.Encoders {
			enc = strings.TrimSpace(enc)
			if enc == "" {
				continue
			}
			if declared.isAudioEncoder(enc) && audioEnc == "" {
				tasks = append(tasks, muxerProbeTask{
					Muxer:        muxer,
					AudioEncoder: enc,
					CodecKey:     canonicalCodecID(enc),
				})
				continue
			}
			key := canonicalCodecID(enc)
			if audioEnc != "" {
				key += "+" + canonicalCodecID(audioEnc)
			}
			tasks = append(tasks, muxerProbeTask{
				Muxer:        muxer,
				VideoEncoder: enc,
				AudioEncoder: audioEnc,
				CodecKey:     key,
			})
		}
		return tasks
	}

	// Case 2: --codecs common or explicit comma-separated codec IDs (deduplicated by CodecID).
	requested := opts.Codecs
	useCommon := len(requested) == 0 || slices.ContainsFunc(requested, func(s string) bool {
		return strings.EqualFold(strings.TrimSpace(s), "common")
	})

	seenCodecID := map[string]bool{}
	var tasks []muxerProbeTask
	if useCommon {
		for _, cand := range commonMuxerCodecMatrix {
			if seenCodecID[cand.CodecID] {
				continue
			}
			seenCodecID[cand.CodecID] = true
			enc := firstDeclaredEncoder(cand.Encoders, declared)
			if enc == "" {
				enc = cand.Encoders[0]
			}
			t := muxerProbeTask{Muxer: muxer, CodecKey: cand.CodecID}
			if cand.IsAudio {
				t.AudioEncoder = enc
			} else {
				t.VideoEncoder = enc
			}
			tasks = append(tasks, t)
		}
		return tasks
	}

	for _, raw := range requested {
		codec := strings.ToLower(strings.TrimSpace(raw))
		if codec == "" {
			continue
		}
		codecID := canonicalCodecID(codec)
		if seenCodecID[codecID] {
			continue
		}
		seenCodecID[codecID] = true

		// Check if it matches a known matrix entry first.
		var matched *muxerCodecCandidate
		for i := range commonMuxerCodecMatrix {
			if commonMuxerCodecMatrix[i].CodecID == codecID {
				matched = &commonMuxerCodecMatrix[i]
				break
			}
		}
		if matched != nil {
			enc := firstDeclaredEncoder(matched.Encoders, declared)
			if enc == "" {
				enc = matched.Encoders[0]
			}
			t := muxerProbeTask{Muxer: muxer, CodecKey: matched.CodecID}
			if matched.IsAudio {
				t.AudioEncoder = enc
			} else {
				t.VideoEncoder = enc
			}
			tasks = append(tasks, t)
			continue
		}

		// Otherwise treat raw token as an encoder name directly.
		t := muxerProbeTask{Muxer: muxer, CodecKey: codecID}
		if declared.isAudioEncoder(codec) {
			t.AudioEncoder = codec
		} else {
			t.VideoEncoder = codec
		}
		tasks = append(tasks, t)
	}
	return tasks
}

func firstDeclaredEncoder(candidates []string, declared declaredCatalog) string {
	for _, enc := range candidates {
		if declared.hasEncoder(enc) {
			return enc
		}
	}
	return ""
}

func (r *Runner) probeOneMuxer(
	ctx context.Context,
	ffmpeg, tmpDir string,
	idx int,
	task muxerProbeTask,
	muxerDeclared bool,
	declared declaredCatalog,
	opts Options,
	hw *model.HardwareData,
) model.PreflightMuxerProbe {
	probe := model.PreflightMuxerProbe{
		Muxer:        task.Muxer,
		VideoEncoder: task.VideoEncoder,
		AudioEncoder: task.AudioEncoder,
		CodecKey:     task.CodecKey,
	}

	vDeclared := task.VideoEncoder == "" || declared.hasEncoder(task.VideoEncoder)
	aDeclared := task.AudioEncoder == "" || declared.hasEncoder(task.AudioEncoder)
	probe.Declared = muxerDeclared && vDeclared && aDeclared
	if !probe.Declared {
		probe.Status = model.PreflightStatusNotDeclared
		switch {
		case !muxerDeclared:
			probe.Hint = "Muxer " + task.Muxer + " is not declared by this FFmpeg build."
		case !vDeclared:
			probe.Hint = "Video encoder " + task.VideoEncoder + " is not declared by this FFmpeg build."
		default:
			probe.Hint = "Audio encoder " + task.AudioEncoder + " is not declared by this FFmpeg build."
		}
		return probe
	}

	outPath := filepath.Join(tmpDir, "probe-"+string(rune('a'+(idx%26)))+"-"+strings.ReplaceAll(task.CodecKey, "+", "_")+".out")
	args := []string{"-hide_banner", "-loglevel", "error", "-y"}
	if task.VideoEncoder != "" {
		args = append(args, "-f", "lavfi", "-i", "testsrc2=size=256x256:rate=30")
	}
	if task.AudioEncoder != "" {
		args = append(args, "-f", "lavfi", "-i", audioLavfiSource(task.AudioEncoder))
	}
	if task.VideoEncoder != "" {
		pixFmt := "yuv420p"
		if isHardwareEncoder(task.VideoEncoder) {
			pixFmt = "nv12"
		}
		args = append(args, "-frames:v", "1", "-pix_fmt", pixFmt, "-c:v", task.VideoEncoder)
	}
	if task.AudioEncoder != "" {
		args = append(args, "-t", "0.05", "-c:a", task.AudioEncoder)
	}
	args = append(args, "-f", task.Muxer, outPath)

	runner := r.execRunner(opts.Timeout)
	res, runErr := runner.Run(ctx, ffmpeg, args...)
	probe.CommandLine = ffexec.FormatCommand(ffmpeg, args)
	probe.DurationMs = res.DurationMs
	probe.ExitCode = res.ExitCode

	if runErr == nil && res.ExitCode == 0 {
		probe.Status = model.PreflightStatusSupported
		return probe
	}

	probe.Status = model.PreflightStatusDeclaredButFailed
	probe.StderrSummary = stderrSummary(res.Stderr)
	probe.RawStderr = res.Stderr
	probe.FailureReason, probe.Hint = ClassifyFailure("muxer_codec", task.Muxer+":"+task.CodecKey, inferBackend(task.VideoEncoder), res.Stderr, runErr, hw)
	return probe
}

func canonicalCodecID(name string) string {
	lower := strings.ToLower(strings.TrimSpace(name))
	switch {
	case lower == "h264" || lower == "libx264" || lower == "libopenh264" || strings.HasPrefix(lower, "h264_"):
		return "h264"
	case lower == "hevc" || lower == "h265" || lower == "libx265" || strings.HasPrefix(lower, "hevc_"):
		return "hevc"
	case lower == "av1" || lower == "libsvtav1" || lower == "libaom-av1" || lower == "librav1e" || strings.HasPrefix(lower, "av1_"):
		return "av1"
	case lower == "vp9" || lower == "libvpx-vp9" || strings.HasPrefix(lower, "vp9_"):
		return "vp9"
	case lower == "vp8" || lower == "libvpx" || strings.HasPrefix(lower, "vp8_"):
		return "vp8"
	case lower == "mpeg4" || lower == "libxvid":
		return "mpeg4"
	case lower == "flv" || lower == "flv1":
		return "flv1"
	case lower == "aac" || lower == "libfdk_aac" || strings.HasPrefix(lower, "aac_"):
		return "aac"
	case lower == "mp3" || lower == "libmp3lame":
		return "mp3"
	case lower == "opus" || lower == "libopus":
		return "opus"
	case lower == "vorbis" || lower == "libvorbis":
		return "vorbis"
	case lower == "flac":
		return "flac"
	default:
		return lower
	}
}
