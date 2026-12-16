//go:build windows

package preflight

import (
	"fmt"
	"path/filepath"
	"strings"
	"syscall"
	"unsafe"

	"golang.org/x/sys/windows"

	apperrors "github.com/FroyoCatqwq/OneMoreFFmpeg/internal/core/errors"
)

const (
	wnncNetLanman          = 0x00020000
	fileRemoteProtocolInfo = 13
	useOK                  = 0
)

var (
	modKernel32SMB = windows.NewLazySystemDLL("kernel32.dll")
	modMPR         = windows.NewLazySystemDLL("mpr.dll")
	modNetapi32    = windows.NewLazySystemDLL("netapi32.dll")

	procGetFileInformationByHandleEx = modKernel32SMB.NewProc("GetFileInformationByHandleEx")
	procWNetGetConnectionW           = modMPR.NewProc("WNetGetConnectionW")
	procNetUseGetInfo                = modNetapi32.NewProc("NetUseGetInfo")
	procNetUseEnum                   = modNetapi32.NewProc("NetUseEnum")
	procNetApiBufferFree             = modNetapi32.NewProc("NetApiBufferFree")
)

type winFileRemoteProtocolInfo struct {
	StructureVersion         uint16
	StructureSize            uint16
	Protocol                 uint32
	ProtocolMajorVersion     uint16
	ProtocolMinorVersion     uint16
	ProtocolRevision         uint16
	Reserved                 uint16
	Flags                    uint32
	GenericReserved          [8]uint32
	ProtocolSpecificReserved [16]uint32
}

type winUseInfo2 struct {
	Local      *uint16
	Remote     *uint16
	Password   *uint16
	Status     uint32
	AsgType    uint32
	RefCount   uint32
	UseCount   uint32
	Username   *uint16
	DomainName *uint16
}

