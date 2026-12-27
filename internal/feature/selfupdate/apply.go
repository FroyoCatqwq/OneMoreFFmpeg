package selfupdate

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"syscall"
	"time"

	apperrors "github.com/FroyoCatqwq/OneMoreFFmpeg/internal/core/errors"
	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/infra/logging"
	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/infra/netpolicy"
)

// Apply downloads the update, verifies SHA-256, and replaces the executable.
// On Windows the running exe can be renamed but not overwritten, so the old
// binary is moved aside before the new one is put in place; on failure the old
// binary is restored. Apply holds an executable-level mutex distinct from
// DataRoot so concurrent updates serialize cleanly.
func (o Options) Apply(ctx context.Context, u *Update) error {
	o = o.normalized()
	if u == nil {
		return apperrors.New(apperrors.E7001, "no update to apply")
	}
	if strings.TrimSpace(o.Executable) == "" {
		return apperrors.New(apperrors.E7001, "executable path is required")
	}
	if !netpolicy.IsStrictURL(u.AssetURL) {
		return apperrors.New(apperrors.E4001, "update asset url must be https")
	}
	dir := o.Dir
	if dir == "" {
		dir = filepath.Dir(o.Executable)
	}
	staging := filepath.Join(dir, u.AssetName)
	if samePath(staging, o.Executable) {
		return apperrors.New(apperrors.E7001, "staging path equals executable")
	}
	unlock, err := o.acquireUpdateLock()
	if err != nil {
		return err
	}
	defer unlock()

	if err := os.MkdirAll(dir, 0o750); err != nil {
		return apperrors.New(apperrors.E5009, "cannot create update staging directory").WithCause(err.Error())
	}

	ops := o.FileOps
	if ops == nil {
		ops = realFileOps{}
	}
	if err := cleanupCommittedBackupLocked(ops, o.Executable); err != nil {
		logging.FromContext(ctx).Debug("previous committed backup cleanup skipped", "err", err)
	}
	backup := o.Executable + ".old"
	if existingState, stateErr := readState(ops, o.Executable); stateErr == nil && existingState.Stage != "" && existingState.Stage != "committed" {
		if existingState.Stage == "backup_created" || existingState.Stage == "replaced" {
			return apperrors.New(apperrors.E5009, "previous self-update did not finish; run `one-more-ffmpeg update --recover` first").
				WithDetails(map[string]any{"stage": existingState.Stage, "backup": existingState.Backup})
		}
	}
	if _, statErr := ops.Stat(backup); statErr == nil {
		return apperrors.New(apperrors.E5009, "previous update backup still exists; run `one-more-ffmpeg update --recover` first").
			WithDetails(map[string]any{"backup": backup})
	}
	var progress Progress
	completeProgress := func() {
		if progress != nil {
			progress.Complete()
		}
	}
	failProgress := func(err error) {
		if progress == nil {
			return
		}
		if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) ||
			errors.Is(ctx.Err(), context.Canceled) || errors.Is(ctx.Err(), context.DeadlineExceeded) {
			progress.Abort()
		} else {
			progress.Fail(err)
		}
	}

	if err := o.downloadAndStage(ctx, u, dir, staging, ops, stageProgressCallbacks{
		onStart: func(total int64) {
			if progress != nil {
				progress.Close()
				progress = nil
			}
			if o.Progress != nil {
				progress = o.Progress(u.AssetName, total)
			}
		},
		onUpdate: func(written int64) {
			if progress != nil {
				progress.Update(written)
			}
		},
		failProgress: func(err error) {
			failProgress(err)
			if progress != nil {
				progress.Close()
				progress = nil
			}
		},
	}); err != nil {
		if progress != nil {
			progress.Close()
		}
		return err
	}
	if progress != nil {
		defer progress.Close()
	}

	if err := o.swapAndCommit(ctx, u, staging, ops, completeProgress, failProgress); err != nil {
		return err
	}
	return nil
}

