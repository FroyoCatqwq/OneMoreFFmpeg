package install

import (
	"context"
	"os"
	"path/filepath"
	"runtime"
	"testing"

	apperrors "github.com/FroyoCatqwq/OneMoreFFmpeg/internal/core/errors"
	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/feature/journal"
	"github.com/stretchr/testify/require"
)

func TestValidateSystemOverwriteGates(t *testing.T) {
	targetDir := t.TempDir()

	// Missing --system / --authorize-system must fail with E7005.
	_, err := ValidateSystemOverwriteGates(SystemOverwriteOptions{
		TargetDir:  targetDir,
		System:     true,
		Apply:      true,
		IsElevated: func() bool { return true },
	})
	require.Error(t, err)
	require.Equal(t, apperrors.E7005, apperrors.From(err).Code)

	// Non-elevated --apply must fail with E6003 even when both flags are set.
	_, err = ValidateSystemOverwriteGates(SystemOverwriteOptions{
		TargetDir:       targetDir,
		System:          true,
		AuthorizeSystem: true,
		Apply:           true,
		IsElevated:      func() bool { return false },
	})
	require.Error(t, err)
	require.Equal(t, apperrors.E6003, apperrors.From(err).Code)

	// Protected OS/package-manager directory requires --force.
	protected := "/usr/bin"
	if runtime.GOOS == "windows" {
		protected = `C:\Windows\System32`
	}
	_, err = ValidateSystemOverwriteGates(SystemOverwriteOptions{
		TargetDir:       protected,
		System:          true,
		AuthorizeSystem: true,
		Force:           false,
		Apply:           true,
		IsElevated:      func() bool { return true },
	})
	require.Error(t, err)
	require.Equal(t, apperrors.E6003, apperrors.From(err).Code)

	// With --force + elevation, protected dir passes validation.
	got, err := ValidateSystemOverwriteGates(SystemOverwriteOptions{
		TargetDir:       protected,
		System:          true,
		AuthorizeSystem: true,
		Force:           true,
		Apply:           true,
		IsElevated:      func() bool { return true },
	})
	require.NoError(t, err)
	require.Equal(t, filepath.Clean(protected), got)
}

func TestOverwriteSystemFFmpegTrioBacksUpAndReplaces(t *testing.T) {
	dataRoot := t.TempDir()
	srcDir := t.TempDir()
	sysDir := t.TempDir()

	for _, name := range systemTrioNames {
		exe := executableName(name)
		require.NoError(t, os.WriteFile(filepath.Join(srcDir, exe), []byte("NEW-"+name), 0o755))
		require.NoError(t, os.WriteFile(filepath.Join(sysDir, exe), []byte("OLD-"+name), 0o755))
	}

	// Dry-run does not modify disk.
	preview, err := OverwriteSystemFFmpegTrio(context.Background(), SystemOverwriteOptions{
		DataRoot:        dataRoot,
		SourceBinDir:    srcDir,
		TargetDir:       sysDir,
		System:          true,
		AuthorizeSystem: true,
		Apply:           false,
		IsElevated:      func() bool { return false },
	})
	require.NoError(t, err)
	require.True(t, preview.DryRun)
	raw, err := os.ReadFile(filepath.Join(sysDir, executableName("ffmpeg")))
	require.NoError(t, err)
	require.Equal(t, "OLD-ffmpeg", string(raw))

	// Elevated apply backs up old binaries and atomically replaces all three.
	res, err := OverwriteSystemFFmpegTrio(context.Background(), SystemOverwriteOptions{
		DataRoot:        dataRoot,
		SourceBinDir:    srcDir,
		TargetDir:       sysDir,
		System:          true,
		AuthorizeSystem: true,
		Apply:           true,
		IsElevated:      func() bool { return true },
	})
	require.NoError(t, err)
	require.False(t, res.DryRun)
	require.Len(t, res.Replaced, 3)
	require.Len(t, res.BackedUp, 3)
	require.NotEmpty(t, res.JournalID)
	require.DirExists(t, res.BackupDir)

	// Verify transaction journal is written to canonical <dataRoot>/journal (singular)
	// so `journal list` and `doctor` observe it.
	rec, jerr := journal.Read(filepath.Join(dataRoot, "journal"), res.JournalID)
	require.NoError(t, jerr)
	require.Equal(t, "system_overwrite", rec.Action)
	require.Equal(t, journal.StatusCommitted, rec.Status)
	_, pluralErr := os.Stat(filepath.Join(dataRoot, "journals"))
	require.True(t, os.IsNotExist(pluralErr), "must not create stray plural journals/ directory")

	for _, name := range systemTrioNames {
		exe := executableName(name)
		gotNew, rerr := os.ReadFile(filepath.Join(sysDir, exe))
		require.NoError(t, rerr)
		require.Equal(t, "NEW-"+name, string(gotNew))

		gotBak, berr := os.ReadFile(filepath.Join(res.BackupDir, exe))
		require.NoError(t, berr)
		require.Equal(t, "OLD-"+name, string(gotBak))
	}
}

