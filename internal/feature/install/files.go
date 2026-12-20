package install

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"golang.org/x/sync/errgroup"

	apperrors "github.com/FroyoCatqwq/OneMoreFFmpeg/internal/core/errors"
	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/core/model"
	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/feature/archive"
	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/infra/checksum"
	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/infra/ffexec"
	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/infra/output"
)

const installCopyBufSize = 512 * 1024

// TargetDir returns the versioned install directory for a release.
func TargetDir(dataRoot string, release model.Release) string {
	return targetDir(dataRoot, release)
}

func targetDir(dataRoot string, release model.Release) string {
	return filepath.Join(dataRoot, "apps", safeComponent(release.Provider), safeComponent(release.ReleaseTag), shortSHA(release.AssetSHA256))
}

func shortSHA(sum string) string {
	if len(sum) < 16 {
		return safeComponent(sum)
	}
	// The asset sha256 comes from an untrusted release file; never let path
	// separators or ".." leak into the versioned directory name.
	return safeComponent(strings.ToLower(sum[:16]))
}

func safeComponent(value string) string {
	cleaned := strings.Map(func(r rune) rune {
		switch {
		case r >= 'a' && r <= 'z', r >= 'A' && r <= 'Z', r >= '0' && r <= '9', r == '-', r == '_', r == '.':
			return r
		default:
			return '-'
		}
	}, strings.TrimSpace(value))
	if cleaned == "" || cleaned == "." || cleaned == ".." {
		return "unknown"
	}
	return cleaned
}

func installationIDFor(binaries model.InstallBinaries) string {
	sum := checksum.SumHex([]byte(binaries.FFmpegSHA256 + "|" + binaries.FFprobeSHA256 + "|" + binaries.FFplaySHA256))
	return "inst-" + sum[:16]
}

func checksumFile(ctx context.Context, path string) (string, error) {
	// #nosec G304 -- opens installed binary path to compute verification SHA-256
	file, err := os.Open(path)
	if err != nil {
		return "", apperrors.New(apperrors.E5009, "binary cannot be read").WithCause(err.Error())
	}
	defer file.Close()
	sum, _, err := checksum.StreamSHA256(ctx, file)
	if err != nil {
		return "", err
	}
	return sum, nil
}

func findBinDir(root string) (string, error) {
	var fallback string
	err := filepath.WalkDir(root, func(path string, entry os.DirEntry, err error) error {
		if err != nil || entry.IsDir() {
			return nil
		}
		name := strings.ToLower(entry.Name())
		if name == "ffmpeg" || name == "ffmpeg.exe" {
			dir := filepath.Dir(path)
			if ffexec.FindBinary(dir, "ffprobe") != "" {
				fallback = dir
				return filepath.SkipAll
			}
			if fallback == "" {
				fallback = dir
			}
		}
		return nil
	})
	if err != nil && err != filepath.SkipAll {
		return "", apperrors.New(apperrors.E5008, "archive cannot be inspected").WithCause(err.Error())
	}
	if fallback == "" {
		return "", apperrors.New(apperrors.E5008, "archive does not contain ffmpeg/ffprobe")
	}
	return fallback, nil
}

// findBinaryInRoots searches one or more extracted roots (e.g. primary binDir
// plus companion archive extract directories) for an executable named tool.
func findBinaryInRoots(roots []string, tool string) string {
	for _, root := range roots {
		if strings.TrimSpace(root) == "" {
			continue
		}
		if direct := ffexec.FindBinary(root, tool); direct != "" {
			return direct
		}
		var found string
		_ = filepath.WalkDir(root, func(path string, entry os.DirEntry, err error) error {
			if err != nil || entry.IsDir() {
				return nil
			}
			lower := strings.ToLower(entry.Name())
			if lower == tool || lower == tool+".exe" {
				found = path
				return filepath.SkipAll
			}
			return nil
		})
		if found != "" {
			return found
		}
	}
	return ""
}