type stageProgressCallbacks struct {
	onStart      func(contentLength int64)
	onUpdate     func(written int64)
	failProgress func(error)
}

func (o Options) downloadAndStage(
	ctx context.Context,
	u *Update,
	dir, staging string,
	ops FileOps,
	cb stageProgressCallbacks,
) error {
	baseClient, cleanupClient, err := o.resolveApplyBaseHTTPClient()
	if err != nil {
		return err
	}
	defer cleanupClient()

	candidates := netpolicy.GitHubDownloadCandidates(u.AssetURL, o.GitHubMirror)
	var lastErr error
	for idx, candidate := range candidates {
		if err := ctx.Err(); err != nil {
			return apperrors.ContextError(err, apperrors.E4001, apperrors.E4006, "update download timed out", "update download canceled")
		}
		err := o.downloadAndStageOnce(ctx, baseClient, candidate, u, dir, staging, ops, cb)
		if err == nil {
			return nil
		}
		lastErr = err
		if idx == len(candidates)-1 || ctx.Err() != nil {
			return err
		}
		if typed, ok := apperrors.As(err); ok && (typed.Code == apperrors.E5009 || typed.Code == apperrors.E4006 || typed.Code == apperrors.E9004) {
			return err
		}
		if o.Warn != nil {
			o.Warn(fmt.Sprintf("update download from %s failed (%s); falling back to %s",
				netpolicy.URLHostForDisplay(candidate),
				apperrors.From(err).Message,
				netpolicy.URLHostForDisplay(candidates[idx+1])))
		}
	}
	return lastErr
}

func (o Options) downloadAndStageOnce(
	ctx context.Context,
	baseClient *http.Client,
	downloadURL string,
	u *Update,
	dir, staging string,
	ops FileOps,
	cb stageProgressCallbacks,
) error {
	httpClient := applyStrictRedirectPolicy(baseClient, downloadURL)
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, downloadURL, nil)
	if err != nil {
		return apperrors.New(apperrors.E4001, "update request could not be built").WithCause(err.Error())
	}
	resp, err := httpClient.Do(req)
	if err != nil {
		if ctxErr := ctx.Err(); ctxErr != nil {
			return apperrors.ContextError(ctxErr, apperrors.E4001, apperrors.E4006, "update download timed out", "update download canceled")
		}
		if typed, ok := apperrors.As(err); ok {
			return typed
		}
		return apperrors.New(apperrors.E4001, "update download failed").WithCause(err.Error())
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return apperrors.New(apperrors.E4001, "update download returned an error").
			WithDetails(map[string]any{"status": resp.StatusCode})
	}
	if resp.ContentLength > maxUpdateBytes {
		return apperrors.New(apperrors.E4004, "update exceeds size limit")
	}

	tmp, err := os.CreateTemp(dir, u.AssetName+".*.part")
	if err != nil {
		return apperrors.New(apperrors.E5009, "cannot create update temporary file").WithCause(err.Error())
	}
	tmpPath := tmp.Name()
	ok := false
	defer func() {
		_ = tmp.Close()
		if !ok {
			_ = os.Remove(tmpPath)
		}
	}()

	cb.onStart(resp.ContentLength)
	hasher := sha256.New()
	buf := make([]byte, 128*1024)
	var total int64
	for {
		n, readErr := resp.Body.Read(buf)
		if n > 0 {
			total += int64(n)
			if total > maxUpdateBytes {
				err := apperrors.New(apperrors.E4004, "update exceeds size limit")
				cb.failProgress(err)
				return err
			}
			if _, writeErr := tmp.Write(buf[:n]); writeErr != nil {
				wrapped := apperrors.New(apperrors.E5009, "cannot write staged update").WithCause(writeErr.Error())
				cb.failProgress(wrapped)
				return wrapped
			}
			_, _ = hasher.Write(buf[:n])
			cb.onUpdate(total)
		}
		if readErr == io.EOF {
			break
		}
		if readErr != nil {
			var wrapped error
			if ctxErr := ctx.Err(); ctxErr != nil {
				wrapped = apperrors.ContextError(ctxErr, apperrors.E4001, apperrors.E4006, "update download timed out", "update download canceled")
			} else {
				wrapped = apperrors.New(apperrors.E4001, "update download stream failed").WithCause(readErr.Error())
			}
			cb.failProgress(wrapped)
			return wrapped
		}
	}
	if sum := hex.EncodeToString(hasher.Sum(nil)); sum != u.SHA256 {
		err := apperrors.New(apperrors.E4002, "update sha256 mismatch").
			WithDetails(map[string]any{"expected": u.SHA256, "actual": sum})
		cb.failProgress(err)
		return err
	}
	targetMode := os.FileMode(0o755)
	if info, err := os.Stat(o.Executable); err == nil {
		targetMode = info.Mode().Perm()
	}
	if err := tmp.Chmod(targetMode); err != nil {
		wrapped := apperrors.New(apperrors.E5009, "cannot set permissions on staged update").WithCause(err.Error())
		cb.failProgress(wrapped)
		return wrapped
	}
	if err := tmp.Close(); err != nil {
		wrapped := apperrors.New(apperrors.E5009, "cannot close staged update").WithCause(err.Error())
		cb.failProgress(wrapped)
		return wrapped
	}
	if err := ops.Rename(tmpPath, staging); err != nil {
		wrapped := apperrors.New(apperrors.E5009, "cannot stage update").WithCause(err.Error())
		cb.failProgress(wrapped)
		return wrapped
	}
	ok = true
	return nil
}

