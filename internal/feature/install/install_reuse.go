package install

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"time"

	apperrors "github.com/FroyoCatqwq/OneMoreFFmpeg/internal/core/errors"
	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/core/model"
	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/feature/journal"
)

func tryReuseExistingInstall(
	ctx context.Context,
	opts Options,
	targetDir, releaseChannel string,
	now func() time.Time,
) (model.InstallData, bool, error) {
	existing, ok := readRecord(targetDir)
	if !ok {
		return model.InstallData{}, false, nil
	}
	if !strings.EqualFold(existing.Installation.AssetSHA256, opts.Release.AssetSHA256) && !opts.Force {
		return model.InstallData{}, true, apperrors.New(apperrors.E5003, "install directory already exists with another asset").WithDetails(map[string]any{"dir": targetDir})
	}
	if !strings.EqualFold(existing.Installation.AssetSHA256, opts.Release.AssetSHA256) || opts.Force {
		return model.InstallData{}, false, nil
	}

	data := existing.Installation
	if strings.TrimSpace(data.Channel) == "" {
		data.Channel = releaseChannel
	}
	data.DryRun = !opts.Apply
	data.JournalID = ""
	data.AlreadyInstalled = true
	data.CurrentPointer = currentType(opts.DataRoot, targetDir)
	if !opts.Apply {
		return data, true, nil
	}

	if err := verifyArchiveForReuse(ctx, opts, targetDir); err != nil {
		return model.InstallData{}, true, err
	}

	reused, err := commitReuseTransaction(opts, targetDir, data, now)
	return reused, true, err
}

func verifyArchiveForReuse(ctx context.Context, opts Options, targetDir string) error {
	if _, err := os.Stat(opts.ArchivePath); err != nil {
		return apperrors.New(apperrors.E7007, "archive file does not exist").WithDetails(map[string]any{"path": opts.ArchivePath})
	}
	archiveSum, err := checksumFile(ctx, opts.ArchivePath)
	if err != nil {
		return err
	}
	if archiveSum != strings.ToLower(opts.Release.AssetSHA256) {
		return apperrors.New(apperrors.E4002, "archive does not match the pinned sha256")
	}
	return validateBinaries(ctx, opts.Runner, targetDir)
}

func commitReuseTransaction(opts Options, targetDir string, data model.InstallData, now func() time.Time) (model.InstallData, error) {
	previousKind, previousTarget := InspectCurrent(opts.DataRoot)
	journalID := journal.NewID()
	journalDir := filepath.Join(opts.DataRoot, "journal")
	currentExisted := "1"
	if previousKind == model.CurrentMissing {
		currentExisted = "0"
	}
	recordEntry := journal.Record{
		ID:     journalID,
		Action: "install",
		Status: journal.StatusPending,
		Target: targetDir,
		Details: map[string]string{
			"provider":        opts.Release.Provider,
			"release_tag":     opts.Release.ReleaseTag,
			"asset_sha256":    opts.Release.AssetSHA256,
			"reused":          "1",
			"current_kind":    previousKind,
			"current_target":  previousTarget,
			"current_existed": currentExisted,
		},
	}
	if opts.NoCurrent {
		recordEntry.Details["no_current"] = "1"
	}
	if err := journal.Write(journalDir, recordEntry); err != nil {
		return model.InstallData{}, err
	}

	switched := false
	failReuse := func(cause error) (model.InstallData, error) {
		if switched {
			restorePreviousCurrentPointer(opts.DataRoot, currentExisted, previousTarget, previousKind)
		}
		recordEntry.Status = journal.StatusFailed
		recordEntry.Details["error"] = cause.Error()
		_ = journal.Write(journalDir, recordEntry)
		return model.InstallData{}, cause
	}

	if !opts.NoCurrent {
		pointer, switchErr := switchCurrent(opts.DataRoot, targetDir)
		if switchErr != nil {
			return failReuse(switchErr)
		}
		switched = true
		data.CurrentPointer = pointer
	}
	// Reusing an existing install must still honour --emit-lock.
	if opts.EmitLock && data.LockPath == "" {
		data.LockPath = filepath.Join(targetDir, "ffmpeg-trio.lock")
		if err := writeLock(targetDir, data); err != nil {
			return failReuse(err)
		}
	}
	data.JournalID = journalID
	if err := writeInstallRecordFile(targetDir, opts.Release, data.Channel, data, now); err != nil {
		return failReuse(err)
	}
	recordEntry.Status = journal.StatusCommitted
	if err := journal.Write(journalDir, recordEntry); err != nil {
		return failReuse(err)
	}
	return data, nil
}
