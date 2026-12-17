// Package install extracts a downloaded FFmpeg archive into a versioned
// directory, records a manifest and switches the `current` pointer.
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
	if opts.Release.Schema != model.ReleaseSchema {
		return model.InstallData{}, apperrors.New(apperrors.E7003, "release schema mismatch")
	}
	if !filepath.IsAbs(opts.DataRoot) {
		return model.InstallData{}, apperrors.New(apperrors.E7001, "data root must be absolute")
	}
	if opts.ArchivePath == "" || !filepath.IsAbs(opts.ArchivePath) {
		return model.InstallData{}, apperrors.New(apperrors.E7001, "archive path must be absolute")
	}
	if archive.FormatFor(opts.ArchivePath) == "" {
		return model.InstallData{}, apperrors.New(apperrors.E5001, "unsupported archive format").WithDetails(map[string]any{"archive": filepath.Base(opts.ArchivePath)})
	}
	now := time.Now
	if opts.Now != nil {
		now = opts.Now
	}

	releaseChannel := normalizeReleaseChannel(opts.Release.Channel)
	targetDir := targetDir(opts.DataRoot, opts.Release)
	preview := model.InstallData{
		Schema:          model.InstallSchema,
		InstallationID:  "inst-" + shortSHA(opts.Release.AssetSHA256),
		RootDir:         targetDir,
		CurrentPointer:  currentType(opts.DataRoot, targetDir),
		Provider:        opts.Release.Provider,
		Repository:      opts.Release.Repository,
		Channel:         releaseChannel,
		ReleaseTag:      opts.Release.ReleaseTag,
		AssetSHA256:     opts.Release.AssetSHA256,
		LicenseHint:     opts.Release.LicenseHint,
		Redistributable: opts.Release.Redistributable,
		DryRun:          !opts.Apply,
	}

	if existing, ok := readRecord(targetDir); ok {
		if !strings.EqualFold(existing.Installation.AssetSHA256, opts.Release.AssetSHA256) && !opts.Force {
			return model.InstallData{}, apperrors.New(apperrors.E5003, "install directory already exists with another asset").WithDetails(map[string]any{"dir": targetDir})
		}
		if strings.EqualFold(existing.Installation.AssetSHA256, opts.Release.AssetSHA256) && !opts.Force {
			data := existing.Installation
			if strings.TrimSpace(data.Channel) == "" {
				data.Channel = releaseChannel
			}
			data.DryRun = !opts.Apply
			data.JournalID = ""
			data.AlreadyInstalled = true
			data.CurrentPointer = currentType(opts.DataRoot, targetDir)
			if opts.Apply {
				if _, err := os.Stat(opts.ArchivePath); err != nil {
					return model.InstallData{}, apperrors.New(apperrors.E7007, "archive file does not exist").WithDetails(map[string]any{"path": opts.ArchivePath})
				}
				archiveSum, err := checksumFile(ctx, opts.ArchivePath)
				if err != nil {
					return model.InstallData{}, err
				}
				if archiveSum != strings.ToLower(opts.Release.AssetSHA256) {
					return model.InstallData{}, apperrors.New(apperrors.E4002, "archive does not match the pinned sha256")
				}
				if err := validateBinaries(ctx, opts.Runner, targetDir); err != nil {
					return model.InstallData{}, err
				}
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
						switch {
						case currentExisted == "0":
							_ = restoreCurrentState(opts.DataRoot, "", model.CurrentMissing)
						case previousTarget == "":
							_ = restoreCurrentState(opts.DataRoot, "", previousKind)
						default:
							_ = restoreCurrent(opts.DataRoot, previousTarget, previousKind)
						}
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
				// Reusing an existing install must still honour --emit-lock: an
				// earlier install may have been created without it, yet the user
				// now explicitly asks for a trio lock file.
				if opts.EmitLock && data.LockPath == "" {
					data.LockPath = filepath.Join(targetDir, "ffmpeg-trio.lock")
					if err := writeLock(targetDir, data); err != nil {
						return failReuse(err)
					}
				}
				data.JournalID = journalID
				if err := writeRecord(targetDir, record{Schema: "onemoreffmpeg.install-record/v1", InstalledAt: now().UTC().Format(time.RFC3339), AssetName: opts.Release.AssetName, Channel: data.Channel, Variant: opts.Release.Variant, Linkage: opts.Release.Linkage, Target: opts.Release.Target, Installation: data}); err != nil {
					return failReuse(err)
				}
				recordEntry.Status = journal.StatusCommitted
				if err := journal.Write(journalDir, recordEntry); err != nil {
					return failReuse(err)
				}
			}
			return data, nil
		}
	}
	if _, err := os.Stat(targetDir); err == nil && !opts.Force {
		return model.InstallData{}, apperrors.New(apperrors.E5003, "install directory already exists").WithDetails(map[string]any{"dir": targetDir})
	}

	if !opts.Apply {
		return preview, nil
	}

	stat, err := os.Stat(opts.ArchivePath)
	if err != nil || stat.IsDir() {
		return model.InstallData{}, apperrors.New(apperrors.E7007, "archive file does not exist").WithDetails(map[string]any{"path": opts.ArchivePath})
	}
	journalID := journal.NewID()
	tmpRoot := filepath.Join(opts.DataRoot, "tmp")
	if err := os.MkdirAll(tmpRoot, 0o755); err != nil {
		return model.InstallData{}, apperrors.New(apperrors.E5009, "temporary install directory cannot be created").WithCause(err.Error())
	}
	// Copy into a private, journalID-scoped archive file while computing its
	// SHA-256 in a single pass BEFORE touching quarantine or journal state.
	// This prevents TOCTOU swaps against the shared download cache while
	// avoiding redundant double-reads of large .tar.xz/.zip archives.
	if opts.Stage != nil {
		opts.Stage("verifying archive " + filepath.Base(opts.ArchivePath) + "...")
	}
	privateArchive := filepath.Join(tmpRoot, journalID+".archive."+archive.FormatFor(opts.ArchivePath))
	copySum, err := copyAndHashFile(ctx, opts.ArchivePath, privateArchive)
	if err != nil {
		return model.InstallData{}, err
	}
	defer os.Remove(privateArchive)
	if copySum != strings.ToLower(opts.Release.AssetSHA256) {
		return model.InstallData{}, apperrors.New(apperrors.E4002, "archive does not match the pinned sha256").WithDetails(map[string]any{
			"expected": opts.Release.AssetSHA256,
			"actual":   copySum,
		})
	}
	type stagedCompanion struct {
		name        string
		displayName string
		privatePath string
	}
	var privateCompanions []stagedCompanion
	defer func() {
		for _, c := range privateCompanions {
			_ = os.Remove(c.privatePath)
		}
	}()
	for _, comp := range opts.Release.CompanionAssets {
		compPath := strings.TrimSpace(opts.CompanionArchives[comp.Name])
		if compPath == "" {
			if comp.Optional {
				continue
			}
			return model.InstallData{}, apperrors.New(apperrors.E7007, "companion archive file is missing").
				WithDetails(map[string]any{"companion": comp.Name, "asset": comp.AssetName})
		}
		if !filepath.IsAbs(compPath) {
			return model.InstallData{}, apperrors.New(apperrors.E7001, "companion archive path must be absolute").
				WithDetails(map[string]any{"companion": comp.Name})
		}
		compFormat := archive.FormatFor(compPath)
		if compFormat == "" {
			return model.InstallData{}, apperrors.New(apperrors.E5001, "unsupported companion archive format").
				WithDetails(map[string]any{"companion": comp.Name, "archive": filepath.Base(compPath)})
		}
		if compStat, statErr := os.Stat(compPath); statErr != nil || compStat.IsDir() {
			return model.InstallData{}, apperrors.New(apperrors.E7007, "companion archive file does not exist").
				WithDetails(map[string]any{"companion": comp.Name, "path": compPath})
		}
		if opts.Stage != nil {
			opts.Stage("verifying companion archive " + filepath.Base(compPath) + "...")
		}
		privComp := filepath.Join(tmpRoot, journalID+".companion."+safeComponent(comp.Name)+"."+compFormat)
		compSum, err := copyAndHashFile(ctx, compPath, privComp)
		if err != nil {
			return model.InstallData{}, err
		}
		privateCompanions = append(privateCompanions, stagedCompanion{
			name:        comp.Name,
			displayName: filepath.Base(compPath),
			privatePath: privComp,
		})
		if compSum != strings.ToLower(strings.TrimSpace(comp.AssetSHA256)) {
			return model.InstallData{}, apperrors.New(apperrors.E4002, "companion archive does not match the pinned sha256").
				WithDetails(map[string]any{"companion": comp.Name, "expected": comp.AssetSHA256, "actual": compSum})
		}
	}
	journalDir := filepath.Join(opts.DataRoot, "journal")
	recordEntry := journal.Record{ID: journalID, Action: "install", Status: journal.StatusPending, Target: targetDir,
		Details: map[string]string{"provider": opts.Release.Provider, "release_tag": opts.Release.ReleaseTag, "asset_sha256": opts.Release.AssetSHA256}}
	if err := journal.Write(journalDir, recordEntry); err != nil {
		return model.InstallData{}, err
	}
	committed := false
	stageCommitted := false
	restored := false
	var restoreOnFailure func()
	fail := func(cause error) (model.InstallData, error) {
		if restoreOnFailure != nil {
			restoreOnFailure()
		}
		recordEntry.Status = journal.StatusFailed
		recordEntry.Details["error"] = cause.Error()
		_ = journal.Write(journalDir, recordEntry)
		return model.InstallData{}, cause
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
	quarantine, quarantineOriginal, quarantineErr := quarantineExistingInstalls(opts.DataRoot, targetDir, journalID, opts.Force)
	if quarantineErr != nil {
		return fail(quarantineErr)
	}
	restoreTarget := targetDir
	if quarantine != "" {
		recordEntry.Previous = quarantine
		recordEntry.Details["quarantine"] = quarantine
		recordEntry.Details["quarantine_original"] = quarantineOriginal
		if quarantineOriginal != "" {
			restoreTarget = quarantineOriginal
		}
	}
	if err := journal.Write(journalDir, recordEntry); err != nil {
		// v0.6.x: the quarantine has already moved the previous install away,
		// but the closure that puts it back is only assigned below. Without this
		// the old version sat in quarantine/ forever and `current` kept pointing
		// at a directory that no longer exists.
		if quarantine != "" && quarantineOriginal != "" {
			if _, statErr := os.Stat(quarantineOriginal); errors.Is(statErr, os.ErrNotExist) {
				if _, qErr := os.Stat(quarantine); qErr == nil {
					_ = os.MkdirAll(filepath.Dir(quarantineOriginal), 0o755)
					_ = platform.RenamePath(quarantine, quarantineOriginal)
				}
			}
		}
		return fail(err)
	}
	restoreOnFailure = func() {
		// v0.6.x: fail() calls this, and the deferred call below runs it again.
		// The second pass used to RemoveAll(targetDir) *after* the first pass had
		// moved the quarantined previous install back there -- deleting the very
		// copy it had just restored, with a journal that still pointed at the
		// (now empty) quarantine. Both halves must run at most once.
		if committed || restored {
			return
		}
		restored = true
		if stageCommitted {
			_ = os.RemoveAll(targetDir)
		}
		if quarantine != "" {
			if _, err := os.Stat(restoreTarget); errors.Is(err, os.ErrNotExist) {
				if _, qErr := os.Stat(quarantine); qErr == nil {
					_ = os.MkdirAll(filepath.Dir(restoreTarget), 0o755)
					_ = platform.RenamePath(quarantine, restoreTarget)
				}
			}
		}
		if !opts.NoCurrent {
			switch {
			case recordEntry.Details["current_existed"] == "0":
				_ = restoreCurrentState(opts.DataRoot, "", model.CurrentMissing)
			case previousTarget == "":
				// The pointer existed but had no target (empty pointer file or
				// dangling link). Restore that degraded state instead of leaving
				// a link that points into a directory we just removed.
				_ = restoreCurrentState(opts.DataRoot, "", previousKind)
			default:
				_ = restoreCurrent(opts.DataRoot, previousTarget, previousKind)
			}
		}
	}
	defer func() { restoreOnFailure() }()

	tempDir := filepath.Join(opts.DataRoot, "tmp", journalID)
	extractDir := filepath.Join(tempDir, "extract")
	if err := os.MkdirAll(extractDir, 0o755); err != nil {
		return fail(apperrors.New(apperrors.E5009, "temporary install directory cannot be created").WithCause(err.Error()))
	}
	recordEntry.TempDir = tempDir
	_ = journal.Write(journalDir, recordEntry)
	defer os.RemoveAll(tempDir)

	if err := extractArchiveWithProgress(ctx, privateArchive, filepath.Base(opts.ArchivePath), extractDir, opts.Progress); err != nil {
		return fail(err)
	}
	searchRoots := make([]string, 0, 1+len(privateCompanions))
	for _, comp := range privateCompanions {
		compExtract := filepath.Join(tempDir, "companion-"+safeComponent(comp.name))
		if err := os.MkdirAll(compExtract, 0o755); err != nil {
			return fail(apperrors.New(apperrors.E5009, "companion extract directory cannot be created").WithCause(err.Error()))
		}
		if err := extractArchiveWithProgress(ctx, comp.privatePath, comp.displayName, compExtract, opts.Progress); err != nil {
			return fail(err)
		}
		searchRoots = append(searchRoots, compExtract)
	}
	binDir, err := findBinDir(extractDir)
	if err != nil {
		return fail(err)
	}
	searchRoots = append([]string{binDir}, searchRoots...)

	stage := filepath.Join(tempDir, "stage")
	if err := os.MkdirAll(filepath.Join(stage, "bin"), 0o755); err != nil {
		return fail(apperrors.New(apperrors.E5009, "staging directory cannot be created").WithCause(err.Error()))
	}
	stagedBins := make(map[string]string, 3)
	for _, name := range []string{"ffmpeg", "ffprobe", "ffplay"} {
		source := findBinaryInRoots(searchRoots, name)
		if source == "" {
			if name == "ffplay" {
				continue
			}
			return fail(apperrors.New(apperrors.E5008, "archive does not contain the required binaries").WithDetails(map[string]any{"missing": name}))
		}
		destination := filepath.Join(stage, "bin", filepath.Base(source))
		if err := moveOrCopyBinary(source, destination); err != nil {
			return fail(err)
		}
		stagedBins[name] = destination
	}
	binaries, err := hashStagedBinaries(ctx, stagedBins)
	if err != nil {
		return fail(err)
	}

	copyDocs(extractDir, stage)
	installationID := installationIDFor(binaries)
	installRecord := model.InstallData{
		Schema:          model.InstallSchema,
		InstallationID:  installationID,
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
		return fail(err)
	}
	if err := writeRecord(stage, record{Schema: "onemoreffmpeg.install-record/v1", InstalledAt: now().UTC().Format(time.RFC3339), AssetName: opts.Release.AssetName, Channel: releaseChannel, Variant: opts.Release.Variant, Linkage: opts.Release.Linkage, Target: opts.Release.Target, Installation: installRecord}); err != nil {
		return fail(err)
	}
	if opts.EmitLock {
		if err := writeLock(stage, installRecord); err != nil {
			return fail(err)
		}
	}

	if err := os.MkdirAll(filepath.Dir(targetDir), 0o755); err != nil {
		return fail(apperrors.New(apperrors.E5009, "install parent directory cannot be created").WithCause(err.Error()))
	}
	if err := platform.RenamePath(stage, targetDir); err != nil {
		return fail(apperrors.New(apperrors.E5009, "install directory cannot be committed").WithCause(err.Error()))
	}
	stageCommitted = true

	installRecord.CurrentPointer = currentType(opts.DataRoot, targetDir)
	if !opts.NoCurrent {
		pointer, switchErr := switchCurrent(opts.DataRoot, targetDir)
		if switchErr != nil {
			return fail(switchErr)
		}
		installRecord.CurrentPointer = pointer
	}
	// Refresh the record with the final pointer type.
	if err := writeRecord(targetDir, record{Schema: "onemoreffmpeg.install-record/v1", InstalledAt: now().UTC().Format(time.RFC3339), AssetName: opts.Release.AssetName, Channel: releaseChannel, Variant: opts.Release.Variant, Linkage: opts.Release.Linkage, Target: opts.Release.Target, Installation: installRecord}); err != nil {
		return fail(err)
	}
	// Keep the quarantine so `journal rollback` can restore the previous install.
	recordEntry.Status = journal.StatusCommitted
	recordEntry.Details["installation_id"] = installRecord.InstallationID
	if err := journal.Write(journalDir, recordEntry); err != nil {
		return fail(err)
	}
	committed = true
	return installRecord, nil
}
