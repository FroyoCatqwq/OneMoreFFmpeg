package preflight

import (
	"context"
	"slices"
	"strings"
	"sync"
	"sync/atomic"

	apperrors "github.com/FroyoCatqwq/OneMoreFFmpeg/internal/core/errors"
	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/core/model"
	"golang.org/x/sync/errgroup"
)

type formatProbeTask struct {
	Format   string
	Encoders []string
	CodecKey string
}

func (r *Runner) runFormatProbes(
	ctx context.Context,
	ffmpeg string,
	opts Options,
	declared declaredCatalog,
	hw *model.HardwareData,
	staged *stagedInput,
) ([]model.PreflightFormatProbe, []model.Warning, error) {
	rawFormat := strings.TrimSpace(opts.Format)
	if rawFormat == "" {
		return nil, nil, nil
	}

	spec := r.resolveOutputFormat(ctx, opts, rawFormat, declared)
	tasks := buildFormatProbeTasks(spec, opts, declared)
	if len(tasks) == 0 {
		return nil, nil, nil
	}

	tmpDir, err := createProbeTempDir(opts, "omf-preflight-fmt-*")
	if err != nil {
		return nil, nil, err
	}
	defer cleanupProbeDir(tmpDir)

	ffprobe := resolveSiblingTool(opts.Installation.FFprobe, ffmpeg, "ffprobe")
	ffplay := resolveSiblingTool(opts.Installation.FFplay, ffmpeg, "ffplay")

	tracker := newProbeProgressTracker(opts.ProgressWriter, "format "+rawFormat, len(tasks), opts.Now)
	defer tracker.Close()

	results := make([]model.PreflightFormatProbe, len(tasks))
	var ffprobeMissing atomic.Bool
	var ffplayMissing atomic.Bool
	var mu sync.Mutex
	var group errgroup.Group
	limit := opts.MaxParallel
	if limit <= 0 {
		limit = defaultParallelism()
	}
	group.SetLimit(limit)

	for i, task := range tasks {
		group.Go(func() error {
			label := strings.Join(task.Encoders, "+")
			tracker.Start(label)
			defer tracker.Done(label)
			probe, missingProbe, missingPlay := r.probeOneFormat(ctx, formatProbeRequest{
				FFmpeg:   ffmpeg,
				FFprobe:  ffprobe,
				FFplay:   ffplay,
				TmpDir:   tmpDir,
				Index:    i,
				Task:     task,
				Spec:     spec,
				Declared: declared,
				Opts:     opts,
				HW:       hw,
				Staged:   staged,
			})
			if missingProbe {
				ffprobeMissing.Store(true)
			}
			if missingPlay {
				ffplayMissing.Store(true)
			}
			mu.Lock()
			results[i] = probe
			mu.Unlock()
			return nil
		})
	}
	_ = group.Wait()

	var warnings []model.Warning
	if ffprobeMissing.Load() {
		warnings = append(warnings, model.Warning{
			Code:    string(apperrors.W1002),
			Message: "ffprobe binary not found alongside ffmpeg; skipped ffprobe stream verification (outputs not marked verified)",
		})
	}
	if opts.VerifyPlay && ffplayMissing.Load() {
		warnings = append(warnings, model.Warning{
			Code:    string(apperrors.W1002),
			Message: "ffplay binary not found alongside ffmpeg; skipped ffplay playback check (ffprobe + ffmpeg decode verification still ran)",
		})
	}
	return results, warnings, nil
}

func buildFormatProbeTasks(spec resolvedFormat, opts Options, declared declaredCatalog) []formatProbeTask {
	requested := requestedEncoders(opts)
	allowedMedia := effectiveFormatMediaTypes(opts, spec)

	var tasks []formatProbeTask
	seen := map[string]bool{}
	addTask := func(encs []string) {
		if len(encs) == 0 {
			return
		}
		key := strings.Join(encs, "+")
		if seen[key] {
			return
		}
		seen[key] = true
		families := make([]string, len(encs))
		for i, e := range encs {
			families[i] = declared.encoderCodecFamily(e)
		}
		tasks = append(tasks, formatProbeTask{
			Format:   spec.InputName,
			Encoders: encs,
			CodecKey: strings.Join(families, "+"),
		})
	}

	addAllMatching := func() {
		for _, enc := range allNonExperimentalEncoders(declared, allowedMedia) {
			addTask([]string{enc})
		}
	}

	if opts.All || strings.EqualFold(strings.TrimSpace(opts.Scope), "all") {
		addAllMatching()
	}

	for _, tok := range requested {
		if strings.EqualFold(tok, "all") {
			addAllMatching()
			continue
		}
		if strings.Contains(tok, "+") {
			var combo []string
			for part := range strings.SplitSeq(tok, "+") {
				if p := strings.TrimSpace(part); p != "" {
					combo = append(combo, p)
				}
			}
			addTask(combo)
			continue
		}
		addTask([]string{tok})
	}
	return tasks
}

func softSubtitleEncoderForFormat(subFmt string, declared declaredCatalog) string {
	switch strings.ToLower(strings.TrimSpace(subFmt)) {
	case "pgs":
		// FFmpeg demuxes/muxes HDMV PGS via stream copy (no PGS encoder exists).
		return "copy"
	case "dvdsub":
		if declared.hasEncoder("dvdsub") {
			return "dvdsub"
		}
		return "copy"
	case "dvbsub":
		if declared.hasEncoder("dvbsub") {
			return "dvbsub"
		}
		return "copy"
	case "ass":
		if declared.hasEncoder("ass") {
			return "ass"
		}
	case "vtt":
		if declared.hasEncoder("webvtt") {
			return "webvtt"
		}
	case "srt":
		if declared.hasEncoder("srt") {
			return "srt"
		}
		if declared.hasEncoder("subrip") {
			return "subrip"
		}
	}
	return ""
}

func companionFormatStreams(spec resolvedFormat, declared declaredCatalog) (audioEnc, subEnc string) {
	if defAudio := spec.MuxerDefaults.DefaultAudio; defAudio != "" {
		if enc := declared.findPreferredEncoderForCodec(defAudio); enc != "" && !declared.isExperimentalEncoder(enc) && !isHardwareEncoder(enc) {
			audioEnc = enc
		}
	}
	defSub := spec.MuxerDefaults.DefaultSubtitle
	if defSub == "" {
		switch strings.ToLower(spec.MuxerName) {
		case "mp4", "mov", "3gp", "3g2":
			defSub = "mov_text"
		case "matroska":
			defSub = "subrip"
		case "webm":
			defSub = "webvtt"
		}
	}
	if defSub != "" {
		if enc := declared.findPreferredEncoderForCodec(defSub); enc != "" && !declared.isExperimentalEncoder(enc) && !knownEncoderProfile(enc, "subtitle").BitmapSubtitle {
			subEnc = enc
		}
	}
	return audioEnc, subEnc
}

func combineFormatNotes(resolutionHint string, profiles []encoderProbeProfile) string {
	var parts []string
	if resolutionHint != "" {
		parts = append(parts, resolutionHint)
	}
	for _, p := range profiles {
		if p.Note != "" && !slices.Contains(parts, p.Note) {
			parts = append(parts, p.Note)
		}
	}
	return strings.Join(parts, "; ")
}
