//go:build !windows

package env

import (
	"errors"
	"io"
	"os"

	apperrors "github.com/FroyoCatqwq/OneMoreFFmpeg/internal/core/errors"
)

func findManagedWindowsAliasTarget(_, _, _ string) (string, bool) {
	return "", false
}

func linkWindowsExeAlias(_, _ string) error {
	return errors.ErrUnsupported
}

func removeManagedWindowsAlias(aliasPath, _, _ string) error {
	if _, err := os.Lstat(aliasPath); errors.Is(err, os.ErrNotExist) {
		return nil
	}
	return apperrors.New(apperrors.E6007, "refusing to remove non-managed windows alias").
		WithDetails(map[string]any{"path": aliasPath})
}

func removeManagedWindowsCmdShim(shimPath string) error {
	if _, err := os.Lstat(shimPath); errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if _, managed := readManagedWindowsCmdShim(shimPath); !managed {
		return apperrors.New(apperrors.E6007, "refusing to remove non-managed windows shim").
			WithDetails(map[string]any{"path": shimPath})
	}
	if err := os.Remove(shimPath); err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	return nil
}

// HasManagedWindowsSelfAliasOrShim is a no-op on non-Windows platforms.
func HasManagedWindowsSelfAliasOrShim(_ string) bool {
	return false
}

// SyncWindowsSelfAlias is a no-op on non-Windows platforms.
func SyncWindowsSelfAlias(_ string) (string, error) {
	return "", nil
}

func readManagedWindowsCmdShim(shimPath string) ([]byte, bool) {
	info, err := os.Lstat(shimPath)
	if err != nil || info.IsDir() || info.Mode()&os.ModeSymlink != 0 || info.Size() > 4096 {
		return nil, false
	}
	// #nosec G304 -- inspects managed alias shim file for marker verification
	f, err := os.Open(shimPath)
	if err != nil {
		return nil, false
	}
	defer func() { _ = f.Close() }()
	raw, err := io.ReadAll(io.LimitReader(f, 4097))
	if err != nil || len(raw) > 4096 || !validManagedWindowsShimBody(string(raw)) {
		return nil, false
	}
	return raw, true
}
