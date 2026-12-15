package platform

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"

	apperrors "github.com/FroyoCatqwq/OneMoreFFmpeg/internal/core/errors"
)

// LinkKind identifies the filesystem link type created for a directory pointer.
type LinkKind string

const (
	LinkKindSymlink  LinkKind = "symlink"
	LinkKindJunction LinkKind = "junction"
)

// LinkKindAt reports the pointer link kind actually present at path.
func LinkKindAt(path string) LinkKind {
	if info, err := os.Lstat(path); err == nil && info.Mode()&os.ModeSymlink != 0 {
		return LinkKindSymlink
	}
	return LinkKindJunction
}

// ResolveLink resolves path through symlinks and Windows NTFS directory
// junctions (which Go 1.23+ filepath.EvalSymlinks no longer expands because
// os.Lstat marks mount points as ModeIrregular rather than ModeSymlink).
// It fails if the link target does not exist.
func ResolveLink(path string) (string, error) {
	current := filepath.Clean(path)
	for range 40 {
		if !IsLink(current) {
			return filepath.EvalSymlinks(current)
		}
		target, err := ReadLinkTarget(current)
		if err != nil {
			return "", err
		}
		if !filepath.IsAbs(target) {
			target = filepath.Join(filepath.Dir(current), target)
		}
		current = filepath.Clean(target)
	}
	return "", apperrors.New(apperrors.E5004, "too many link hops while resolving pointer")
}

// ReplaceLink creates the new link first, then swaps it in, keeping a backup
// so a failed swap restores the previous pointer. Temporary names are random
// so concurrent processes cannot delete each other's staging links.
func ReplaceLink(link, target string) (LinkKind, error) {
	directory := filepath.Dir(link)
	base := filepath.Base(link)
	temp, err := ReservePath(directory, base+".new-*")
	if err != nil {
		return "", apperrors.New(apperrors.E5004, "temporary link path cannot be reserved").WithCause(err.Error())
	}
	backup, err := ReservePath(directory, base+".old-*")
	if err != nil {
		return "", apperrors.New(apperrors.E5004, "temporary link path cannot be reserved").WithCause(err.Error())
	}
	defer func() {
		_ = RemoveLink(temp)
		_ = RemoveLink(backup)
	}()
	if err := CreateLink(temp, target); err != nil {
		return "", err
	}
	kind := LinkKindAt(temp)
	existed := false
	if _, err := os.Lstat(link); err == nil {
		if err := RenamePath(link, backup); err != nil {
			return "", apperrors.New(apperrors.E5004, "current pointer cannot be moved aside").WithCause(err.Error())
		}
		existed = true
	}
	if err := RenamePath(temp, link); err != nil {
		if existed {
			_ = RenamePath(backup, link)
		}
		return "", apperrors.New(apperrors.E5004, "current pointer cannot be committed").WithCause(err.Error())
	}
	return kind, nil
}

// ReservePath creates and immediately deletes a unique temporary path inside
// directory matching pattern so subsequent rename/link creation can use an
// uncolliding destination name.
func ReservePath(directory, pattern string) (string, error) {
	file, err := os.CreateTemp(directory, pattern)
	if err != nil {
		return "", err
	}
	path := file.Name()
	closeErr := file.Close()
	removeErr := os.Remove(path)
	if closeErr != nil || removeErr != nil {
		return "", fmt.Errorf("release reserved path %s: %w", path, errors.Join(closeErr, removeErr))
	}
	return path, nil
}