func TestOverwriteSystemFFmpegTrioDryRunWithoutExtractedSource(t *testing.T) {
	dataRoot := t.TempDir()
	sysDir := t.TempDir()
	missingSrcDir := filepath.Join(dataRoot, "apps", "official", "latest", "not-extracted-yet", "bin")

	preview, err := OverwriteSystemFFmpegTrio(context.Background(), SystemOverwriteOptions{
		DataRoot:        dataRoot,
		SourceBinDir:    missingSrcDir,
		TargetDir:       sysDir,
		System:          true,
		AuthorizeSystem: true,
		Apply:           false,
		IsElevated:      func() bool { return false },
	})
	require.NoError(t, err)
	require.True(t, preview.DryRun)
	require.Equal(t, filepath.Clean(sysDir), preview.TargetDir)
	require.Equal(t, []string{
		executableName("ffmpeg"),
		executableName("ffprobe"),
		executableName("ffplay"),
	}, preview.Replaced)

	_, err = OverwriteSystemFFmpegTrio(context.Background(), SystemOverwriteOptions{
		DataRoot:        dataRoot,
		SourceBinDir:    missingSrcDir,
		TargetDir:       sysDir,
		System:          true,
		AuthorizeSystem: true,
		Apply:           true,
		IsElevated:      func() bool { return true },
	})
	require.Error(t, err)
	require.Equal(t, apperrors.E5009, apperrors.From(err).Code)
}

func TestOverwriteSystemFFmpegTrioCanceledContextAndRollbackCleansNewFiles(t *testing.T) {
	dataRoot := t.TempDir()
	srcDir := t.TempDir()
	sysDir := t.TempDir()

	// 1. Canceled context returns OMF-E9004 (not E7006).
	canceledCtx, cancel := context.WithCancel(context.Background())
	cancel()
	_, err := OverwriteSystemFFmpegTrio(canceledCtx, SystemOverwriteOptions{
		DataRoot:        dataRoot,
		SourceBinDir:    srcDir,
		TargetDir:       sysDir,
		System:          true,
		AuthorizeSystem: true,
		Apply:           true,
		IsElevated:      func() bool { return true },
	})
	require.Error(t, err)
	require.Equal(t, apperrors.E9004, apperrors.From(err).Code)

	// 2. Partial overwrite rollback removes newly created files that did not exist before.
	// Source has ffmpeg and ffprobe; target has NO ffmpeg, and has a directory named ffprobe
	// (causing copyBinaryAtomically to fail on ffprobe after ffmpeg was newly created).
	require.NoError(t, os.WriteFile(filepath.Join(srcDir, executableName("ffmpeg")), []byte("NEW-ffmpeg"), 0o755))
	require.NoError(t, os.WriteFile(filepath.Join(srcDir, executableName("ffprobe")), []byte("NEW-ffprobe"), 0o755))
	require.NoError(t, os.Mkdir(filepath.Join(sysDir, executableName("ffprobe")), 0o755))
	require.NoError(t, os.WriteFile(filepath.Join(sysDir, executableName("ffprobe"), "blocker"), []byte("x"), 0o600))

	_, err = OverwriteSystemFFmpegTrio(context.Background(), SystemOverwriteOptions{
		DataRoot:        dataRoot,
		SourceBinDir:    srcDir,
		TargetDir:       sysDir,
		System:          true,
		AuthorizeSystem: true,
		Apply:           true,
		IsElevated:      func() bool { return true },
	})
	require.Error(t, err)
	_, statErr := os.Stat(filepath.Join(sysDir, executableName("ffmpeg")))
	require.True(t, os.IsNotExist(statErr), "newly created ffmpeg must be removed on rollback")

	records, lerr := journal.List(filepath.Join(dataRoot, "journal"))
	require.NoError(t, lerr)
	require.Len(t, records, 1)
	require.Equal(t, journal.StatusRolledBack, records[0].Status)
}
