package install

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"time"

	apperrors "github.com/FroyoCatqwq/OneMoreFFmpeg/internal/core/errors"
	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/core/model"
	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/feature/archive"
	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/feature/journal"
	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/infra/platform"
)

type stagedCompanion struct {
	name        string
	displayName string
	privatePath string
}

type stagedArchives struct {
	primaryPath string
	companions  []stagedCompanion
}

func stageAndVerifyArchives(ctx context.Context, opts Options, journalID string) (stagedArchives, func(), error) {
	tmpRoot := filepath.Join(opts.DataRoot, "tmp")
	if err := os.MkdirAll(tmpRoot, 0o750); err != nil {
		return stagedArchives{}, nil, apperrors.New(apperrors.E5009, "temporary install directory cannot be created").WithCause(err.Error())
	}

	if opts.Stage != nil {
		opts.Stage("verifying archive " + filepath.Base(opts.ArchivePath) + "...")
	}
	privateArchive := filepath.Join(tmpRoot, journalID+".archive."+archive.FormatFor(opts.ArchivePath))
	copySum, err := copyAndHashFile(ctx, opts.ArchivePath, privateArchive)
	if err != nil {
		return stagedArchives{}, nil, err
	}
	var companions []stagedCompanion
	cleanup := func() {
		_ = os.Remove(privateArchive)
		for _, c := range companions {
			_ = os.Remove(c.privatePath)
		}
	}
	if copySum != strings.ToLower(opts.Release.AssetSHA256) {
		cleanup()
		return stagedArchives{}, nil, apperrors.New(apperrors.E4002, "archive does not match the pinned sha256").WithDetails(map[string]any{
			"expected": opts.Release.AssetSHA256,
			"actual":   copySum,
		})
	}

	for _, comp := range opts.Release.CompanionAssets {
		stagedComp, ok, compErr := stageOneCompanion(ctx, opts, tmpRoot, journalID, comp)
		if compErr != nil {
			if stagedComp.privatePath != "" {
				companions = append(companions, stagedComp)
			}
			cleanup()
			return stagedArchives{}, nil, compErr
		}
		if ok {
			companions = append(companions, stagedComp)
		}
	}

	return stagedArchives{primaryPath: privateArchive, companions: companions}, cleanup, nil
}

func stageOneCompanion(ctx context.Context, opts Options, tmpRoot, journalID string, comp model.CompanionAsset) (stagedCompanion, bool, error) {
	compPath := strings.TrimSpace(opts.CompanionArchives[comp.Name])
	if compPath == "" {
		if comp.Optional {
			return stagedCompanion{}, false, nil
		}
		return stagedCompanion{}, false, apperrors.New(apperrors.E7007, "companion archive file is missing").
			WithDetails(map[string]any{"companion": comp.Name, "asset": comp.AssetName})
	}
	if !filepath.IsAbs(compPath) {
		return stagedCompanion{}, false, apperrors.New(apperrors.E7001, "companion archive path must be absolute").
			WithDetails(map[string]any{"companion": comp.Name})
	}
	compFormat := archive.FormatFor(compPath)
	if compFormat == "" {
		return stagedCompanion{}, false, apperrors.New(apperrors.E5001, "unsupported companion archive format").
			WithDetails(map[string]any{"companion": comp.Name, "archive": filepath.Base(compPath)})
	}
	if compStat, statErr := os.Stat(compPath); statErr != nil || compStat.IsDir() {
		return stagedCompanion{}, false, apperrors.New(apperrors.E7007, "companion archive file does not exist").
			WithDetails(map[string]any{"companion": comp.Name, "path": compPath})
	}
	if opts.Stage != nil {
		opts.Stage("verifying companion archive " + filepath.Base(compPath) + "...")
	}
	privComp := filepath.Join(tmpRoot, journalID+".companion."+safeComponent(comp.Name)+"."+compFormat)
	compSum, err := copyAndHashFile(ctx, compPath, privComp)
	if err != nil {
		return stagedCompanion{}, false, err
	}
	staged := stagedCompanion{name: comp.Name, displayName: filepath.Base(compPath), privatePath: privComp}
	if compSum != strings.ToLower(strings.TrimSpace(comp.AssetSHA256)) {
		return staged, false, apperrors.New(apperrors.E4002, "companion archive does not match the pinned sha256").
			WithDetails(map[string]any{"companion": comp.Name, "expected": comp.AssetSHA256, "actual": compSum})
	}
	return staged, true, nil
}

