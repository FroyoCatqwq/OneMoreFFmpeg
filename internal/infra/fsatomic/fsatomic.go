// Package fsatomic provides atomic temporary-file write+sync+rename and
// unique path reservation helpers shared across infrastructure and features.
package fsatomic

import (
	"fmt"
	"os"
	"path/filepath"

	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/infra/platform"
)

// WriteFile writes payload to path atomically via a temporary file in the same
// directory (CreateTemp -> Write -> Sync -> Chmod -> Close -> RenamePath).
// Parent directories are created with 0755 if needed.
func WriteFile(path string, payload []byte, mode os.FileMode) error {
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(dir, filepath.Base(path)+".*.tmp")
	if err != nil {
		return err
	}
	tmpPath := tmp.Name()
	cleaned := false
	cleanup := func() {
		if !cleaned {
			cleaned = true
			_ = tmp.Close()
			_ = os.Remove(tmpPath)
		}
	}
	if _, err := tmp.Write(payload); err != nil {
		cleanup()
		return fmt.Errorf("write temp file: %w", err)
	}
	if err := tmp.Sync(); err != nil {
		cleanup()
		return fmt.Errorf("sync temp file: %w", err)
	}
	if err := tmp.Chmod(mode); err != nil {
		cleanup()
		return fmt.Errorf("chmod temp file: %w", err)
	}
	if err := tmp.Close(); err != nil {
		_ = os.Remove(tmpPath)
		return fmt.Errorf("close temp file: %w", err)
	}
	if err := platform.RenamePath(tmpPath, path); err != nil {
		_ = os.Remove(tmpPath)
		return err
	}
	return nil
}

// ReservePath creates and releases a unique non-existent path inside dir.
func ReservePath(dir, pattern string) (string, error) {
	return platform.ReservePath(dir, pattern)
}