func (o Options) resolveApplyBaseHTTPClient() (*http.Client, func(), error) {
	if o.HTTPClient != nil {
		return o.HTTPClient, func() {}, nil
	}
	tr, err := netpolicy.NewRoundTripper(30*time.Second, o.Proxy)
	if err != nil {
		return nil, nil, err
	}
	cl := &http.Client{Timeout: 5 * time.Minute, Transport: tr}
	cleanup := func() {
		if closer, ok := tr.(io.Closer); ok {
			_ = closer.Close()
		} else {
			cl.CloseIdleConnections()
		}
	}
	return cl, cleanup, nil
}

func applyStrictRedirectPolicy(base *http.Client, assetURL string) *http.Client {
	clone := *base
	originScheme := ""
	if parsed, parseErr := url.Parse(strings.TrimSpace(assetURL)); parseErr == nil && parsed != nil {
		originScheme = strings.ToLower(parsed.Scheme)
	}
	clone.CheckRedirect = netpolicy.NewStrictRedirectPolicy(netpolicy.RedirectOptions{
		MaxRedirects:         10,
		RequireStickyHTTPS:   true,
		InitialScheme:        originScheme,
		InvalidURLCode:       apperrors.E4001,
		InvalidURLMessage:    "redirect target must be https",
		DowngradeMessage:     "redirect must not downgrade https",
		RedirectLimitCode:    apperrors.E4003,
		RedirectLimitMessage: "too many redirects",
		RedactDetailsURL:     true,
	}).Check
	return &clone
}