func normalizeReleaseChannel(ch string) string {
	switch strings.ToLower(strings.TrimSpace(ch)) {
	case "stable", "release":
		return "stable"
	default:
		return "daily"
	}
}

// copyDocs keeps license/readme files from the archive root (best effort).
func copyDocs(sourceRoot, stage string) {
	copied := map[string]bool{}
	depthRoot := strings.Count(filepath.Clean(sourceRoot), string(os.PathSeparator))
	_ = filepath.WalkDir(sourceRoot, func(path string, entry os.DirEntry, err error) error {
		if err != nil || entry.IsDir() {
			return nil
		}
		if path == stage || strings.HasPrefix(path, stage+string(os.PathSeparator)) {
			return nil
		}
		if strings.Count(filepath.Clean(path), string(os.PathSeparator))-depthRoot > 2 {
			return nil
		}
		name := strings.ToUpper(entry.Name())
		matched := false
		for _, prefix := range []string{"LICENSE", "COPYING", "README", "NOTICE"} {
			if strings.HasPrefix(name, prefix) {
				matched = true
				break
			}
		}
		if !matched || copied[entry.Name()] {
			return nil
		}
		if copyFileWithMode(path, filepath.Join(stage, entry.Name()), false) == nil {
			copied[entry.Name()] = true
		}
		return nil
	})
}

func copyFileWithMode(source, destination string, executable bool) error {
	// #nosec G304 -- opens validated staged binary source during install copy
	in, err := os.Open(source)
	if err != nil {
		return apperrors.New(apperrors.E5009, "archive binary cannot be read").WithCause(err.Error())
	}
	defer in.Close()
	info, _ := in.Stat()
	mode := os.FileMode(0o644)
	if info != nil {
		mode = info.Mode().Perm()
	}
	mode |= 0o600
	if executable {
		mode |= 0o111
	}
	// #nosec G304 -- creates exclusive destination file inside managed install dir
	out, err := os.OpenFile(destination, os.O_CREATE|os.O_EXCL|os.O_WRONLY, mode)
	if err != nil {
		return apperrors.New(apperrors.E5009, "archive binary cannot be written").WithCause(err.Error())
	}
	buf := make([]byte, installCopyBufSize)
	_, copyErr := io.CopyBuffer(out, in, buf)
	closeErr := out.Close()
	if copyErr != nil {
		_ = os.Remove(destination)
		return apperrors.New(apperrors.E5009, "archive binary cannot be written").WithCause(copyErr.Error())
	}
	if closeErr != nil {
		_ = os.Remove(destination)
		return apperrors.New(apperrors.E5009, "archive binary cannot be closed").WithCause(closeErr.Error())
	}
	return nil
}

