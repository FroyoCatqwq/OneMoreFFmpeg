//go:build !windows

package env

import (
	"errors"
	"io"
	"os"
)

func findManagedWindowsAliasTarget(_, _, _ string) (string, bool) {
	return "", false
}

func linkWindowsExeAlias(_, _ string) error {
	return errors.ErrUnsupported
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
