package preflight

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/alitto/pond/v2"

	apperrors "github.com/FroyoCatqwq/OneMoreFFmpeg/internal/core/errors"
	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/core/model"
	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/infra/ffexec"
	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/infra/logging"
)

const (
	defaultInputChunkSize    int64 = 4 << 20  // 4 MiB chunked reads
	defaultFullStageMaxBytes int64 = 64 << 20 // <= 64 MiB SMB files transfer via concurrent chunked copy; > 64 MiB extract a 2s sample clip
	maxInputChunkWorkers           = 4
)

type inputTransportMeta struct {
	SourceType    string // local | smb
	Mounted       bool
	Authenticated bool
	SMBDialect    string
	RemoteShare   string
	MountPoint    string
}

// stagedInput represents a validated, optionally chunk-staged local or SMB2/3
// input file ready for fast, repeated FFmpeg preflight probes.
type stagedInput struct {
	OriginalPath      string
	StagedPath        string
	CleanupDir        string
	Info              model.PreflightInputInfo
	HasVideo          bool
	HasAttachedPic    bool
	HasAudio          bool
	HasSubtitle       bool
	VideoStreamIdx    int
	PicStreamIdx      int
	AudioStreamIdx    int
	SubStreamIdx      int
	VideoDecodeOK     bool
	VideoDecodeReason string
	VideoDecodeError  string
	VideoDecodeHint   string
	AudioDecodeOK     bool
	AudioDecodeReason string
	AudioDecodeError  string
	AudioDecodeHint   string
}

func (s *stagedInput) Close() {
	if s == nil || s.CleanupDir == "" {
		return
	}
	cleanupProbeDir(s.CleanupDir)
}

func isAuthenticatedSMBUser(user string) bool {
	u := strings.TrimSpace(user)
	if u == "" {
		return false
	}
	low := strings.ToLower(u)
	return low != "guest" && low != "anonymous" && low != "nobody"
}

