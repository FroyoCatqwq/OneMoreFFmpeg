//go:build windows

package platform

import (
	"errors"
	"os"
	"path/filepath"
	"strings"

	winio "github.com/Microsoft/go-winio"
	"golang.org/x/sys/windows"

	apperrors "github.com/FroyoCatqwq/OneMoreFFmpeg/internal/core/errors"
)

const (
	fsctlSetReparsePoint = 0x000900A4
	fsctlGetReparsePoint = 0x000900A8
	maxReparseBufferSize = 16 * 1024
)

// statJunctionTarget is indirected for unit tests simulating restricted-token
// sandboxes where NTFS rejects junction traversal with ERROR_UNTRUSTED_MOUNT_POINT.
var statJunctionTarget = os.Stat

// CreateLink creates a directory link. It prefers a junction (no privilege
// needed) and falls back to a directory symlink, which developer mode, sudo
// (Win11 24H2+) or gsudo permits.
func CreateLink(link, target string) error {
	if _, err := os.Stat(target); err != nil {
		return apperrors.New(apperrors.E5004, "link target does not exist").WithCause(err.Error())
	}
	if junctionErr := createJunction(link, target); junctionErr == nil {
		return nil
	}
	if err := os.Symlink(target, link); err != nil {
		return apperrors.New(apperrors.E5004, "link cannot be created").WithCause(err.Error())
	}
	return nil
}

func createJunction(link, target string) error {
	pointer, err := windows.UTF16PtrFromString(link)
	if err != nil {
		return apperrors.New(apperrors.E5004, "junction path is invalid").WithCause(err.Error())
	}
	if err := os.Mkdir(link, 0o750); err != nil {
		return apperrors.New(apperrors.E5004, "junction directory cannot be created").WithCause(err.Error())
	}
	cleanup := true
	defer func() {
		if cleanup {
			_ = os.Remove(link)
		}
	}()
	handle, err := windows.CreateFile(pointer, windows.GENERIC_WRITE, 0, nil,
		windows.OPEN_EXISTING, windows.FILE_FLAG_OPEN_REPARSE_POINT|windows.FILE_FLAG_BACKUP_SEMANTICS, 0)
	if err != nil {
		return apperrors.New(apperrors.E5004, "junction directory cannot be opened").WithCause(err.Error())
	}

	absTarget, err := filepath.Abs(target)
	if err != nil {
		_ = windows.CloseHandle(handle)
		return apperrors.New(apperrors.E5004, "junction target path is invalid").WithCause(err.Error())
	}
	printName := strings.ReplaceAll(absTarget, "/", `\`)
	buffer := winio.EncodeReparsePoint(&winio.ReparsePoint{
		Target:       printName,
		IsMountPoint: true,
	})
	var returned uint32
	if len(buffer) > maxReparseBufferSize {
		_ = windows.CloseHandle(handle)
		return apperrors.New(apperrors.E5004, "junction reparse buffer exceeds limit")
	}
	// #nosec G115 -- len(buffer) is bounded above by maxReparseBufferSize (16 KiB)
	ioctlErr := windows.DeviceIoControl(handle, fsctlSetReparsePoint,
		&buffer[0], uint32(len(buffer)), nil, 0, &returned, nil)
	_ = windows.CloseHandle(handle)
	if ioctlErr != nil {
		return apperrors.New(apperrors.E5004, "junction reparse point cannot be written").WithCause(ioctlErr.Error())
	}
	// Verify the junction is actually traversable. Under Windows restricted-token
	// sandboxes, FSCTL_SET_REPARSE_POINT can succeed while NTFS blocks traversing
	// the mount point with ERROR_UNTRUSTED_MOUNT_POINT; failing fast here lets
	// CreateLink clean up the untrusted junction and fall back to os.Symlink
	// (or install's pointer_file fallback).
	if info, statErr := statJunctionTarget(link); statErr != nil || !info.IsDir() {
		cause := "junction target is not a directory"
		if statErr != nil {
			cause = statErr.Error()
		}
		return apperrors.New(apperrors.E5004, "junction reparse point is not traversable").WithCause(cause)
	}
	cleanup = false
	return nil
}

// ReadLinkTarget reads the immediate target of a Windows symlink, NTFS mount
// point (junction), or LX symlink using go-winio's DecodeReparsePoint, falling
// back to os.Readlink when the reparse buffer cannot be inspected directly.
func ReadLinkTarget(link string) (string, error) {
	pointer, err := windows.UTF16PtrFromString(link)
	if err != nil {
		return os.Readlink(link)
	}
	handle, err := windows.CreateFile(pointer, 0,
		windows.FILE_SHARE_READ|windows.FILE_SHARE_WRITE|windows.FILE_SHARE_DELETE, nil,
		windows.OPEN_EXISTING, windows.FILE_FLAG_OPEN_REPARSE_POINT|windows.FILE_FLAG_BACKUP_SEMANTICS, 0)
	if err != nil {
		return os.Readlink(link)
	}
	defer func() { _ = windows.CloseHandle(handle) }()

	buf := make([]byte, maxReparseBufferSize)
	var returned uint32
	if err := windows.DeviceIoControl(handle, fsctlGetReparsePoint, nil, 0,
		&buf[0], uint32(maxReparseBufferSize), &returned, nil); err != nil {
		return os.Readlink(link)
	}
	rp, err := winio.DecodeReparsePoint(buf[:returned])
	if err != nil || rp.Target == "" {
		return os.Readlink(link)
	}
	return rp.Target, nil
}

// junctionSubstituteName maps a target to the NT object-manager path stored in
// the reparse buffer. UNC targets need the \??\UNC\ prefix instead of \??\.
func junctionSubstituteName(target string) string {
	// Windows accepts both \\server\share and //server/share as UNC paths.
	// Normalize before choosing the NT prefix, otherwise a forward-slash UNC
	// data root produces a junction to the invalid path \??\//server/share.
	normalized := strings.ReplaceAll(target, "/", `\`)
	if after, ok := strings.CutPrefix(normalized, `\\?\UNC\`); ok {
		return `\??\UNC\` + after
	}
	if after, ok := strings.CutPrefix(normalized, `\\?\`); ok {
		return `\??\` + after
	}
	if after, ok := strings.CutPrefix(normalized, `\\`); ok {
		return `\??\UNC\` + after
	}
	return `\??\` + normalized
}

// RemoveLink removes a link without following it.
func RemoveLink(link string) error {
	info, err := os.Lstat(link)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil
		}
		return apperrors.New(apperrors.E5004, "link cannot be inspected").WithCause(err.Error())
	}
	if info.IsDir() {
		return os.Remove(link)
	}
	return os.Remove(link)
}
