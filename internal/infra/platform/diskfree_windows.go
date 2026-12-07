//go:build windows

package platform

import (
	"os"
	"path/filepath"

	"golang.org/x/sys/windows"
)

// AvailableBytes returns the free bytes available to the caller on the volume
// containing path (honoring NTFS mount points). It is best-effort: callers must
// tolerate an error.
func AvailableBytes(path string) (uint64, error) {
	query := filepath.Clean(path)
	for {
		if info, err := os.Stat(query); err == nil {
			if !info.IsDir() {
				query = filepath.Dir(query)
			}
			break
		}
		parent := filepath.Dir(query)
		if parent == query {
			query = filepath.VolumeName(path) + `\`
			break
		}
		query = parent
	}
	pointer, err := windows.UTF16PtrFromString(query)
	if err != nil {
		return 0, err
	}
	var freeAvailable uint64
	if err := windows.GetDiskFreeSpaceEx(pointer, &freeAvailable, nil, nil); err != nil {
		return 0, err
	}
	return freeAvailable, nil
}
