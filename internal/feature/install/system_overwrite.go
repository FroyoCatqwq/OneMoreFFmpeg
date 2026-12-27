package install

import (
	"context"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	apperrors "github.com/FroyoCatqwq/OneMoreFFmpeg/internal/core/errors"
	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/core/model"
	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/feature/journal"
	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/infra/platform"
)

// SystemOverwriteOptions configures replacing system-level ffmpeg/ffprobe/ffplay
// binaries with the newly installed managed binaries.
type SystemOverwriteOptions struct {
	DataRoot        string
	SourceBinDir    string
	TargetDir       string // optional override; auto-detected from PATH or system default when empty
	System          bool
	AuthorizeSystem bool
	Force           bool
	Apply           bool
	Now             func() time.Time
	IsElevated      func() bool // defaults to platform.IsElevated; injectable for tests
}

var systemTrioNames = []string{"ffmpeg", "ffprobe", "ffplay"}

// ValidateSystemOverwriteGates enforces the explicit flag, elevation, and
// protected-directory requirements before touching any system binary.
func ValidateSystemOverwriteGates(opts SystemOverwriteOptions) (string, error) {
	if !opts.System || !opts.AuthorizeSystem {
		return "", apperrors.New(apperrors.E7005,
			"--overwrite-system-ffmpeg requires both --system and --authorize-system").
			WithDetails(map[string]any{
				"system":           opts.System,
				"authorize_system": opts.AuthorizeSystem,
			})
	}
	elevatedFn := opts.IsElevated
	if elevatedFn == nil {
		elevatedFn = platform.IsElevated
	}
	if opts.Apply && !elevatedFn() {
		return "", apperrors.New(apperrors.E6003,
			"overwriting system-level FFmpeg binaries requires Administrator/root privileges (re-run as Administrator or with sudo)").
			WithDetails(map[string]any{"elevated": false, "apply": true})
	}
	targetDir := strings.TrimSpace(opts.TargetDir)
	if targetDir == "" {
		targetDir = detectSystemFFmpegDir(opts.DataRoot)
	}
	targetDir = filepath.Clean(targetDir)
	if !filepath.IsAbs(targetDir) {
		return "", apperrors.New(apperrors.E7005, "system overwrite target directory must be absolute").
			WithDetails(map[string]any{"target_dir": targetDir})
	}
	if isProtectedSystemBinDir(targetDir) && !opts.Force {
		return "", apperrors.New(apperrors.E6003,
			"refusing to overwrite protected OS/package-manager directory without --force").
			WithDetails(map[string]any{
				"target_dir": targetDir,
				"hint":       "re-run with --force if you intentionally want to replace binaries in this protected directory",
			})
	}
	return targetDir, nil
}

