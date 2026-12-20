// Package input handles preflight --input validation, SMB2/SMB3 dialect and
// authentication checks, SMB network health gating, chunked staging, and fast
// stream/decode health inspection.
package input

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"time"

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

// TransportMeta describes the local or SMB2/SMB3 transport backing an input file.
type TransportMeta struct {
	SourceType    string // local | smb
	Mounted       bool
	Authenticated bool
	SMBDialect    string
	RemoteShare   string
	MountPoint    string
}

// Staged represents a validated, optionally chunk-staged local or SMB2/3
// input file ready for fast, repeated FFmpeg preflight probes.
type Staged struct {
	OriginalPath      string
	StagedPath        string
	CleanupDir        string
	CleanupFn         func(string)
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

// Close removes any temporary staging directory created for this input.
func (s *Staged) Close() {
	if s == nil || s.CleanupDir == "" {
		return
	}
	if s.CleanupFn != nil {
		s.CleanupFn(s.CleanupDir)
		return
	}
	_ = os.RemoveAll(s.CleanupDir)
}

// IsAuthenticatedSMBUser reports whether an SMB session username represents an
// authenticated account rather than an empty/guest/anonymous session.
func IsAuthenticatedSMBUser(user string) bool {
	u := strings.TrimSpace(user)
	if u == "" {
		return false
	}
	low := strings.ToLower(u)
	return low != "guest" && low != "anonymous" && low != "nobody"
}

// Validated holds the lightweight pre-cache gate metadata for `--input`
// (file existence, SMB2/3 + auth enforcement, and live SMB network health)
// without performing expensive clip extraction or ffprobe/decode staging.
type Validated struct {
	AbsPath      string
	SizeBytes    int64
	Transport    TransportMeta
	SMBHealthCfg SMBHealthConfig
	SMBHealth    *model.PreflightSMBHealth
}

// Validate runs all lightweight security and connectivity gates for `--input`
// (rejecting unmounted smb://, missing/empty files, SMB1, guest sessions, and
// degraded SMB links) before consulting the preflight cache.
func Validate(ctx context.Context, rawInput string, smbOverride *SMBHealthConfig) (*Validated, error) {
	rawPath := strings.TrimSpace(rawInput)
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

	transport, err := InspectTransport(rawPath, absPath)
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

	smbHealthCfg := EffectiveSMBHealthConfig(smbOverride)
	var smbHealth *model.PreflightSMBHealth
	if transport.SourceType == "smb" {
		measured, hErr := CheckSMBNetworkHealth(ctx, absPath, st.Size(), smbHealthCfg)
		if hErr != nil {
			return nil, hErr
		}
		smbHealth = &measured
	}

	return &Validated{
		AbsPath:      absPath,
		SizeBytes:    st.Size(),
		Transport:    transport,
		SMBHealthCfg: smbHealthCfg,
		SMBHealth:    smbHealth,
	}, nil
}

// StageOptions configures input staging, clip extraction, and decode diagnostics.
type StageOptions struct {
	FFmpeg          string
	FFprobe         string
	ChunkSizeBytes  int64
	Timeout         time.Duration
	ExecRunner      func(timeout time.Duration) ffexec.Runner
	CreateTempDir   func(prefix string) (string, error)
	CleanupDir      func(dir string)
	RemoveFile      func(path string)
	ClassifyFailure func(target, stderr string, err error) (reason, hint, summary string)
}

// Stage transfers or extracts a bounded sample clip from a previously validated
// `--input` file and runs ffprobe + 1-frame decode checks.
func Stage(ctx context.Context, opts StageOptions, validated *Validated) (*Staged, error) {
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

	createTmp := opts.CreateTempDir
	if createTmp == nil {
		createTmp = func(prefix string) (string, error) { return os.MkdirTemp("", prefix) }
	}
	tmpDir, err := createTmp("omf-preflight-in-*")
	if err != nil {
		return nil, err
	}
	removeFile := opts.RemoveFile
	if removeFile == nil {
		removeFile = func(p string) { _ = os.Remove(p) }
	}

	staged := &Staged{
		OriginalPath:   absPath,
		StagedPath:     absPath,
		CleanupDir:     tmpDir,
		CleanupFn:      opts.CleanupDir,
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
		dstPath := filepath.Join(tmpDir, "staged-input"+ext)
		chunks, written, copyErr := CopyFileChunked(ctx, absPath, dstPath, totalSize, chunkSize, maxInputChunkWorkers, smbHealthCfg.ChunkTimeout)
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
		chunks, readBytes, readErr := VerifyFileHeadTailChunks(absPath, totalSize, min(chunkSize, 2<<20))
		if readErr != nil {
			staged.Close()
			return nil, apperrors.New(apperrors.E1004, "chunked head/tail verification failed on large input").
				WithCause(readErr.Error()).
				WithDetails(map[string]any{"input": absPath, "size_bytes": totalSize})
		}
		clipPath := filepath.Join(tmpDir, "staged-clip"+ext)
		clipSize, clipErr := extractSampleClip(ctx, opts.ExecRunner, opts.FFmpeg, absPath, clipPath, opts.Timeout, removeFile)
		if clipErr == nil && clipSize > 0 {
			staged.StagedPath = clipPath
			staged.Info.TransferMode = "chunked_clip_extract"
			staged.Info.ChunksRead = chunks
			staged.Info.StagedBytes = clipSize
			staged.Info.TransferMs = time.Since(start).Milliseconds()
		} else {
			removeFile(clipPath)
			staged.StagedPath = absPath
			staged.Info.TransferMode = "chunked_direct"
			staged.Info.ChunksRead = chunks
			staged.Info.StagedBytes = readBytes
			staged.Info.TransferMs = time.Since(start).Milliseconds()
		}

	default:
		chunks, readBytes, readErr := VerifyFileHeadTailChunks(absPath, totalSize, min(chunkSize, 1<<20))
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

	if opts.FFprobe != "" && opts.ExecRunner != nil {
		inspectStagedInputStreams(ctx, opts.ExecRunner, opts.FFprobe, staged, opts.Timeout)
	}
	if opts.FFmpeg != "" && opts.ExecRunner != nil {
		checkStagedInputDecode(ctx, opts.ExecRunner, opts.FFmpeg, staged, opts.Timeout, opts.ClassifyFailure)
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
