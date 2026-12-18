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
	if err != nil || info.IsDir() || info.Mode()&os.ModeSymlink != 0 {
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
// hardlink to targetExe. On filesystems that do not support hardlinks (such as
// FAT32/exFAT), os.Link fails and callers can fall back to the .cmd shim.
func linkWindowsExeAlias(targetExe, aliasPath string) error {
	if targetInfo, err := os.Stat(targetExe); err == nil {
		if aliasInfo, aliasErr := os.Lstat(aliasPath); aliasErr == nil &&
			!aliasInfo.IsDir() && aliasInfo.Mode()&os.ModeSymlink == 0 &&
			os.SameFile(targetInfo, aliasInfo) {
			return nil
		}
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

	if err := linkWindowsExeAlias(exe, aliasPath); err == nil {
		if _, managedCmd := readManagedWindowsCmdShim(cmdPath); managedCmd {
			_ = os.Remove(cmdPath)
		}
		return "alias " + aliasPath + " -> " + exe, nil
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