// inspectInputTransport detects whether absPath resides on a local volume, a
// mapped Windows SMB drive, or an authenticated Windows SMB UNC path
// (\\server\share\...). For SMB paths it enforces:
//   - raw unmounted smb:// URLs are rejected
//   - negotiated dialect must be SMB2 or SMB3 (SMB1 is strictly forbidden)
//   - active connection must be authenticated (guest/anonymous/disconnected sessions are rejected)
func inspectInputTransport(rawPath, absPath string) (inputTransportMeta, error) {
	trimmed := strings.TrimSpace(rawPath)
	if strings.HasPrefix(strings.ToLower(trimmed), "smb://") {
		return inputTransportMeta{}, apperrors.New(apperrors.E7005,
			"unmounted smb:// URLs are not supported; use a mapped SMB2/SMB3 drive or authenticated Windows UNC path (\\\\server\\share\\...)").
			WithDetails(map[string]any{"input": rawPath})
	}
	if strings.HasPrefix(absPath, `\\`) {
		shareRoot, ok := extractUNCShareRoot(absPath)
		if !ok {
			return inputTransportMeta{}, apperrors.New(apperrors.E7005,
				"invalid SMB UNC path (expected \\\\server\\share\\path)").
				WithDetails(map[string]any{"input": rawPath})
		}
		return inspectWindowsSMBPath(rawPath, absPath, "", shareRoot, shareRoot)
	}

	vol := filepath.VolumeName(absPath) // e.g. "I:"
	if len(vol) < 2 || vol[1] != ':' {
		return inputTransportMeta{SourceType: "local"}, nil
	}
	root := vol + `\`
	rootPtr, err := windows.UTF16PtrFromString(root)
	if err != nil {
		return inputTransportMeta{SourceType: "local"}, nil
	}
	driveType := windows.GetDriveType(rootPtr)
	if driveType != windows.DRIVE_REMOTE {
		return inputTransportMeta{SourceType: "local"}, nil
	}

	remoteShare, err := wnetGetConnection(vol)
	if err != nil || strings.TrimSpace(remoteShare) == "" {
		return inputTransportMeta{}, apperrors.New(apperrors.E1004,
			"network drive is not actively mounted as an SMB share").
			WithCause(fmt.Sprint(err)).
			WithDetails(map[string]any{"drive": vol, "input": rawPath})
	}

	return inspectWindowsSMBPath(rawPath, absPath, vol, remoteShare, root)
}

func inspectWindowsSMBPath(rawPath, absPath, localDrive, remoteShare, mountPoint string) (inputTransportMeta, error) {
	major, minor, rev, proto, err := queryRemoteProtocolInfo(absPath)
	if err != nil {
		return inputTransportMeta{}, apperrors.New(apperrors.E1004,
			"failed to verify SMB protocol dialect on SMB share").
			WithCause(err.Error()).
			WithDetails(map[string]any{"drive": localDrive, "remote_share": remoteShare, "input": rawPath})
	}
	if proto != wnncNetLanman {
		return inputTransportMeta{}, apperrors.New(apperrors.E1004,
			fmt.Sprintf("network protocol 0x%x is not SMB (only authenticated SMB2/SMB3 shares are supported)", proto)).
			WithDetails(map[string]any{"drive": localDrive, "remote_share": remoteShare})
	}
	dialect := formatSMBDialect(major, minor, rev)
	if major < 2 {
		return inputTransportMeta{}, apperrors.New(apperrors.E1004,
			fmt.Sprintf("SMB dialect %s (SMB1) is forbidden; connect the share using SMB2 or SMB3", dialect)).
			WithDetails(map[string]any{"drive": localDrive, "remote_share": remoteShare, "smb_dialect": dialect})
	}

	var (
		authenticated bool
		user          string
	)
	if localDrive != "" {
		authenticated, user, err = checkWindowsSMBAuth(localDrive)
	} else {
		authenticated, user, err = checkWindowsUNCAuth(remoteShare)
	}
	if err != nil {
		return inputTransportMeta{}, apperrors.New(apperrors.E1004,
			"failed to verify SMB authentication status (establish an authenticated SMB2/SMB3 session first, e.g. net use)").
			WithCause(err.Error()).
			WithDetails(map[string]any{"drive": localDrive, "remote_share": remoteShare, "smb_dialect": dialect})
	}
	if !authenticated {
		return inputTransportMeta{}, apperrors.New(apperrors.E1004,
			"SMB share must be authenticated (anonymous/guest or disconnected SMB sessions are forbidden)").
			WithDetails(map[string]any{"drive": localDrive, "remote_share": remoteShare, "smb_dialect": dialect, "user": user})
	}

	return inputTransportMeta{
		SourceType:    "smb",
		Mounted:       localDrive != "",
		Authenticated: true,
		SMBDialect:    dialect,
		RemoteShare:   remoteShare,
		MountPoint:    mountPoint,
	}, nil
}

// extractUNCShareRoot extracts `\\server\share` from a Windows UNC path.
func extractUNCShareRoot(path string) (string, bool) {
	if !strings.HasPrefix(path, `\\`) {
		return "", false
	}
	rest := strings.TrimPrefix(path, `\\`)
	// Reject device/extended-length non-UNC prefixes like \\.\ or \\?\C:\
	if strings.HasPrefix(rest, `.\`) || strings.HasPrefix(rest, `?\`) {
		return "", false
	}
	parts := strings.Split(rest, `\`)
	if len(parts) < 2 || strings.TrimSpace(parts[0]) == "" || strings.TrimSpace(parts[1]) == "" {
		return "", false
	}
	return `\\` + parts[0] + `\` + parts[1], true
}

func wnetGetConnection(localDrive string) (string, error) {
	localPtr, err := windows.UTF16PtrFromString(localDrive)
	if err != nil {
		return "", err
	}
	buf := make([]uint16, 512)
	size := uint32(len(buf))
	r1, _, _ := procWNetGetConnectionW.Call(
		uintptr(unsafe.Pointer(localPtr)),
		uintptr(unsafe.Pointer(&buf[0])),
		uintptr(unsafe.Pointer(&size)),
	)
	if r1 != 0 {
		return "", syscall.Errno(r1)
	}
	return windows.UTF16ToString(buf), nil
}

func queryRemoteProtocolInfo(path string) (major, minor, rev uint16, proto uint32, err error) {
	pathPtr, err := windows.UTF16PtrFromString(path)
	if err != nil {
		return 0, 0, 0, 0, err
	}
	h, err := windows.CreateFile(
		pathPtr,
		windows.FILE_READ_ATTRIBUTES,
		windows.FILE_SHARE_READ|windows.FILE_SHARE_WRITE|windows.FILE_SHARE_DELETE,
		nil,
		windows.OPEN_EXISTING,
		windows.FILE_FLAG_BACKUP_SEMANTICS,
		0,
	)
	if err != nil {
		return 0, 0, 0, 0, err
	}
	defer func() { _ = windows.CloseHandle(h) }()

	var info winFileRemoteProtocolInfo
	r1, _, lastErr := procGetFileInformationByHandleEx.Call(
		uintptr(h),
		uintptr(fileRemoteProtocolInfo),
		uintptr(unsafe.Pointer(&info)),
		unsafe.Sizeof(info),
	)
	if r1 == 0 {
		return 0, 0, 0, 0, lastErr
	}
	return info.ProtocolMajorVersion, info.ProtocolMinorVersion, info.ProtocolRevision, info.Protocol, nil
}

func checkWindowsSMBAuth(localDrive string) (bool, string, error) {
	usePtr, err := windows.UTF16PtrFromString(localDrive)
	if err != nil {
		return false, "", err
	}
	var info *winUseInfo2
	r1, _, _ := procNetUseGetInfo.Call(
		0,
		uintptr(unsafe.Pointer(usePtr)),
		2,
		uintptr(unsafe.Pointer(&info)),
	)
	if r1 != 0 {
		return false, "", syscall.Errno(r1)
	}
	if info == nil {
		return false, "", fmt.Errorf("NetUseGetInfo returned empty buffer")
	}
	defer func() { _, _, _ = procNetApiBufferFree.Call(uintptr(unsafe.Pointer(info))) }()

	user := strings.TrimSpace(utf16PtrToString(info.Username))
	if info.Status != useOK {
		return false, user, nil
	}
	if !isAuthenticatedSMBUser(user) {
		return false, user, nil
	}
	return true, user, nil
}

// checkWindowsUNCAuth checks whether an active, authenticated SMB session
// exists for shareRoot (`\\server\share`) via NetUseGetInfo or NetUseEnum.
func checkWindowsUNCAuth(shareRoot string) (bool, string, error) {
	if auth, user, err := checkWindowsSMBAuth(shareRoot); err == nil {
		return auth, user, nil
	}
	// When a share is mapped to a drive letter (e.g. I: -> \\server\share) or
	// authenticated via an existing session on the same server, NetUseGetInfo
	// on the UNC name may return NERR_UseNotFound (2250). Enumerate active
	// connections via NetUseEnum(level=2) and require an active USE_OK entry
	// with a non-guest authenticated username matching this share (or server).
	var (
		buf          *winUseInfo2
		entriesRead  uint32
		totalEntries uint32
		resumeHandle uint32
	)
	const maxPreferredLen = ^uint32(0)
	r1, _, _ := procNetUseEnum.Call(
		0,
		2,
		uintptr(unsafe.Pointer(&buf)),
		uintptr(maxPreferredLen),
		uintptr(unsafe.Pointer(&entriesRead)),
		uintptr(unsafe.Pointer(&totalEntries)),
		uintptr(unsafe.Pointer(&resumeHandle)),
	)
	if r1 != 0 && r1 != 234 { // 234 = ERROR_MORE_DATA
		return false, "", syscall.Errno(r1)
	}
	if buf == nil || entriesRead == 0 {
		return false, "", fmt.Errorf("no active authenticated SMB session found for %s", shareRoot)
	}
	defer func() { _, _, _ = procNetApiBufferFree.Call(uintptr(unsafe.Pointer(buf))) }()

	entries := unsafe.Slice(buf, int(entriesRead))
	serverPrefix := uncServerPrefix(shareRoot)
	var fallbackUser string
	var fallbackAuth bool

	for _, e := range entries {
		remote := strings.TrimSpace(utf16PtrToString(e.Remote))
		user := strings.TrimSpace(utf16PtrToString(e.Username))
		if strings.EqualFold(remote, shareRoot) {
			if e.Status == useOK && isAuthenticatedSMBUser(user) {
				return true, user, nil
			}
			return false, user, nil
		}
		if serverPrefix != "" && strings.HasPrefix(strings.ToLower(remote), strings.ToLower(serverPrefix)) {
			if e.Status == useOK && isAuthenticatedSMBUser(user) {
				fallbackAuth = true
				fallbackUser = user
			}
		}
	}
	if fallbackAuth {
		return true, fallbackUser, nil
	}
	return false, "", fmt.Errorf("no active authenticated SMB session found for %s", shareRoot)
}

func uncServerPrefix(shareRoot string) string {
	rest := strings.TrimPrefix(shareRoot, `\\`)
	server, _, ok := strings.Cut(rest, `\`)
	if !ok || server == "" {
		return ""
	}
	return `\\` + server + `\`
}

func utf16PtrToString(p *uint16) string {
	if p == nil {
		return ""
	}
	return windows.UTF16PtrToString(p)
}

func formatSMBDialect(major, minor, rev uint16) string {
	if rev > 0 {
		return fmt.Sprintf("%d.%d.%d", major, minor, rev)
	}
	return fmt.Sprintf("%d.%d", major, minor)
}
