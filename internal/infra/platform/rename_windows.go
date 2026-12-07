//go:build windows

package platform

import (
	"errors"
	"os"
	"time"

	"golang.org/x/sys/windows"
)

// RenamePath renames a file or directory, retrying transient lock errors.
// Defender and search indexers briefly hold handles on freshly extracted
// directories, which surfaces as ERROR_ACCESS_DENIED or ERROR_SHARING_VIOLATION
// on an otherwise valid rename.
func RenamePath(oldPath, newPath string) error {
	const attempts = 5
	for attempt := range attempts {
		err := os.Rename(oldPath, newPath)
		if err == nil {
			return nil
		}
		linkErr, ok := errors.AsType[*os.LinkError](err)
		if attempt >= attempts-1 || !ok || !retryableRenameError(linkErr.Err) {
			return err
		}
		time.Sleep(time.Duration(attempt+1) * 100 * time.Millisecond)
	}
	return nil
}

func retryableRenameError(err error) bool {
	if errno, ok := errors.AsType[windows.Errno](err); ok {
		return errno == windows.ERROR_ACCESS_DENIED || errno == windows.ERROR_SHARING_VIOLATION
	}
	return false
}
