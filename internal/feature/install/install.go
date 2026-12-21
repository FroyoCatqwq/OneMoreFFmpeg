// Package install extracts a downloaded FFmpeg archive into a versioned
// directory, records a manifest and switches the `current` pointer.
package install

import (
	"context"
	"os"
	"path/filepath"
	"runtime"
	"time"

	apperrors "github.com/FroyoCatqwq/OneMoreFFmpeg/internal/core/errors"
	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/core/model"
	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/feature/archive"
	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/feature/journal"
	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/infra/ffexec"
	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/infra/logging"
	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/infra/output"
	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/infra/platform"
)

// ProgressFactory creates a progress bar for archive extraction.
type ProgressFactory func(label string, total int64) output.Progress

type Options struct {
	DataRoot          string
	Release           model.Release
	ArchivePath       string
	CompanionArchives map[string]string
	Apply             bool
	Force             bool
	NoCurrent         bool
	EmitLock          bool
	System            bool
	Now               func() time.Time
	Runner            ffexec.Runner
	Progress          ProgressFactory
	Stage             func(string)
}

// Run installs one archive. Without Apply it only validates and previews.
func Run(ctx context.Context, opts Options) (model.InstallData, error) {
	logger := logging.FromContext(ctx)
	logger.Debug("install run", "apply", opts.Apply, "provider", opts.Release.Provider,
		"release", opts.Release.ReleaseTag, "variant", opts.Release.Variant)
	if err := validateInstallOptions(opts); err != nil {
		return model.InstallData{}, err
	}
	now := opts.Now
	if now == nil {
		now = time.Now
	}

	releaseChannel := normalizeReleaseChannel(opts.Release.Channel)
	dir := targetDir(opts.DataRoot, opts.Release)
	preview := buildPreviewData(opts, dir, releaseChannel)

	if reused, ok, err := tryReuseExistingInstall(ctx, opts, dir, releaseChannel, now); ok || err != nil {
		return reused, err
	}
	if _, err := os.Stat(dir); err == nil && !opts.Force {
		return model.InstallData{}, apperrors.New(apperrors.E5003, "install directory already exists").WithDetails(map[string]any{"dir": dir})
	}
	if !opts.Apply {
		return preview, nil
	}

	stat, err := os.Stat(opts.ArchivePath)
	if err != nil || stat.IsDir() {
		return model.InstallData{}, apperrors.New(apperrors.E7007, "archive file does not exist").WithDetails(map[string]any{"path": opts.ArchivePath})
	}

	journalID := journal.NewID()
	staged, cleanupArchives, err := stageAndVerifyArchives(ctx, opts, journalID)
	if err != nil {
		return model.InstallData{}, err
	}
	defer cleanupArchives()

	tx, err := beginInstallTransaction(opts, dir, journalID)
	if err != nil {
		return model.InstallData{}, err
	}
	defer tx.restoreOnFailure()

	tempDir := filepath.Join(opts.DataRoot, "tmp", journalID)
	extractDir := filepath.Join(tempDir, "extract")
	if err := os.MkdirAll(extractDir, 0o750); err != nil {
		return tx.fail(apperrors.New(apperrors.E5009, "temporary install directory cannot be created").WithCause(err.Error()))
	}
	tx.recordEntry.TempDir = tempDir
	_ = journal.Write(tx.journalDir, tx.recordEntry)
	defer os.RemoveAll(tempDir)

	stage, installRecord, err := extractAndPrepareStage(ctx, stagePrepareInput{
		opts:           opts,
		staged:         staged,
		tempDir:        tempDir,
		extractDir:     extractDir,
		targetDir:      dir,
		releaseChannel: releaseChannel,
		journalID:      journalID,
		now:            now,
	})
	if err != nil {
		return tx.fail(err)
	}

	publishDirPerm := os.FileMode(0o750)
	if opts.System && runtime.GOOS != "windows" {
		publishDirPerm = 0o755
	}
	if err := os.MkdirAll(filepath.Dir(dir), publishDirPerm); err != nil {
		return tx.fail(apperrors.New(apperrors.E5009, "install parent directory cannot be created").WithCause(err.Error()))
	}
	if err := platform.RenamePath(stage, dir); err != nil {
		return tx.fail(apperrors.New(apperrors.E5009, "install directory cannot be committed").WithCause(err.Error()))
	}
	if opts.System && runtime.GOOS != "windows" {
		ensureSystemPublishedPermissions(opts.DataRoot, dir)
	}
	tx.stageCommitted = true

	installRecord.CurrentPointer = currentType(opts.DataRoot, dir)
	if !opts.NoCurrent {
		pointer, switchErr := switchCurrent(opts.DataRoot, dir)
		if switchErr != nil {
			return tx.fail(switchErr)
		}
		installRecord.CurrentPointer = pointer
	}
	if err := writeInstallRecordFile(dir, opts.Release, releaseChannel, installRecord, now); err != nil {
		return tx.fail(err)
	}
	tx.recordEntry.Status = journal.StatusCommitted
	tx.recordEntry.Details["installation_id"] = installRecord.InstallationID
	if err := journal.Write(tx.journalDir, tx.recordEntry); err != nil {
		return tx.fail(err)
	}
	tx.committed = true
	return installRecord, nil
}