// OverwriteSystemFFmpegTrio backs up existing system ffmpeg/ffprobe/ffplay
// binaries into a journaled backup directory and atomically replaces them with
// the newly installed binaries from opts.SourceBinDir.
func OverwriteSystemFFmpegTrio(ctx context.Context, opts SystemOverwriteOptions) (*model.SystemOverwriteInfo, error) {
	if err := ctx.Err(); err != nil {
		return nil, apperrors.ContextError(err, apperrors.E1006, apperrors.E9004, "system overwrite timed out", "system overwrite canceled")
	}
	targetDir, err := ValidateSystemOverwriteGates(opts)
	if err != nil {
		return nil, err
	}
	if strings.TrimSpace(opts.DataRoot) == "" {
		return nil, apperrors.New(apperrors.E7005, "data root is required for system overwrite backup journal")
	}

	if !opts.Apply {
		names := make([]string, 0, len(systemTrioNames))
		if sources, srcErr := collectTrioSources(opts.SourceBinDir); srcErr == nil {
			for _, s := range sources {
				names = append(names, s.exeName)
			}
		} else {
			// During `one-install --dry-run`, the archive has not been extracted yet,
			// so SourceBinDir does not exist on disk. Return the planned trio list
			// instead of failing dry-run with OMF-E5009.
			for _, base := range systemTrioNames {
				names = append(names, executableName(base))
			}
		}
		return &model.SystemOverwriteInfo{
			TargetDir: targetDir,
			Replaced:  names,
			DryRun:    true,
		}, nil
	}

	sources, err := collectTrioSources(opts.SourceBinDir)
	if err != nil {
		return nil, err
	}
	names := make([]string, 0, len(sources))
	for _, s := range sources {
		names = append(names, s.exeName)
	}

	// #nosec G301 -- system binary directory (e.g. /usr/local/bin) must remain 0o755
	if err := os.MkdirAll(targetDir, 0o755); err != nil {
		return nil, apperrors.New(apperrors.E6003, "cannot prepare system target directory").
			WithDetails(map[string]any{"target_dir": targetDir}).WithCause(err.Error())
	}

	now := opts.Now
	if now == nil {
		now = time.Now
	}
	journalID := journal.NewID()
	journalDir := filepath.Join(opts.DataRoot, "journal")
	backupDir := filepath.Join(opts.DataRoot, "backups", "system-overwrite-"+journalID)
	if err := os.MkdirAll(backupDir, 0o750); err != nil {
		return nil, apperrors.New(apperrors.E5009, "cannot create system overwrite backup directory").WithCause(err.Error())
	}

	rec := journal.Record{
		ID:        journalID,
		Action:    "system_overwrite",
		Status:    journal.StatusPending,
		Target:    targetDir,
		Previous:  backupDir,
		CreatedAt: now().UTC().Format(time.RFC3339),
		Details: map[string]string{
			"source_bin_dir": opts.SourceBinDir,
			"backup_dir":     backupDir,
			"binaries":       strings.Join(names, ","),
		},
	}
	_ = journal.Write(journalDir, rec)

	var backedUp []string
	var newlyCreated []string
	var replaced []string
	rollback := func(cause error) (*model.SystemOverwriteInfo, error) {
		for _, name := range backedUp {
			_ = copyBinaryAtomically(filepath.Join(backupDir, name), filepath.Join(targetDir, name))
		}
		for _, name := range newlyCreated {
			_ = os.Remove(filepath.Join(targetDir, name))
		}
		if len(backedUp) > 0 || len(newlyCreated) > 0 {
			rec.Status = journal.StatusRolledBack
		} else {
			rec.Status = journal.StatusFailed
		}
		rec.Details["error"] = cause.Error()
		_ = journal.Write(journalDir, rec)
		return nil, cause
	}

	for _, item := range sources {
		dstPath := filepath.Join(targetDir, item.exeName)
		existed := false
		if st, statErr := os.Stat(dstPath); statErr == nil {
			if st.IsDir() {
				return rollback(apperrors.New(apperrors.E6003, "refusing to overwrite directory at system binary path").
					WithDetails(map[string]any{"path": dstPath}))
			}
			existed = true
			if err := copyFileExact(dstPath, filepath.Join(backupDir, item.exeName), st.Mode()); err != nil {
				return rollback(apperrors.New(apperrors.E5009, "failed to back up existing system binary").
					WithDetails(map[string]any{"path": dstPath}).WithCause(err.Error()))
			}
			backedUp = append(backedUp, item.exeName)
		}
		if err := copyBinaryAtomically(item.srcPath, dstPath); err != nil {
			return rollback(apperrors.New(apperrors.E6003, "failed to overwrite system binary").
				WithDetails(map[string]any{"path": dstPath}).WithCause(err.Error()))
		}
		if !existed {
			newlyCreated = append(newlyCreated, item.exeName)
		}
		replaced = append(replaced, item.exeName)
	}

	rec.Status = journal.StatusCommitted
	rec.Details["backed_up"] = strings.Join(backedUp, ",")
	rec.Details["replaced"] = strings.Join(replaced, ",")
	_ = journal.Write(journalDir, rec)

	return &model.SystemOverwriteInfo{
		TargetDir: targetDir,
		Replaced:  replaced,
		BackedUp:  backedUp,
		BackupDir: backupDir,
		JournalID: journalID,
	}, nil
}

type trioSource struct {
	exeName string
	srcPath string
}

