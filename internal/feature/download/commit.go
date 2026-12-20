package download

import (
	"context"
	"encoding/json/jsontext"
	"encoding/json/v2"
	"errors"
	"os"
	"path/filepath"

	"github.com/moby/sys/sequential"

	apperrors "github.com/FroyoCatqwq/OneMoreFFmpeg/internal/core/errors"
	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/core/model"
	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/infra/checksum"
	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/infra/fsatomic"
	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/infra/platform"
)

func writeArtifact(path string, artifact model.Artifact) error {
	payload, err := json.Marshal(artifact, jsontext.WithIndent("  "))
	if err != nil {
		return apperrors.New(apperrors.E4005, "cannot encode artifact").WithCause(err.Error())
	}
	tmp, err := os.CreateTemp(filepath.Dir(path), filepath.Base(path)+".*.tmp")
	if err != nil {
		return apperrors.New(apperrors.E4005, "cannot create artifact temp file").WithCause(err.Error())
	}
	tmpPath := tmp.Name()
	if _, err := tmp.Write(payload); err != nil {
		_ = tmp.Close()
		_ = os.Remove(tmpPath)
		return apperrors.New(apperrors.E4005, "cannot write artifact").WithCause(err.Error())
	}
	if err := tmp.Close(); err != nil {
		_ = os.Remove(tmpPath)
		return apperrors.New(apperrors.E4005, "cannot close artifact temp file").WithCause(err.Error())
	}
	_ = os.Chmod(tmpPath, 0o644)
	if err := commitFile(tmpPath, path); err != nil {
		_ = os.Remove(tmpPath)
		return apperrors.New(apperrors.E4005, "cannot commit artifact").WithCause(err.Error())
	}
	return nil
}

// commitFile prefers an atomic rename. Windows cannot replace an existing
// file, so it renames the old target aside first and restores it on failure.
// The backup name is unique per call: a shared ".bak" let a concurrent run
// clobber another caller's already-committed file during rollback.
func commitFile(tmpPath, target string) error {
	if info, err := os.Lstat(target); err == nil && info.IsDir() {
		return apperrors.New(apperrors.E4005, "target path is a directory")
	}
	if err := os.Rename(tmpPath, target); err == nil {
		return nil
	}
	backupPath, err := fsatomic.ReservePath(filepath.Dir(target), filepath.Base(target)+".*.bak")
	if err != nil {
		return err
	}
	if err := platform.RenamePath(target, backupPath); err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return platform.RenamePath(tmpPath, target)
		}
		return err
	}
	if err := platform.RenamePath(tmpPath, target); err != nil {
		if _, statErr := os.Lstat(target); errors.Is(statErr, os.ErrNotExist) {
			_ = platform.RenamePath(backupPath, target)
		} else if statErr == nil {
			_ = os.Remove(backupPath)
		}
		return err
	}
	_ = os.Remove(backupPath)
	return nil
}

func fileMatches(ctx context.Context, path, expected string) (bool, error) {
	file, err := sequential.Open(path)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return false, nil
		}
		return false, apperrors.New(apperrors.E4005, "cannot read existing download").WithCause(err.Error())
	}
	defer file.Close()
	digest, _, err := checksum.StreamSHA256(ctx, file)
	if err != nil {
		return false, err
	}
	return digest == expected, nil
}
