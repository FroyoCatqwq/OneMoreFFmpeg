package selfupdate

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json/v2"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	apperrors "github.com/FroyoCatqwq/OneMoreFFmpeg/internal/core/errors"
	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/infra/platform"
)

// FileOps abstracts the filesystem operations used by a self-update. It lets
// tests run the exact replace/restore transaction on temp files (including on
// Windows) without touching the process' own running executable.
type FileOps interface {
	Stat(path string) (os.FileInfo, error)
	Rename(from, to string) error
	Remove(path string) error
	WriteFile(path string, data []byte, perm os.FileMode) error
	ReadFile(path string) ([]byte, error)
}

type realFileOps struct{}

func (realFileOps) Stat(path string) (os.FileInfo, error) { return os.Stat(path) }
func (realFileOps) Rename(from, to string) error          { return platform.RenamePath(from, to) }
func (realFileOps) Remove(path string) error              { return os.Remove(path) }
func (realFileOps) WriteFile(path string, data []byte, perm os.FileMode) error {
	return os.WriteFile(path, data, perm)
}

// #nosec G304 -- realFileOps adapter reads selfupdate target/checksum paths
func (realFileOps) ReadFile(path string) ([]byte, error) { return os.ReadFile(path) }

// updateState is a small journal of the self-update transaction. It is written
// atomically (unique temp + rename) so a crash leaves the previous state
// readable without concurrent writers clobbering a shared `.tmp` path.
type updateState struct {
	Version    string `json:"version"`
	Stage      string `json:"stage"` // staged|verified|backup_created|replaced|committed
	Executable string `json:"executable"`
	Backup     string `json:"backup,omitempty"`
	Staging    string `json:"staging,omitempty"`
}

func statePathFor(executable string) string {
	return filepath.Join(filepath.Dir(executable), ".one-more-ffmpeg-update.json")
}

func randomStateTempPath(path string) (string, error) {
	var nonce [8]byte
	if _, err := rand.Read(nonce[:]); err != nil {
		return "", apperrors.New(apperrors.E5009, "cannot allocate update state temp name").WithCause(err.Error())
	}
	return fmt.Sprintf("%s.%s.tmp", path, hex.EncodeToString(nonce[:])), nil
}

func writeState(ops FileOps, executable string, state updateState) error {
	data, err := json.Marshal(state)
	if err != nil {
		return apperrors.New(apperrors.E5009, "encode update state failed").WithCause(err.Error())
	}
	path := statePathFor(executable)
	tmp, err := randomStateTempPath(path)
	if err != nil {
		return err
	}
	if err := ops.WriteFile(tmp, data, 0o600); err != nil {
		_ = ops.Remove(tmp)
		return apperrors.New(apperrors.E5009, "write update state failed").WithCause(err.Error())
	}
	if err := ops.Rename(tmp, path); err != nil {
		_ = ops.Remove(tmp)
		return apperrors.New(apperrors.E5009, "commit update state failed").WithCause(err.Error())
	}
	return nil
}

func readState(ops FileOps, executable string) (*updateState, error) {
	data, err := ops.ReadFile(statePathFor(executable))
	if err != nil {
		return nil, err
	}
	var state updateState
	if err := json.Unmarshal(data, &state); err != nil {
		return nil, apperrors.New(apperrors.E5009, "decode update state failed").WithCause(err.Error())
	}
	return &state, nil
}