func collectTrioSources(sourceBinDir string) ([]trioSource, error) {
	dir := strings.TrimSpace(sourceBinDir)
	if dir == "" {
		return nil, apperrors.New(apperrors.E5009, "source bin directory is empty")
	}
	var out []trioSource
	hasFFmpeg := false
	for _, base := range systemTrioNames {
		exe := executableName(base)
		p := filepath.Join(dir, exe)
		st, err := os.Stat(p)
		if err != nil || st.IsDir() {
			continue
		}
		if base == "ffmpeg" {
			hasFFmpeg = true
		}
		out = append(out, trioSource{exeName: exe, srcPath: p})
	}
	if !hasFFmpeg {
		return nil, apperrors.New(apperrors.E5009, "managed ffmpeg binary not found in source bin directory").
			WithDetails(map[string]any{"source_bin_dir": dir})
	}
	return out, nil
}

func executableName(base string) string {
	if runtime.GOOS == "windows" {
		return base + ".exe"
	}
	return base
}

func detectSystemFFmpegDir(dataRoot string) string {
	if found, err := exec.LookPath("ffmpeg"); err == nil && strings.TrimSpace(found) != "" {
		resolved := found
		if eval, evalErr := filepath.EvalSymlinks(found); evalErr == nil && eval != "" {
			resolved = eval
		}
		managed := dataRoot != "" && (platform.LexicallyInside(dataRoot, found) || platform.LexicallyInside(dataRoot, resolved))
		if !managed {
			return filepath.Dir(found)
		}
	}
	if runtime.GOOS == "windows" {
		pf := strings.TrimSpace(os.Getenv("ProgramFiles"))
		if pf == "" {
			pf = `C:\Program Files`
		}
		return filepath.Join(pf, "OneMoreFFmpeg", "bin")
	}
	return "/usr/local/bin"
}

func isProtectedSystemBinDir(dir string) bool {
	cleaned := filepath.Clean(dir)
	if runtime.GOOS == "windows" {
		lower := strings.ToLower(cleaned)
		winDir := strings.ToLower(strings.TrimSpace(os.Getenv("SystemRoot")))
		if winDir == "" {
			winDir = `c:\windows`
		}
		return lower == filepath.Join(winDir, "system32") ||
			lower == filepath.Join(winDir, "syswow64") ||
			lower == winDir
	}
	switch cleaned {
	case "/usr/bin", "/bin", "/sbin", "/usr/sbin", "/opt/homebrew/bin":
		return true
	default:
		return false
	}
}

func copyFileExact(src, dst string, mode os.FileMode) error {
	// #nosec G304 -- opens validated source binary for authorized system-overwrite copy
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()
	if mode == 0 {
		mode = 0o755
	}
	// #nosec G304 -- writes authorized system-overwrite target binary with explicit mode
	out, err := os.OpenFile(dst, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, mode)
	if err != nil {
		return err
	}
	if _, err := io.Copy(out, in); err != nil {
		_ = out.Close()
		return err
	}
	if err := out.Sync(); err != nil {
		_ = out.Close()
		return err
	}
	return out.Close()
}

func copyBinaryAtomically(src, dst string) error {
	dir := filepath.Dir(dst)
	tmp, err := os.CreateTemp(dir, ".omf-sys-replace-*")
	if err != nil {
		return err
	}
	tmpPath := tmp.Name()
	cleanup := true
	defer func() {
		if cleanup {
			_ = os.Remove(tmpPath)
		}
	}()

	// #nosec G304 -- opens binary path to compute SHA-256 before/after system overwrite
	in, err := os.Open(src)
	if err != nil {
		_ = tmp.Close()
		return err
	}
	if _, err := io.Copy(tmp, in); err != nil {
		_ = in.Close()
		_ = tmp.Close()
		return err
	}
	_ = in.Close()
	if err := tmp.Sync(); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Chmod(0o755); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	if err := os.Rename(tmpPath, dst); err != nil {
		// On Windows os.Rename may fail if dst already exists; move old aside
		// temporarily, rename new in place, then remove old.
		if runtime.GOOS == "windows" {
			oldTmp := dst + fmt.Sprintf(".omf-old-%d", time.Now().UnixNano())
			if mvErr := os.Rename(dst, oldTmp); mvErr == nil {
				if renErr := os.Rename(tmpPath, dst); renErr == nil {
					_ = os.Remove(oldTmp)
					cleanup = false
					return nil
				}
				_ = os.Rename(oldTmp, dst)
			}
		}
		return err
	}
	cleanup = false
	return nil
}
