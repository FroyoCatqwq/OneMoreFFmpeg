package preflight

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"time"

	apperrors "github.com/FroyoCatqwq/OneMoreFFmpeg/internal/core/errors"
	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/core/model"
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

// validatedInput holds the lightweight pre-cache gate metadata for `--input`
// (file existence, SMB2/3 + auth enforcement, and live SMB network health)
// without performing expensive clip extraction or ffprobe/decode staging.
type validatedInput struct {
	AbsPath      string
	SizeBytes    int64
	Transport    inputTransportMeta
	SMBHealthCfg SMBHealthConfig
	SMBHealth    *model.PreflightSMBHealth
}

// validatePreflightInput runs all lightweight security and connectivity gates
// for `--input` (rejecting unmounted smb://, missing/empty files, SMB1, guest
// sessions, and degraded SMB links) before consulting the preflight cache.
func validatePreflightInput(ctx context.Context, opts Options) (*validatedInput, error) {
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

	smbHealthCfg := EffectiveSMBHealthConfigWithBase(opts.SMBHealthDefaults, opts.SMBHealthConfig)
	var smbHealth *model.PreflightSMBHealth
	if transport.SourceType == "smb" {
		measured, hErr := checkSMBNetworkHealth(ctx, absPath, st.Size(), smbHealthCfg)
		if hErr != nil {
			return nil, hErr
		}
		smbHealth = &measured
	}

	return &validatedInput{
		AbsPath:      absPath,
		SizeBytes:    st.Size(),
		Transport:    transport,
		SMBHealthCfg: smbHealthCfg,
		SMBHealth:    smbHealth,
	}, nil
}

// stageValidatedInput transfers or extracts a bounded sample clip from a
// previously validated `--input` file and runs ffprobe + 1-frame decode checks.
// Only invoked on cache misses so cache hits avoid redundant SMB clip transfers.
func (r *Runner) stageValidatedInput(
	ctx context.Context,
	ffmpeg, ffprobe string,
	opts Options,
	validated *validatedInput,
) (*stagedInput, error) {
	if validated == nil {
		return nil, nil
	}
	absPath := validated.AbsPath
	totalSize := validated.SizeBytes
	transport := validated.Transport
	smbHealthCfg := validated.SMBHealthCfg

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
			SizeBytes:      totalSize,
			SMBDialect:     transport.SMBDialect,
			RemoteShare:    transport.RemoteShare,
			MountPoint:     transport.MountPoint,
			Authenticated:  transport.Authenticated,
			ChunkSizeBytes: chunkSize,
			SMBHealth:      validated.SMBHealth,
		},
	}

	start := time.Now()
	ext := filepath.Ext(absPath)
	if ext == "" {
		ext = ".bin"
	}

	switch {
	case transport.SourceType == "smb" && totalSize <= defaultFullStageMaxBytes:
		// Transfer the entire SMB file via bounded concurrent chunked reads into
		// the local temp directory so repeated preflight probes never re-hit SMB.
		dstPath := filepath.Join(tmpDir, "staged-input"+ext)
		chunks, written, copyErr := copyFileChunked(ctx, absPath, dstPath, totalSize, chunkSize, maxInputChunkWorkers, smbHealthCfg.ChunkTimeout)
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

	case totalSize > defaultFullStageMaxBytes:
		// Huge asset (> 64 MiB, e.g. 30-40 GB ProRes MOV on SMB or local disk):
		// verify chunked head+tail readability, then extract a 2s stream-copy
		// sample clip once into the local temp directory.
		chunks, readBytes, readErr := verifyFileHeadTailChunks(absPath, totalSize, min(chunkSize, 2<<20))
		if readErr != nil {
			staged.Close()
			return nil, apperrors.New(apperrors.E1004, "chunked head/tail verification failed on large input").
				WithCause(readErr.Error()).
				WithDetails(map[string]any{"input": absPath, "size_bytes": totalSize})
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
		chunks, readBytes, readErr := verifyFileHeadTailChunks(absPath, totalSize, min(chunkSize, 1<<20))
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