// preparePreflightInput validates a user-supplied `--input` file (enforcing
// mounted authenticated SMB2/SMB3 rules when on a network share), reads/stages
// it using bounded chunked I/O (or a 2s stream-copied clip for huge >64 MiB
// assets), and inventories its media streams via ffprobe.
func (r *Runner) preparePreflightInput(
	ctx context.Context,
	ffmpeg, ffprobe string,
	opts Options,
) (*stagedInput, error) {
	rawPath := strings.TrimSpace(opts.Input)
	if rawPath == "" {
		return nil, nil
	}
	if strings.HasPrefix(strings.ToLower(rawPath), "smb://") {
		return nil, apperrors.New(apperrors.E7005,
			"unmounted smb:// URLs are not supported; mount the SMB2/SMB3 share to a local drive/directory first").
			WithDetails(map[string]any{"input": rawPath})
	}

	absPath := rawPath
	if !filepath.IsAbs(absPath) {
		if resolved, err := filepath.Abs(absPath); err == nil {
			absPath = resolved
		}
	}

	transport, err := inspectInputTransport(rawPath, absPath)
	if err != nil {
		return nil, err
	}

	st, err := os.Stat(absPath)
	if err != nil {
		return nil, apperrors.New(apperrors.E7005, "preflight input file does not exist or cannot be accessed").
			WithCause(err.Error()).
			WithDetails(map[string]any{"input": rawPath})
	}
	if st.IsDir() {
		return nil, apperrors.New(apperrors.E7005, "preflight --input must be a media file, not a directory").
			WithDetails(map[string]any{"input": rawPath})
	}
	if st.Size() <= 0 {
		return nil, apperrors.New(apperrors.E7005, "preflight --input file is empty").
			WithDetails(map[string]any{"input": rawPath})
	}

	smbHealthCfg := EffectiveSMBHealthConfig(opts.SMBHealthConfig)
	var smbHealth *model.PreflightSMBHealth
	if transport.SourceType == "smb" {
		measured, hErr := checkSMBNetworkHealth(ctx, absPath, st.Size(), smbHealthCfg)
		if hErr != nil {
			return nil, hErr
		}
		smbHealth = &measured
	}

	chunkSize := opts.ChunkSizeBytes
	if chunkSize <= 0 {
		chunkSize = defaultInputChunkSize
	}

	tmpDir, err := createProbeTempDir(opts, "omf-preflight-in-*")
	if err != nil {
		return nil, err
	}

	staged := &stagedInput{
		OriginalPath:   absPath,
		StagedPath:     absPath,
		CleanupDir:     tmpDir,
		VideoStreamIdx: -1,
		PicStreamIdx:   -1,
		AudioStreamIdx: -1,
		SubStreamIdx:   -1,
		Info: model.PreflightInputInfo{
			Path:           absPath,
			SourceType:     transport.SourceType,
			SizeBytes:      st.Size(),
			SMBDialect:     transport.SMBDialect,
			RemoteShare:    transport.RemoteShare,
			MountPoint:     transport.MountPoint,
			Authenticated:  transport.Authenticated,
			ChunkSizeBytes: chunkSize,
			SMBHealth:      smbHealth,
		},
	}

	start := time.Now()
	ext := filepath.Ext(absPath)
	if ext == "" {
		ext = ".bin"
	}

	switch {
	case transport.SourceType == "smb" && st.Size() <= defaultFullStageMaxBytes:
		// Transfer the entire SMB file via bounded concurrent chunked reads into
		// the local temp directory so repeated preflight probes never re-hit SMB.
		dstPath := filepath.Join(tmpDir, "staged-input"+ext)
		chunks, written, copyErr := copyFileChunked(ctx, absPath, dstPath, st.Size(), chunkSize, maxInputChunkWorkers, smbHealthCfg.ChunkTimeout)
		if copyErr != nil {
			staged.Close()
			return nil, apperrors.New(apperrors.E1004, "chunked SMB input read failed").
				WithCause(copyErr.Error()).
				WithDetails(map[string]any{"input": absPath, "smb_dialect": transport.SMBDialect})
		}
		staged.StagedPath = dstPath
		staged.Info.TransferMode = "chunked_copy"
		staged.Info.ChunksRead = chunks
		staged.Info.StagedBytes = written
		staged.Info.TransferMs = time.Since(start).Milliseconds()

	case st.Size() > defaultFullStageMaxBytes:
		// Huge asset (> 64 MiB, e.g. 30-40 GB ProRes MOV on SMB or local disk):
		// verify chunked head+tail readability, then extract a 2s stream-copy
		// sample clip once into the local temp directory.
		chunks, readBytes, readErr := verifyFileHeadTailChunks(absPath, st.Size(), min(chunkSize, 2<<20))
		if readErr != nil {
			staged.Close()
			return nil, apperrors.New(apperrors.E1004, "chunked head/tail verification failed on large input").
				WithCause(readErr.Error()).
				WithDetails(map[string]any{"input": absPath, "size_bytes": st.Size()})
		}
		clipPath := filepath.Join(tmpDir, "staged-clip"+ext)
		clipSize, clipErr := r.extractSampleClip(ctx, ffmpeg, absPath, clipPath, opts.Timeout)
		if clipErr == nil && clipSize > 0 {
			staged.StagedPath = clipPath
			staged.Info.TransferMode = "chunked_clip_extract"
			staged.Info.ChunksRead = chunks
			staged.Info.StagedBytes = clipSize
			staged.Info.TransferMs = time.Since(start).Milliseconds()
		} else {
			// Fallback to direct bounded reading when container does not support stream copy.
			removeProbeFile(clipPath)
			staged.StagedPath = absPath
			staged.Info.TransferMode = "chunked_direct"
			staged.Info.ChunksRead = chunks
			staged.Info.StagedBytes = readBytes
			staged.Info.TransferMs = time.Since(start).Milliseconds()
		}

	default:
		// Small/medium local file (<= 64 MiB): verify readability via chunked head read.
		chunks, readBytes, readErr := verifyFileHeadTailChunks(absPath, st.Size(), min(chunkSize, 1<<20))
		if readErr != nil {
			staged.Close()
			return nil, apperrors.New(apperrors.E7005, "failed to read local preflight input file").
				WithCause(readErr.Error()).
				WithDetails(map[string]any{"input": absPath})
		}
		staged.StagedPath = absPath
		staged.Info.TransferMode = "direct_local"
		staged.Info.ChunksRead = chunks
		staged.Info.StagedBytes = readBytes
		staged.Info.TransferMs = time.Since(start).Milliseconds()
	}

	// Fast stream inventory via ffprobe (no -count_frames so it completes in <100ms),
	// followed by a 1-frame decode health check to catch decoder limitations
	// such as 8-bit libdavs2 rejecting 10-bit AVS2 streams.
	if ffprobe != "" {
		r.inspectStagedInputStreams(ctx, ffprobe, staged, opts.Timeout)
	}
	if ffmpeg != "" {
		r.checkStagedInputDecode(ctx, ffmpeg, staged, opts.Timeout)
	}

	logging.LogProbe(ctx, "preflight input staged",
		"tool", "preflight", "phase", "input_stage",
		"source_type", staged.Info.SourceType,
		"smb_dialect", staged.Info.SMBDialect,
		"transfer_mode", staged.Info.TransferMode,
		"size_bytes", staged.Info.SizeBytes,
		"staged_bytes", staged.Info.StagedBytes,
		"chunks_read", staged.Info.ChunksRead,
		"transfer_ms", staged.Info.TransferMs,
		"streams", strings.Join(staged.Info.DetectedStreams, ","))

	return staged, nil
}