type installTransaction struct {
	opts           Options
	targetDir      string
	journalDir     string
	recordEntry    journal.Record
	previousKind   string
	previousTarget string
	quarantine     string
	restoreTarget  string
	committed      bool
	stageCommitted bool
	restored       bool
}

func beginInstallTransaction(opts Options, targetDir, journalID string) (*installTransaction, error) {
	journalDir := filepath.Join(opts.DataRoot, "journal")
	recordEntry := journal.Record{
		ID:     journalID,
		Action: "install",
		Status: journal.StatusPending,
		Target: targetDir,
		Details: map[string]string{
			"provider":     opts.Release.Provider,
			"release_tag":  opts.Release.ReleaseTag,
			"asset_sha256": opts.Release.AssetSHA256,
		},
	}
	if err := journal.Write(journalDir, recordEntry); err != nil {
		return nil, err
	}

	previousKind, previousTarget := InspectCurrent(opts.DataRoot)
	recordEntry.Details["current_kind"] = previousKind
	recordEntry.Details["current_target"] = previousTarget
	if previousKind == model.CurrentMissing {
		recordEntry.Details["current_existed"] = "0"
	} else {
		recordEntry.Details["current_existed"] = "1"
	}
	if opts.NoCurrent {
		recordEntry.Details["no_current"] = "1"
	}

	tx := &installTransaction{
		opts:           opts,
		targetDir:      targetDir,
		journalDir:     journalDir,
		recordEntry:    recordEntry,
		previousKind:   previousKind,
		previousTarget: previousTarget,
		restoreTarget:  targetDir,
	}

	quarantine, quarantineOriginal, quarantineErr := quarantineExistingInstalls(opts.DataRoot, targetDir, journalID, opts.Force)
	if quarantineErr != nil {
		_, err := tx.fail(quarantineErr)
		return nil, err
	}
	if quarantine != "" {
		tx.quarantine = quarantine
		tx.recordEntry.Previous = quarantine
		tx.recordEntry.Details["quarantine"] = quarantine
		tx.recordEntry.Details["quarantine_original"] = quarantineOriginal
		if quarantineOriginal != "" {
			tx.restoreTarget = quarantineOriginal
		}
	}
	if err := journal.Write(journalDir, tx.recordEntry); err != nil {
		if quarantine != "" && quarantineOriginal != "" {
			if _, statErr := os.Stat(quarantineOriginal); errors.Is(statErr, os.ErrNotExist) {
				if _, qErr := os.Stat(quarantine); qErr == nil {
					_ = os.MkdirAll(filepath.Dir(quarantineOriginal), 0o750)
					_ = platform.RenamePath(quarantine, quarantineOriginal)
				}
			}
		}
		_, failErr := tx.fail(err)
		return nil, failErr
	}
	return tx, nil
}

func (tx *installTransaction) restoreOnFailure() {
	if tx.committed || tx.restored {
		return
	}
	tx.restored = true
	if tx.stageCommitted {
		_ = os.RemoveAll(tx.targetDir)
	}
	if tx.quarantine != "" {
		if _, err := os.Stat(tx.restoreTarget); errors.Is(err, os.ErrNotExist) {
			if _, qErr := os.Stat(tx.quarantine); qErr == nil {
				_ = os.MkdirAll(filepath.Dir(tx.restoreTarget), 0o750)
				_ = platform.RenamePath(tx.quarantine, tx.restoreTarget)
			}
		}
	}
	if !tx.opts.NoCurrent {
		restorePreviousCurrentPointer(tx.opts.DataRoot, tx.recordEntry.Details["current_existed"], tx.previousTarget, tx.previousKind)
	}
}

func (tx *installTransaction) fail(cause error) (model.InstallData, error) {
	tx.restoreOnFailure()
	tx.recordEntry.Status = journal.StatusFailed
	tx.recordEntry.Details["error"] = cause.Error()
	_ = journal.Write(tx.journalDir, tx.recordEntry)
	return model.InstallData{}, cause
}

