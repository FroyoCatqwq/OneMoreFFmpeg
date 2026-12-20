//go:build windows

package env

import (
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"

	"golang.org/x/sys/windows"

	apperrors "github.com/FroyoCatqwq/OneMoreFFmpeg/internal/core/errors"
	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/infra/platform"
)

func windowsFileLinkCount(path string) (uint32, error) {
	ptr, err := windows.UTF16PtrFromString(path)
	if err != nil {
		return 0, err
	}
	// Desired access 0 queries file metadata/attributes without needing read/write
	// sharing conflicts on an actively executing image.
	handle, err := windows.CreateFile(
		ptr,
		0,
		windows.FILE_SHARE_READ|windows.FILE_SHARE_WRITE|windows.FILE_SHARE_DELETE,
		nil,
		windows.OPEN_EXISTING,
		windows.FILE_ATTRIBUTE_NORMAL,
		0,
	)
	if err != nil {
		return 0, err
	}
	defer func() { _ = windows.CloseHandle(handle) }()

	var info windows.ByHandleFileInformation
	if err := windows.GetFileInformationByHandle(handle, &info); err != nil {
		return 0, err
	}
	return info.NumberOfLinks, nil
}

// findManagedWindowsAliasTarget checks whether aliasPath (`one-more-ffmpeg.exe`)
// is an NTFS hardlink alias pointing to selfExe or another sibling
// `one-more-ffmpeg*.exe` binary in selfDir. A standalone user-renamed
// `one-more-ffmpeg.exe` (link count == 1) is never considered managed.
func findManagedWindowsAliasTarget(aliasPath, selfDir, selfExe string) (string, bool) {
	info, err := os.Lstat(aliasPath)
	if err != nil || info.IsDir() || info.Mode()&os.ModeSymlink != 0 || platform.IsLink(aliasPath) {
		return "", false
	}
	links, err := windowsFileLinkCount(aliasPath)
	if err != nil || links < 2 {
		return "", false
	}
	if selfExe != "" {
		if selfInfo, statErr := os.Stat(selfExe); statErr == nil && os.SameFile(info, selfInfo) {
			return selfExe, true
		}
	}
	entries, err := os.ReadDir(selfDir)
	if err != nil {
		return "", false
	}
	for _, entry := range entries {
		if entry.IsDir() {
			continue
		}
		name := entry.Name()
		lower := strings.ToLower(name)
		if lower == "one-more-ffmpeg.exe" || !strings.HasPrefix(lower, "one-more-ffmpeg") || !strings.HasSuffix(lower, ".exe") {
			continue
		}
		candPath := filepath.Join(selfDir, name)
		if candInfo, statErr := os.Stat(candPath); statErr == nil && os.SameFile(info, candInfo) {
			return candPath, true
		}
	}
	return "", false
}

// linkWindowsExeAlias atomically creates or replaces aliasPath as an NTFS
// hardlink to targetExe without ever clobbering a standalone user-owned file.
// When aliasPath does not exist, it creates the hardlink directly via os.Link
// (atomic, non-overwriting). When aliasPath already exists, it re-verifies that
// the existing file is a managed hardlink before replacing it.
// On filesystems that do not support hardlinks (such as FAT32/exFAT), os.Link
// fails and callers can fall back to the .cmd shim.
func linkWindowsExeAlias(targetExe, aliasPath string) error {
	if !noSymlinkTargetOrParent(targetExe) || !noSymlinkTargetOrParent(aliasPath) {
		return apperrors.New(apperrors.E7001, "windows alias path contains a symlink or junction")
	}
	targetInfo, err := os.Stat(targetExe)
	if err != nil {
		return err
	}
	aliasInfo, aliasErr := os.Lstat(aliasPath)
	if errors.Is(aliasErr, os.ErrNotExist) {
		// Atomic non-overwriting creation: if a standalone file races into place,
		// os.Link fails with os.ErrExist instead of overwriting it.
		return os.Link(targetExe, aliasPath)
	}
	if aliasErr != nil {
		return aliasErr
	}
	if aliasInfo.IsDir() || aliasInfo.Mode()&os.ModeSymlink != 0 || platform.IsLink(aliasPath) {
		return apperrors.New(apperrors.E6007, "existing windows alias path is not a managed hardlink").
			WithDetails(map[string]any{"path": aliasPath})
	}
	if os.SameFile(targetInfo, aliasInfo) {
		return nil
	}
	if _, managed := findManagedWindowsAliasTarget(aliasPath, filepath.Dir(aliasPath), targetExe); !managed {
		return apperrors.New(apperrors.E6007, "refusing to overwrite non-managed one-more-ffmpeg.exe").
			WithDetails(map[string]any{"path": aliasPath})
	}
	dir := filepath.Dir(aliasPath)
	tmpLink := filepath.Join(dir, fmt.Sprintf(".one-more-ffmpeg-alias-%d.tmp", time.Now().UnixNano()))
	if err := os.Link(targetExe, tmpLink); err != nil {
		return err
	}
	srcPtr, err := windows.UTF16PtrFromString(tmpLink)
	if err != nil {
		_ = os.Remove(tmpLink)
		return err
	}
	dstPtr, err := windows.UTF16PtrFromString(aliasPath)
	if err != nil {
		_ = os.Remove(tmpLink)
		return err
	}
	if err := windows.MoveFileEx(srcPtr, dstPtr, windows.MOVEFILE_REPLACE_EXISTING); err != nil {
		_ = os.Remove(tmpLink)
		return err
	}
	return nil
}