// copyFileChunked transfers srcPath to dstPath using concurrent ReadAt/WriteAt
// chunks managed by github.com/alitto/pond/v2, enforcing a per-chunk read
// timeout so stalled or disconnected SMB links abort cleanly.
func copyFileChunked(ctx context.Context, srcPath, dstPath string, totalSize, chunkSize int64, workers int, chunkTimeout time.Duration) (int, int64, error) {
	if chunkSize <= 0 {
		chunkSize = defaultInputChunkSize
	}
	if workers <= 0 {
		workers = maxInputChunkWorkers
	}
	if chunkTimeout <= 0 {
		chunkTimeout = defaultSMBChunkTimeout
	}
	src, err := os.Open(srcPath)
	if err != nil {
		return 0, 0, err
	}
	defer func() { _ = src.Close() }()

	dst, err := os.OpenFile(dstPath, os.O_CREATE|os.O_RDWR|os.O_TRUNC, 0o600)
	if err != nil {
		return 0, 0, err
	}
	defer func() { _ = dst.Close() }()

	if err := dst.Truncate(totalSize); err != nil {
		return 0, 0, err
	}

	numChunks := int((totalSize + chunkSize - 1) / chunkSize)
	if numChunks < 1 {
		numChunks = 1
	}
	if workers > numChunks {
		workers = numChunks
	}

	chunkCtx, cancelChunks := context.WithCancel(ctx)
	defer cancelChunks()

	pool := pond.NewPool(workers)
	defer pool.StopAndWait()
	group := pool.NewGroupContext(chunkCtx)

	var (
		mu       sync.Mutex
		firstErr error
		written  int64
	)

	for i := range numChunks {
		offset := int64(i) * chunkSize
		length := min(chunkSize, totalSize-offset)
		group.Submit(func() {
			if chunkCtx.Err() != nil {
				return
			}
			buf := make([]byte, length)
			n, rErr := readFullAtWithTimeout(chunkCtx, src, buf, offset, chunkTimeout)
			if rErr != nil {
				mu.Lock()
				if firstErr == nil {
					firstErr = rErr
				}
				mu.Unlock()
				cancelChunks()
				return
			}
			if _, wErr := dst.WriteAt(buf[:n], offset); wErr != nil {
				mu.Lock()
				if firstErr == nil {
					firstErr = wErr
				}
				mu.Unlock()
				cancelChunks()
				return
			}
			mu.Lock()
			written += int64(n)
			mu.Unlock()
		})
	}
	_ = group.Wait()
	if firstErr != nil {
		return 0, 0, firstErr
	}
	return numChunks, written, nil
}

func readFullAtWithTimeout(ctx context.Context, r *os.File, buf []byte, off int64, timeout time.Duration) (int, error) {
	type res struct {
		n   int
		err error
	}
	ch := make(chan res, 1)
	go func() {
		n, err := readFullAt(r, buf, off)
		ch <- res{n: n, err: err}
	}()
	timer := time.NewTimer(timeout)
	defer timer.Stop()
	select {
	case out := <-ch:
		return out.n, out.err
	case <-ctx.Done():
		return 0, ctx.Err()
	case <-timer.C:
		return 0, fmt.Errorf("chunk read timed out after %s at offset %d", timeout, off)
	}
}

func readFullAt(r io.ReaderAt, buf []byte, off int64) (int, error) {
	total := 0
	for total < len(buf) {
		n, err := r.ReadAt(buf[total:], off+int64(total))
		total += n
		if err != nil {
			if err == io.EOF && total == len(buf) {
				return total, nil
			}
			return total, err
		}
		if n == 0 {
			return total, io.ErrUnexpectedEOF
		}
	}
	return total, nil
}

func verifyFileHeadTailChunks(path string, totalSize, chunkSize int64) (int, int64, error) {
	f, err := os.Open(path)
	if err != nil {
		return 0, 0, err
	}
	defer func() { _ = f.Close() }()

	headLen := min(chunkSize, totalSize)
	buf := make([]byte, headLen)
	nHead, err := readFullAt(f, buf, 0)
	if err != nil {
		return 0, 0, err
	}
	chunks := 1
	totalRead := int64(nHead)

	if totalSize > headLen {
		tailLen := min(chunkSize/2, totalSize-headLen)
		if tailLen > 0 {
			tailBuf := make([]byte, tailLen)
			nTail, err := readFullAt(f, tailBuf, totalSize-tailLen)
			if err != nil {
				return chunks, totalRead, err
			}
			chunks++
			totalRead += int64(nTail)
		}
	}
	return chunks, totalRead, nil
}

func (r *Runner) extractSampleClip(ctx context.Context, ffmpeg, srcPath, dstPath string, timeout time.Duration) (int64, error) {
	clipTimeout := max(timeout, 15*time.Second)
	runner := r.execRunner(clipTimeout)
	attempts := [][]string{
		{"-hide_banner", "-loglevel", "error", "-y", "-t", "2", "-i", srcPath, "-map", "0:v?", "-map", "0:a?", "-map", "0:s?", "-c", "copy", dstPath},
		{"-hide_banner", "-loglevel", "error", "-y", "-t", "2", "-i", srcPath, "-c", "copy", dstPath},
	}
	for _, args := range attempts {
		res, err := runner.Run(ffexec.WithCommandPhase(ctx, "input_stage_clip"), ffmpeg, args...)
		if err == nil && res.ExitCode == 0 {
			if info, stErr := os.Stat(dstPath); stErr == nil && info.Size() > 0 {
				return info.Size(), nil
			}
		}
		removeProbeFile(dstPath)
	}
	return 0, fmt.Errorf("stream-copy clip extraction did not succeed for %s", filepath.Base(srcPath))
}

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