type stagePrepareInput struct {
	opts           Options
	staged         stagedArchives
	tempDir        string
	extractDir     string
	targetDir      string
	releaseChannel string
	journalID      string
	now            func() time.Time
}

func extractAndPrepareStage(ctx context.Context, in stagePrepareInput) (string, model.InstallData, error) {
	opts, staged, tempDir, extractDir := in.opts, in.staged, in.tempDir, in.extractDir
	targetDir, releaseChannel, journalID, now := in.targetDir, in.releaseChannel, in.journalID, in.now
	if err := extractArchiveWithProgress(ctx, staged.primaryPath, filepath.Base(opts.ArchivePath), extractDir, opts.Progress); err != nil {
		return "", model.InstallData{}, err
	}
	searchRoots := make([]string, 0, 1+len(staged.companions))
	for _, comp := range staged.companions {
		compExtract := filepath.Join(tempDir, "companion-"+safeComponent(comp.name))
		if err := os.MkdirAll(compExtract, 0o750); err != nil {
			return "", model.InstallData{}, apperrors.New(apperrors.E5009, "companion extract directory cannot be created").WithCause(err.Error())
		}
		if err := extractArchiveWithProgress(ctx, comp.privatePath, comp.displayName, compExtract, opts.Progress); err != nil {
			return "", model.InstallData{}, err
		}
		searchRoots = append(searchRoots, compExtract)
	}
	binDir, err := findBinDir(extractDir)
	if err != nil {
		return "", model.InstallData{}, err
	}
	searchRoots = append([]string{binDir}, searchRoots...)

	stage := filepath.Join(tempDir, "stage")
	if err := os.MkdirAll(filepath.Join(stage, "bin"), 0o750); err != nil {
		return "", model.InstallData{}, apperrors.New(apperrors.E5009, "staging directory cannot be created").WithCause(err.Error())
	}
	stagedBins := make(map[string]string, 3)
	for _, name := range []string{"ffmpeg", "ffprobe", "ffplay"} {
		source := findBinaryInRoots(searchRoots, name)
		if source == "" {
			if name == "ffplay" {
				continue
			}
			return "", model.InstallData{}, apperrors.New(apperrors.E5008, "archive does not contain the required binaries").WithDetails(map[string]any{"missing": name})
		}
		destination := filepath.Join(stage, "bin", filepath.Base(source))
		if err := moveOrCopyBinary(source, destination); err != nil {
			return "", model.InstallData{}, err
		}
		stagedBins[name] = destination
	}
	binaries, err := hashStagedBinaries(ctx, stagedBins)
	if err != nil {
		return "", model.InstallData{}, err
	}

	copyDocs(extractDir, stage)
	installRecord := model.InstallData{
		Schema:          model.InstallSchema,
		InstallationID:  installationIDFor(binaries),
		RootDir:         targetDir,
		CurrentPointer:  model.CurrentMissing,
		Provider:        opts.Release.Provider,
		Repository:      opts.Release.Repository,
		Channel:         releaseChannel,
		ReleaseTag:      opts.Release.ReleaseTag,
		AssetSHA256:     opts.Release.AssetSHA256,
		Binaries:        binaries,
		LicenseHint:     opts.Release.LicenseHint,
		Redistributable: opts.Release.Redistributable,
		JournalID:       journalID,
	}
	if opts.EmitLock {
		installRecord.LockPath = filepath.Join(targetDir, "ffmpeg-trio.lock")
	}
	if opts.Stage != nil {
		opts.Stage("validating ffmpeg binaries...")
	}
	if err := validateBinaries(ctx, opts.Runner, stage); err != nil {
		return "", model.InstallData{}, err
	}
	if err := writeInstallRecordFile(stage, opts.Release, releaseChannel, installRecord, now); err != nil {
		return "", model.InstallData{}, err
	}
	if opts.EmitLock {
		if err := writeLock(stage, installRecord); err != nil {
			return "", model.InstallData{}, err
		}
	}
	return stage, installRecord, nil
}
