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

// inspectInputTransport detects whether absPath resides on a local volume or a
// mounted Windows SMB share. For SMB shares it enforces:
//   - must be mounted to a local drive letter / directory (raw unmounted smb:// or UNC is rejected)
//   - negotiated dialect must be SMB2 or SMB3 (SMB1 is strictly forbidden)
//   - active connection must be authenticated (guest/anonymous sessions are rejected)
func inspectInputTransport(rawPath, absPath string) (inputTransportMeta, error) {
	trimmed := strings.TrimSpace(rawPath)
	if strings.HasPrefix(strings.ToLower(trimmed), "smb://") {
		return inputTransportMeta{}, apperrors.New(apperrors.E7005,
			"unmounted smb:// URLs are not supported; mount the SMB2/SMB3 share to a local drive/directory first").
			WithDetails(map[string]any{"input": rawPath})
	}
	if strings.HasPrefix(absPath, `\\`) {
		return inputTransportMeta{}, apperrors.New(apperrors.E7005,
			"unmounted UNC paths are not allowed for SMB preflight; map the authenticated SMB2/SMB3 share to a local drive letter (e.g. I:\\) or directory first").
			WithDetails(map[string]any{"input": rawPath})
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

	major, minor, rev, proto, err := queryRemoteProtocolInfo(absPath)
	if err != nil {
		return inputTransportMeta{}, apperrors.New(apperrors.E1004,
			"failed to verify SMB protocol dialect on mounted network drive").
			WithCause(err.Error()).
			WithDetails(map[string]any{"drive": vol, "remote_share": remoteShare})
	}
	if proto != wnncNetLanman {
		return inputTransportMeta{}, apperrors.New(apperrors.E1004,
			fmt.Sprintf("network mount protocol 0x%x is not SMB (only authenticated SMB2/SMB3 mounts are supported)", proto)).
			WithDetails(map[string]any{"drive": vol, "remote_share": remoteShare})
	}
	dialect := formatSMBDialect(major, minor, rev)
	if major < 2 {
		return inputTransportMeta{}, apperrors.New(apperrors.E1004,
			fmt.Sprintf("SMB dialect %s (SMB1) is forbidden; mount the share using SMB2 or SMB3", dialect)).
			WithDetails(map[string]any{"drive": vol, "remote_share": remoteShare, "smb_dialect": dialect})
	}

	authenticated, user, err := checkWindowsSMBAuth(vol)
	if err != nil {
		return inputTransportMeta{}, apperrors.New(apperrors.E1004,
			"failed to verify SMB authentication status on mounted drive").
			WithCause(err.Error()).
			WithDetails(map[string]any{"drive": vol, "remote_share": remoteShare, "smb_dialect": dialect})
	}
	if !authenticated {
		return inputTransportMeta{}, apperrors.New(apperrors.E1004,
			"SMB share must be authenticated (anonymous/guest or disconnected SMB mounts are forbidden)").
			WithDetails(map[string]any{"drive": vol, "remote_share": remoteShare, "smb_dialect": dialect, "user": user})
	}

	return inputTransportMeta{
		SourceType:    "smb",
		Mounted:       true,
		Authenticated: true,
		SMBDialect:    dialect,
		RemoteShare:   remoteShare,
		MountPoint:    root,
	}, nil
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
