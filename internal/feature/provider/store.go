package provider

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"

	"github.com/pelletier/go-toml/v2"

	apperrors "github.com/FroyoCatqwq/OneMoreFFmpeg/internal/core/errors"
	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/infra/fsatomic"
	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/infra/lock"
)

type customFile struct {
	Schema    string   `toml:"schema"`
	Providers []Custom `toml:"provider"`
}

// LoadCustomFile reads providers.toml; a missing file yields no entries.
func LoadCustomFile(path string) ([]Custom, error) {
	// #nosec G304 -- reads providers.json store inside managed data-root
	raw, err := os.ReadFile(path)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return []Custom{}, nil
		}
		return nil, apperrors.New(apperrors.E7007, "providers file cannot be read").WithCause(err.Error())
	}
	var file customFile
	decoder := toml.NewDecoder(bytes.NewReader(raw))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&file); err != nil {
		if _, ok := errors.AsType[*toml.StrictMissingError](err); ok {
			return nil, apperrors.New(apperrors.E7004, "unknown key in providers file").WithCause(err.Error())
		}
		return nil, apperrors.New(apperrors.E7002, "providers file is not valid TOML").WithCause(err.Error())
	}
	if file.Schema != CustomSchema {
		return nil, apperrors.New(apperrors.E7003, "providers file schema mismatch").WithDetails(map[string]any{"schema": file.Schema})
	}
	normalized := make([]Custom, 0, len(file.Providers))
	for _, entry := range file.Providers {
		entry = normalizeCustom(entry)
		if err := validateCustom(entry, normalized); err != nil {
			return nil, err
		}
		normalized = append(normalized, entry)
	}
	return normalized, nil
}

// SaveCustomFile writes providers.toml atomically under a per-file lock.
func SaveCustomFile(path string, entries []Custom) error {
	unlock, err := lock.FilePath(path + ".lock")
	if err != nil {
		return err
	}
	defer unlock()
	return saveCustomFileNoLock(path, entries)
}

// AddAndSaveCustomFile locks the whole read-modify-write transaction.
func AddAndSaveCustomFile(path string, entry Custom) ([]Custom, error) {
	unlock, err := lock.FilePath(path + ".lock")
	if err != nil {
		return nil, err
	}
	defer unlock()
	existing, err := LoadCustomFile(path)
	if err != nil {
		return nil, err
	}
	updated, err := AddCustom(existing, entry)
	if err != nil {
		return nil, err
	}
	if err := saveCustomFileNoLock(path, updated); err != nil {
		return nil, err
	}
	return updated, nil
}

func saveCustomFileNoLock(path string, entries []Custom) error {
	directory := filepath.Dir(path)
	if err := os.MkdirAll(directory, 0o750); err != nil {
		return apperrors.New(apperrors.E7007, "cannot create provider directory").WithCause(err.Error())
	}
	normalized := make([]Custom, 0, len(entries))
	for _, entry := range entries {
		entry = normalizeCustom(entry)
		if err := validateCustom(entry, normalized); err != nil {
			return err
		}
		normalized = append(normalized, entry)
	}
	payload, err := toml.Marshal(customFile{Schema: CustomSchema, Providers: normalized})
	if err != nil {
		return apperrors.New(apperrors.E7007, "cannot encode providers file").WithCause(err.Error())
	}
	tmp, err := os.CreateTemp(directory, filepath.Base(path)+".*.tmp")
	if err != nil {
		return apperrors.New(apperrors.E7007, "cannot create providers temp file").WithCause(err.Error())
	}
	tmpPath := tmp.Name()
	if _, err := tmp.Write(payload); err != nil {
		_ = tmp.Close()
		_ = os.Remove(tmpPath)
		return apperrors.New(apperrors.E7007, "cannot write providers file").WithCause(err.Error())
	}
	if err := tmp.Close(); err != nil {
		_ = os.Remove(tmpPath)
		return apperrors.New(apperrors.E7007, "cannot close providers temp file").WithCause(err.Error())
	}
	_ = os.Chmod(tmpPath, 0o600)
	if err := commitProvidersFile(tmpPath, path); err != nil {
		_ = os.Remove(tmpPath)
		return apperrors.New(apperrors.E7007, "cannot commit providers file").WithCause(err.Error())
	}
	return nil
}

// commitProvidersFile preserves the previous registry until the new one is in
// place. Windows needs a backup rename because Rename cannot replace a file.
func commitProvidersFile(tmpPath, path string) error {
	if err := os.Rename(tmpPath, path); err == nil {
		return nil
	}
	backup, err := fsatomic.ReservePath(filepath.Dir(path), filepath.Base(path)+".bak-*")
	if err != nil {
		return err
	}
	if err := os.Rename(path, backup); err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return os.Rename(tmpPath, path)
		}
		return err
	}
	if err := os.Rename(tmpPath, path); err != nil {
		removeErr := os.Remove(path)
		if removeErr != nil && !errors.Is(removeErr, os.ErrNotExist) {
			return apperrors.New(apperrors.E7007, "providers file commit failed and could not be rolled back").
				WithDetails(map[string]any{"backup": backup}).WithCause(removeErr.Error())
		}
		if restoreErr := os.Rename(backup, path); restoreErr != nil {
			return apperrors.New(apperrors.E7007, "providers file commit failed and could not be restored").
				WithDetails(map[string]any{"backup": backup}).WithCause(restoreErr.Error())
		}
		return apperrors.New(apperrors.E7007, "providers file commit failed; previous registry restored").WithCause(err.Error())
	}
	_ = os.Remove(backup)
	return nil
}