func validateInstallOptions(opts Options) error {
	if opts.Release.Schema != model.ReleaseSchema {
		return apperrors.New(apperrors.E7003, "release schema mismatch")
	}
	if !filepath.IsAbs(opts.DataRoot) {
		return apperrors.New(apperrors.E7001, "data root must be absolute")
	}
	if opts.ArchivePath == "" || !filepath.IsAbs(opts.ArchivePath) {
		return apperrors.New(apperrors.E7001, "archive path must be absolute")
	}
	if archive.FormatFor(opts.ArchivePath) == "" {
		return apperrors.New(apperrors.E5001, "unsupported archive format").WithDetails(map[string]any{"archive": filepath.Base(opts.ArchivePath)})
	}
	return nil
}

func buildPreviewData(opts Options, dir, releaseChannel string) model.InstallData {
	return model.InstallData{
		Schema:          model.InstallSchema,
		InstallationID:  "inst-" + shortSHA(opts.Release.AssetSHA256),
		RootDir:         dir,
		CurrentPointer:  currentType(opts.DataRoot, dir),
		Provider:        opts.Release.Provider,
		Repository:      opts.Release.Repository,
		Channel:         releaseChannel,
		ReleaseTag:      opts.Release.ReleaseTag,
		AssetSHA256:     opts.Release.AssetSHA256,
		LicenseHint:     opts.Release.LicenseHint,
		Redistributable: opts.Release.Redistributable,
		DryRun:          !opts.Apply,
	}
}

func writeInstallRecordFile(dir string, rel model.Release, channel string, data model.InstallData, now func() time.Time) error {
	return writeRecord(dir, record{
		Schema:       "onemoreffmpeg.install-record/v1",
		InstalledAt:  now().UTC().Format(time.RFC3339),
		AssetName:    rel.AssetName,
		Channel:      channel,
		Variant:      rel.Variant,
		Linkage:      rel.Linkage,
		Target:       rel.Target,
		Installation: data,
	})
}

func restorePreviousCurrentPointer(dataRoot, currentExisted, previousTarget, previousKind string) {
	switch {
	case currentExisted == "0":
		_ = restoreCurrentState(dataRoot, "", model.CurrentMissing)
	case previousTarget == "":
		_ = restoreCurrentState(dataRoot, "", previousKind)
	default:
		_ = restoreCurrent(dataRoot, previousTarget, previousKind)
	}
}

// ensureSystemPublishedPermissions sets world-readable and traversable (0o755)
// permissions on the published directory chain from dataRoot down to
// targetDir/bin and on the FFmpeg binaries inside it so non-root users can
// execute and verify system-wide installs (e.g. via /usr/local/bin/ffmpeg).
// Private operational subdirs (tmp, journal, quarantine, backups) stay 0o750.
func ensureSystemPublishedPermissions(dataRoot, targetDir string) {
	cleanRoot := filepath.Clean(dataRoot)
	cur := filepath.Clean(targetDir)
	for {
		// #nosec G302 -- system-wide install directories must be readable and traversable by non-root users
		_ = os.Chmod(cur, 0o755)
		if cur == cleanRoot {
			break
		}
		parent := filepath.Dir(cur)
		if parent == cur {
			break
		}
		cur = parent
	}
	binDir := filepath.Join(targetDir, "bin")
	// #nosec G302 -- system-wide bin directory must be readable and traversable by non-root users
	_ = os.Chmod(binDir, 0o755)
	entries, err := os.ReadDir(binDir)
	if err != nil {
		return
	}
	for _, entry := range entries {
		if entry.IsDir() {
			continue
		}
		// #nosec G302 -- system-wide FFmpeg executables must be readable and executable by non-root users
		_ = os.Chmod(filepath.Join(binDir, entry.Name()), 0o755)
	}
}
