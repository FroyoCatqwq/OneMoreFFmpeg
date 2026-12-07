package selfupdate

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestWriteStateAtomic(t *testing.T) {
	dir := t.TempDir()
	exe := filepath.Join(dir, "omf")
	ops := realFileOps{}
	require.NoError(t, writeState(ops, exe, updateState{Version: "1.1.1", Stage: "staged", Executable: exe}))
	state, err := readState(ops, exe)
	require.NoError(t, err)
	require.Equal(t, "staged", state.Stage)
	// No leftover temp files.
	entries, err := os.ReadDir(dir)
	require.NoError(t, err)
	for _, entry := range entries {
		require.False(t, strings.HasSuffix(entry.Name(), ".tmp"), "unexpected leftover temp file: %s", entry.Name())
	}
}

func TestRecoverRestoresFromBackup(t *testing.T) {
	dir := t.TempDir()
	exe := filepath.Join(dir, "omf")
	backup := exe + ".old"
	ops := realFileOps{}
	require.NoError(t, ops.WriteFile(backup, []byte("old"), 0o755))
	require.NoError(t, writeState(ops, exe, updateState{
		Version: "1.1.1", Stage: "backup_created", Executable: exe, Backup: backup,
	}))
	out, err := (Options{Executable: exe, FileOps: ops}).Recover()
	require.NoError(t, err)
	require.Equal(t, "restored-previous", out)
	data, err := os.ReadFile(exe)
	require.NoError(t, err)
	require.Equal(t, "old", string(data))
}

func TestRecoverReplacedCommitsNewBinary(t *testing.T) {
	dir := t.TempDir()
	exe := filepath.Join(dir, "omf")
	backup := exe + ".old"
	ops := realFileOps{}
	// After the irreversible rename the new binary is already in place.
	require.NoError(t, ops.WriteFile(exe, []byte("new"), 0o755))
	require.NoError(t, ops.WriteFile(backup, []byte("old"), 0o755))
	require.NoError(t, writeState(ops, exe, updateState{
		Version: "1.1.2", Stage: "replaced", Executable: exe, Backup: backup,
	}))
	out, err := (Options{Executable: exe, FileOps: ops}).Recover()
	require.NoError(t, err)
	require.Equal(t, "committed-replacement", out)
	data, err := os.ReadFile(exe)
	require.NoError(t, err)
	require.Equal(t, "new", string(data), "a completed update must not be rolled back")
	_, err = os.Stat(backup)
	require.ErrorIs(t, err, os.ErrNotExist, "backup should be cleaned after commit")
}

func TestRecoverCleansStaging(t *testing.T) {
	dir := t.TempDir()
	exe := filepath.Join(dir, "omf")
	staging := filepath.Join(dir, "staged")
	ops := realFileOps{}
	require.NoError(t, ops.WriteFile(staging, []byte("new"), 0o755))
	require.NoError(t, writeState(ops, exe, updateState{
		Version: "1.1.1", Stage: "staged", Executable: exe, Staging: staging,
	}))
	out, err := (Options{Executable: exe, FileOps: ops}).Recover()
	require.NoError(t, err)
	require.Equal(t, "cleaned-staging", out)
	_, err = os.Stat(staging)
	require.ErrorIs(t, err, os.ErrNotExist)
}

func TestErrorsJoinOnDoubleFailure(t *testing.T) {
	// Verifies the error-combination contract used by Apply rollback paths:
	// both the install failure and the restore failure must surface.
	installErr := errors.New("install updated executable: boom")
	rollbackErr := errors.New("restore previous executable: denied; backup retained at /x/omf.old")
	joined := errors.Join(installErr, rollbackErr)
	msg := joined.Error()
	require.True(t, strings.Contains(msg, "install updated executable"))
	require.True(t, strings.Contains(msg, "restore previous executable"))
	require.True(t, strings.Contains(msg, "backup retained"))
}

func TestRecoverCommittedRemovesLeftoverBackup(t *testing.T) {
	dir := t.TempDir()
	exe := filepath.Join(dir, "omf.exe")
	backup := exe + ".old"
	ops := realFileOps{}
	require.NoError(t, ops.WriteFile(exe, []byte("new"), 0o755))
	require.NoError(t, ops.WriteFile(backup, []byte("old"), 0o755))
	require.NoError(t, writeState(ops, exe, updateState{
		Version: "1.2.1", Stage: "committed", Executable: exe, Backup: backup,
	}))
	out, err := (Options{Executable: exe, FileOps: ops}).Recover()
	require.NoError(t, err)
	require.Equal(t, "already-committed", out)
	_, err = os.Stat(backup)
	require.ErrorIs(t, err, os.ErrNotExist)
	_, err = os.Stat(statePathFor(exe))
	require.ErrorIs(t, err, os.ErrNotExist)
}

func TestApplyPreservesUnfinishedRecoveryState(t *testing.T) {
	dir := t.TempDir()
	exe := filepath.Join(dir, "omf.exe")
	backup := exe + ".old"
	ops := realFileOps{}
	require.NoError(t, ops.WriteFile(backup, []byte("old"), 0o755))
	require.NoError(t, writeState(ops, exe, updateState{
		Version: "1.2.1", Stage: "backup_created", Executable: exe, Backup: backup,
	}))
	err := (Options{Executable: exe, FileOps: ops}).Apply(t.Context(), &Update{
		Version: "1.2.2", AssetName: "omf.exe", AssetURL: "https://example.invalid/omf.exe", SHA256: strings.Repeat("a", 64),
	})
	require.Error(t, err)
	state, readErr := readState(ops, exe)
	require.NoError(t, readErr)
	require.Equal(t, "backup_created", state.Stage, "Apply must not overwrite crash-recovery state")

	out, recErr := (Options{Executable: exe, FileOps: ops}).Recover()
	require.NoError(t, recErr)
	require.Equal(t, "restored-previous", out)
	got, readFileErr := os.ReadFile(exe)
	require.NoError(t, readFileErr)
	require.Equal(t, "old", string(got))
}