// Recover inspects a leftover update state after a crash. A new binary that
// passes its staged SHA-256 check is committed; otherwise the old binary is
// restored from backup. It holds the executable-level update mutex and returns
// a human-readable disposition.
func (o Options) Recover() (string, error) {
	o = o.normalized()
	if strings.TrimSpace(o.Executable) == "" {
		return "", apperrors.New(apperrors.E7001, "executable path is required")
	}
	unlock, err := o.acquireUpdateLock()
	if err != nil {
		return "", err
	}
	defer unlock()

	ops := o.FileOps
	if ops == nil {
		ops = realFileOps{}
	}
	state, err := readState(ops, o.Executable)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return "none", nil
		}
		if _, ok := apperrors.As(err); ok {
			return "", err
		}
		return "", apperrors.New(apperrors.E5009, "read update state failed").WithCause(err.Error())
	}
	switch state.Stage {
	case "committed":
		if state.Backup != "" {
			if err := ops.Remove(state.Backup); err != nil && !errors.Is(err, os.ErrNotExist) {
				return "", apperrors.New(apperrors.E5009, "remove committed update backup failed").
					WithDetails(map[string]any{"backup": state.Backup}).WithCause(err.Error())
			}
		}
		_ = ops.Remove(statePathFor(o.Executable))
		return "already-committed", nil
	case "replaced":
		// The verified new binary is already in place; a crash here happened
		// after the irreversible rename. Commit it: drop the old backup and
		// the state file. Rolling back here would discard a complete update.
		if state.Backup != "" {
			if err := ops.Remove(state.Backup); err != nil && !errors.Is(err, os.ErrNotExist) {
				return "", apperrors.New(apperrors.E5009, "remove stale update backup failed").
					WithDetails(map[string]any{"backup": state.Backup}).WithCause(err.Error())
			}
		}
		_ = ops.Remove(statePathFor(o.Executable))
		return "committed-replacement", nil
	case "backup_created":
		_, exeErr := ops.Stat(o.Executable)
		exeExists := exeErr == nil
		backupExists := false
		if state.Backup != "" {
			_, bErr := ops.Stat(state.Backup)
			backupExists = bErr == nil
		}
		stagingExists := false
		if state.Staging != "" {
			_, sErr := ops.Stat(state.Staging)
			stagingExists = sErr == nil
		}
		switch {
		case !exeExists && backupExists:
			// Old exe was moved aside and replacement never landed: restore.
			if err := ops.Rename(state.Backup, o.Executable); err != nil {
				return "", apperrors.New(apperrors.E5009, "recover previous executable failed").
					WithDetails(map[string]any{"backup": state.Backup}).WithCause(err.Error())
			}
			if state.Staging != "" {
				_ = ops.Remove(state.Staging)
			}
			_ = ops.Remove(statePathFor(o.Executable))
			return "restored-previous", nil
		case exeExists && backupExists && !stagingExists:
			// Replacement already landed before crash; commit by removing backup.
			if err := ops.Remove(state.Backup); err != nil && !errors.Is(err, os.ErrNotExist) {
				return "", apperrors.New(apperrors.E5009, "remove stale update backup failed").
					WithDetails(map[string]any{"backup": state.Backup}).WithCause(err.Error())
			}
			_ = ops.Remove(statePathFor(o.Executable))
			return "committed-replacement", nil
		case exeExists && !backupExists:
			// Crashed after write-ahead log before renaming executable: clean up.
			if state.Staging != "" {
				_ = ops.Remove(state.Staging)
			}
			_ = ops.Remove(statePathFor(o.Executable))
			return "cleaned-staging", nil
		default:
			if state.Backup != "" {
				if err := ops.Rename(state.Backup, o.Executable); err != nil {
					return "", apperrors.New(apperrors.E5009, "recover previous executable failed").
						WithDetails(map[string]any{"backup": state.Backup}).WithCause(err.Error())
				}
			}
			if state.Staging != "" {
				_ = ops.Remove(state.Staging)
			}
			_ = ops.Remove(statePathFor(o.Executable))
			return "restored-previous", nil
		}
	default:
		// staged/verified never touched the running executable; clean up.
		if state.Staging != "" {
			_ = ops.Remove(state.Staging)
		}
		_ = ops.Remove(statePathFor(o.Executable))
		return "cleaned-staging", nil
	}
}

// CleanupCommittedBackup sweeps any leftover `.old` executable backup and state
// file from a previously committed Windows self-update once the old process exits.
func (o Options) CleanupCommittedBackup() error {
	o = o.normalized()
	if strings.TrimSpace(o.Executable) == "" {
		return nil
	}
	ops := o.FileOps
	if ops == nil {
		ops = realFileOps{}
	}
	// Fast-path: avoid creating `.update.lock` on read-only checks when no state file exists.
	if _, err := ops.Stat(statePathFor(o.Executable)); errors.Is(err, os.ErrNotExist) {
		return nil
	}
	unlock, err := o.acquireUpdateLock()
	if err != nil {
		return err
	}
	defer unlock()

	return cleanupCommittedBackupLocked(ops, o.Executable)
}

func cleanupCommittedBackupLocked(ops FileOps, executable string) error {
	state, err := readState(ops, executable)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil
		}
		return err
	}
	if state.Stage != "committed" {
		return nil
	}
	if state.Backup != "" {
		if err := ops.Remove(state.Backup); err != nil && !errors.Is(err, os.ErrNotExist) {
			return apperrors.New(apperrors.E5009, "remove committed update backup failed").
				WithDetails(map[string]any{"backup": state.Backup}).WithCause(err.Error())
		}
	}
	_ = ops.Remove(statePathFor(executable))
	return nil
}