// removeManagedWindowsAlias re-verifies that aliasPath is a managed hardlink
// alias before deleting it. Missing files are a no-op; standalone user-owned
// executables are rejected with OMF-E6007.
func removeManagedWindowsAlias(aliasPath, selfDir, selfExe string) error {
	if _, err := os.Lstat(aliasPath); errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if _, managed := findManagedWindowsAliasTarget(aliasPath, selfDir, selfExe); !managed {
		return apperrors.New(apperrors.E6007, "refusing to remove non-managed windows alias").
			WithDetails(map[string]any{"path": aliasPath})
	}
	if err := os.Remove(aliasPath); err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	return nil
}

// removeManagedWindowsCmdShim re-verifies that shimPath is a managed `.cmd`
// shim before deleting it. Missing files are a no-op; unmanaged files are
// rejected with OMF-E6007.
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

// HasManagedWindowsSelfAliasOrShim reports whether a version-suffixed Windows
// binary currently has a managed `one-more-ffmpeg.exe` hardlink alias or a
// legacy managed `one-more-ffmpeg.cmd` shim beside it.
func HasManagedWindowsSelfAliasOrShim(selfExe string) bool {
	exe, dir := normalizedSelfExecutable(selfExe)
	if exe == "" || dir == "" || strings.EqualFold(filepath.Base(exe), "one-more-ffmpeg.exe") {
		return false
	}
	aliasPath := filepath.Join(dir, "one-more-ffmpeg.exe")
	if _, managed := findManagedWindowsAliasTarget(aliasPath, dir, exe); managed {
		return true
	}
	cmdPath := filepath.Join(dir, "one-more-ffmpeg.cmd")
	_, managedCmd := readManagedWindowsCmdShim(cmdPath)
	return managedCmd
}

// SyncWindowsSelfAlias refreshes (or migrates from a legacy `.cmd` shim) the
// managed `one-more-ffmpeg.exe` NTFS hardlink beside a version-suffixed Windows
// executable after self-update.
func SyncWindowsSelfAlias(selfExe string) (string, error) {
	exe, dir := normalizedSelfExecutable(selfExe)
	if exe == "" || dir == "" || strings.EqualFold(filepath.Base(exe), "one-more-ffmpeg.exe") {
		return "", nil
	}
	aliasPath := filepath.Join(dir, "one-more-ffmpeg.exe")
	cmdPath := filepath.Join(dir, "one-more-ffmpeg.cmd")

	err := linkWindowsExeAlias(exe, aliasPath)
	if err == nil {
		_ = removeManagedWindowsCmdShim(cmdPath)
		return "alias " + aliasPath + " -> " + exe, nil
	}
	if typed, ok := apperrors.As(err); ok && typed.Code == apperrors.E6007 {
		// Standalone user-owned one-more-ffmpeg.exe exists; never overwrite it.
		return "", nil
	}
	// Non-NTFS fallback: keep legacy managed .cmd shim updated.
	if desiredBody, ok := formatWindowsShimBody(exe); ok {
		if _, managedCmd := readManagedWindowsCmdShim(cmdPath); managedCmd {
			if err := writeFileAtomic(cmdPath, []byte(desiredBody), 0o755); err != nil {
				return "", err
			}
			return "shim " + cmdPath + " -> " + exe, nil
		}
	}
	return "", errors.ErrUnsupported
}

func readManagedWindowsCmdShim(shimPath string) ([]byte, bool) {
	info, err := os.Lstat(shimPath)
	if err != nil || info.IsDir() || info.Mode()&os.ModeSymlink != 0 || platform.IsLink(shimPath) || info.Size() > 4096 {
		return nil, false
	}
	// #nosec G304 -- inspects Windows alias shim file anchored under managed alias dir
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
