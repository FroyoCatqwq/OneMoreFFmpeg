//go:build !windows

package platform

import (
	"errors"
	"os"

	apperrors "github.com/FroyoCatqwq/OneMoreFFmpeg/internal/core/errors"
)

// CreateLink creates a relative or absolute symlink.
func CreateLink(link, target string) error {
	if err := os.Symlink(target, link); err != nil {
		return apperrors.New(apperrors.E5004, "symlink cannot be created").WithCause(err.Error())
	}
	return nil
}

// ReadLinkTarget returns the immediate symlink target.
func ReadLinkTarget(link string) (string, error) {
	return os.Readlink(link)
}

// RemoveLink removes a symlink or file without following it.
func RemoveLink(link string) error {
	if err := os.Remove(link); err != nil && !errors.Is(err, os.ErrNotExist) {
		return apperrors.New(apperrors.E5004, "link cannot be removed").WithCause(err.Error())
	}
	return nil
}