// copyAndHashFile copies source into a brand-new destination file while
// computing its SHA-256 in a single streaming pass so the exact bytes written
// to the private archive copy are verified without double-reading disk.
func copyAndHashFile(ctx context.Context, source, destination string) (string, error) {
	// #nosec G304 -- opens managed binary source for atomic copy
	in, err := os.Open(source)
	if err != nil {
		return "", apperrors.New(apperrors.E5009, "archive cannot be read").WithCause(err.Error())
	}
	defer in.Close()
	// #nosec G304 -- creates exclusive private (0o600) staging file inside managed dir
	out, err := os.OpenFile(destination, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
	if err != nil {
		return "", apperrors.New(apperrors.E5009, "private archive copy cannot be created").WithCause(err.Error())
	}
	hasher := sha256.New()
	buf := make([]byte, installCopyBufSize)
	for {
		if ctxErr := ctx.Err(); ctxErr != nil {
			_ = out.Close()
			_ = os.Remove(destination)
			return "", apperrors.New(apperrors.E9004, "context canceled").WithCause(ctxErr.Error())
		}
		n, readErr := in.Read(buf)
		if n > 0 {
			if _, writeErr := out.Write(buf[:n]); writeErr != nil {
				_ = out.Close()
				_ = os.Remove(destination)
				return "", apperrors.New(apperrors.E5009, "private archive copy cannot be written").WithCause(writeErr.Error())
			}
			_, _ = hasher.Write(buf[:n])
		}
		if readErr != nil {
			if readErr == io.EOF {
				break
			}
			_ = out.Close()
			_ = os.Remove(destination)
			return "", apperrors.New(apperrors.E5009, "archive cannot be read").WithCause(readErr.Error())
		}
	}
	if err := out.Close(); err != nil {
		_ = os.Remove(destination)
		return "", apperrors.New(apperrors.E5009, "private archive copy cannot be closed").WithCause(err.Error())
	}
	return hex.EncodeToString(hasher.Sum(nil)), nil
}

// moveOrCopyBinary moves an extracted binary within the same temp filesystem
// in O(1) time, falling back to a buffered copy on cross-device mounts.
func moveOrCopyBinary(source, destination string) error {
	if err := os.Rename(source, destination); err == nil {
		info, statErr := os.Stat(destination)
		mode := os.FileMode(0o755)
		if statErr == nil {
			mode = (info.Mode().Perm() | 0o711)
		}
		_ = os.Chmod(destination, mode)
		return nil
	}
	return copyFileWithMode(source, destination, true)
}

func validateBinaries(ctx context.Context, runner ffexec.Runner, stage string) error {
	if runner.Timeout <= 0 {
		runner.Timeout = 10 * time.Second
	}
	g, gctx := errgroup.WithContext(ctx)
	for _, name := range []string{"ffmpeg", "ffprobe"} {
		name := name
		g.Go(func() error {
			path := ffexec.FindBinary(filepath.Join(stage, "bin"), name)
			if path == "" {
				return apperrors.New(apperrors.E5008, "installed binary is missing").WithDetails(map[string]any{"binary": name})
			}
			result, err := runner.Run(gctx, path, "-hide_banner", "-version")
			if err != nil {
				return apperrors.New(apperrors.E5008, "installed binary cannot run").WithDetails(map[string]any{"binary": name}).WithCause(err.Error())
			}
			if result.ExitCode != 0 || strings.TrimSpace(result.Stdout) == "" {
				return apperrors.New(apperrors.E5008, "installed binary failed validation").WithDetails(map[string]any{"binary": name, "exit_code": result.ExitCode})
			}
			return nil
		})
	}
	return g.Wait()
}

func extractArchiveWithProgress(ctx context.Context, archivePath, displayName, extractDir string, factory ProgressFactory) error {
	if factory == nil {
		return archive.Extract(ctx, archivePath, extractDir)
	}
	var (
		bar     output.Progress
		barOnce sync.Once
	)
	onProgress := func(done, total int64) {
		barOnce.Do(func() {
			bar = factory("extracting "+displayName, total)
		})
		if bar != nil {
			bar.Update(done)
		}
	}
	err := archive.ExtractWithProgress(ctx, archivePath, extractDir, onProgress)
	if bar != nil {
		defer bar.Close()
		if err == nil {
			bar.Complete()
		} else if errors.Is(err, context.Canceled) || errors.Is(ctx.Err(), context.Canceled) {
			bar.Abort()
		} else {
			bar.Fail(err)
		}
	}
	return err
}

func hashStagedBinaries(ctx context.Context, paths map[string]string) (model.InstallBinaries, error) {
	var (
		mu  sync.Mutex
		out model.InstallBinaries
	)
	g, gctx := errgroup.WithContext(ctx)
	for name, binPath := range paths {
		name, binPath := name, binPath
		g.Go(func() error {
			sum, err := checksumFile(gctx, binPath)
			if err != nil {
				return err
			}
			mu.Lock()
			switch name {
			case "ffmpeg":
				out.FFmpegSHA256 = sum
			case "ffprobe":
				out.FFprobeSHA256 = sum
			case "ffplay":
				out.FFplaySHA256 = sum
			}
			mu.Unlock()
			return nil
		})
	}
	if err := g.Wait(); err != nil {
		return model.InstallBinaries{}, err
	}
	return out, nil
}