func (o Options) swapAndCommit(ctx context.Context, u *Update, staging string, ops FileOps, completeProgress func(), failProgress func(error)) error {
	cleanupCleanFailure := func() {
		_ = ops.Remove(staging)
		_ = ops.Remove(statePathFor(o.Executable))
	}
	state := updateState{Version: u.Version, Stage: "staged", Executable: o.Executable, Staging: staging}
	if err := writeState(ops, o.Executable, state); err != nil {
		_ = ops.Remove(staging)
		failProgress(err)
		return err
	}
	if info, err := ops.Stat(staging); err != nil || info.Size() < 1 {
		err := apperrors.New(apperrors.E4002, "staged update is empty")
		cleanupCleanFailure()
		failProgress(err)
		return err
	}
	state.Stage = "verified"
	if err := writeState(ops, o.Executable, state); err != nil {
		cleanupCleanFailure()
		failProgress(err)
		return err
	}

	backup := o.Executable + ".old"
	if _, err := ops.Stat(backup); err == nil {
		err := apperrors.New(apperrors.E5009, "previous update backup still exists; run `one-more-ffmpeg update --recover` first").
			WithDetails(map[string]any{"backup": backup})
		cleanupCleanFailure()
		failProgress(err)
		return err
	}
	// Write-ahead log backup_created before renaming so a crash right after
	// ops.Rename(o.Executable, backup) is always recoverable via update --recover.
	state.Stage = "backup_created"
	state.Backup = backup
	if err := writeState(ops, o.Executable, state); err != nil {
		cleanupCleanFailure()
		wrapped := apperrors.New(apperrors.E5009, "write update state failed; executable untouched").WithCause(err.Error())
		failProgress(wrapped)
		return wrapped
	}
	if err := ops.Rename(o.Executable, backup); err != nil {
		cleanupCleanFailure()
		wrapped := apperrors.New(apperrors.E5009, "cannot move running executable aside").WithCause(err.Error())
		failProgress(wrapped)
		return wrapped
	}
	if err := ops.Rename(staging, o.Executable); err != nil {
		rollbackErr := ops.Rename(backup, o.Executable)
		if rollbackErr != nil {
			wrapped := apperrors.New(apperrors.E5009,
				"install updated executable and restore previous executable failed; backup retained at "+backup).
				WithDetails(map[string]any{"backup": backup}).
				WithCause(fmt.Sprintf("%v; restore: %v", err, rollbackErr))
			failProgress(wrapped)
			return wrapped
		}
		cleanupCleanFailure()
		wrapped := apperrors.New(apperrors.E5009, "update failed; previous executable restored").WithCause(err.Error())
		failProgress(wrapped)
		return wrapped
	}
	state.Stage = "replaced"
	replacedStateErr := writeState(ops, o.Executable, state)
	state.Stage = "committed"
	commitStateErr := writeState(ops, o.Executable, state)
	// Flush and stop the progress bar BEFORE removing the backup or logging so
	// stderr status messages can never interleave with an active progress bar.
	if completeProgress != nil {
		completeProgress()
	}
	if replacedStateErr != nil {
		logging.FromContext(ctx).Warn("update state write failed after replacement", "err", replacedStateErr)
	}
	if commitStateErr != nil {
		logging.FromContext(ctx).Warn("update commit state write failed", "err", commitStateErr)
	}
	if err := ops.Remove(backup); err != nil && !errors.Is(err, os.ErrNotExist) {
		if commitStateErr != nil {
			return apperrors.New(apperrors.E5009, "update installed but commit state and backup cleanup failed; run `one-more-ffmpeg update --recover`").
				WithDetails(map[string]any{"backup": backup}).
				WithCause(fmt.Sprintf("%v; remove: %v", commitStateErr, err))
		}
		// On Windows, deleting a renamed running executable fails with access
		// denied while this process is alive. Leave state=committed + .old so
		// the next invocation (or `update --recover`) cleans it cleanly.
		if isWindowsDeferredBackupError(o.GOOS, err) {
			logging.FromContext(ctx).Debug("update backup cleanup deferred until process exit", "backup", backup, "err", err)
			return nil
		}
		logging.FromContext(ctx).Warn("update backup cleanup failed", "backup", backup, "err", err)
		return nil
	}
	_ = ops.Remove(statePathFor(o.Executable))
	return nil
}

func isWindowsDeferredBackupError(goos string, err error) bool {
	if goos == "" {
		goos = runtime.GOOS
	}
	if goos != "windows" {
		return false
	}
	if errors.Is(err, os.ErrPermission) {
		return true
	}
	errno, ok := errors.AsType[syscall.Errno](err)
	// ERROR_ACCESS_DENIED (5) or ERROR_SHARING_VIOLATION (32)
	return ok && (errno == 5 || errno == 32)
}
