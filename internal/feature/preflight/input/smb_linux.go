//go:build linux

package input

import (
	"fmt"
	"path/filepath"
	"strings"

	"github.com/moby/sys/mountinfo"

	apperrors "github.com/FroyoCatqwq/OneMoreFFmpeg/internal/core/errors"
)

// InspectTransport detects whether absPath resides on a local filesystem or a
// Linux CIFS/SMB3 mountpoint (via /proc/self/mountinfo).
func InspectTransport(rawPath, absPath string) (TransportMeta, error) {
	trimmed := strings.TrimSpace(rawPath)
	if strings.HasPrefix(strings.ToLower(trimmed), "smb://") {
		return TransportMeta{}, apperrors.New(apperrors.E7005,
			"unmounted smb:// URLs are not supported; mount the SMB2/SMB3 share to a local directory first").
			WithDetails(map[string]any{"input": rawPath})
	}

	resolved := absPath
	if eval, err := filepath.EvalSymlinks(absPath); err == nil && eval != "" {
		resolved = eval
	}

	mounts, err := mountinfo.GetMounts(nil)
	if err != nil {
		return TransportMeta{SourceType: "local"}, nil
	}
	var best *mountinfo.Info
	for _, m := range mounts {
		mp := filepath.Clean(m.Mountpoint)
		if resolved == mp || strings.HasPrefix(resolved, mp+string(filepath.Separator)) || mp == "/" {
			if best == nil || len(mp) > len(best.Mountpoint) {
				best = m
			}
		}
	}
	if best == nil {
		return TransportMeta{SourceType: "local"}, nil
	}

	fsType := strings.ToLower(strings.TrimSpace(best.FSType))
	if fsType != "cifs" && fsType != "smb3" {
		return TransportMeta{SourceType: "local"}, nil
	}

	dialect, authenticated, reason := EvaluateLinuxCifsMountOptions(fsType, best.VFSOptions, best.Options)
	if reason != "" {
		return TransportMeta{}, apperrors.New(apperrors.E1004, reason).
			WithDetails(map[string]any{
				"mount_point":  best.Mountpoint,
				"remote_share": best.Source,
				"fstype":       fsType,
				"smb_dialect":  dialect,
			})
	}
	if !authenticated {
		return TransportMeta{}, apperrors.New(apperrors.E1004,
			"SMB share must be authenticated (guest or sec=none mounts are forbidden)").
			WithDetails(map[string]any{
				"mount_point":  best.Mountpoint,
				"remote_share": best.Source,
				"smb_dialect":  dialect,
			})
	}

	return TransportMeta{
		SourceType:    "smb",
		Mounted:       true,
		Authenticated: true,
		SMBDialect:    dialect,
		RemoteShare:   best.Source,
		MountPoint:    best.Mountpoint,
	}, nil
}

// EvaluateLinuxCifsMountOptions parses Linux cifs/smb3 mountinfo options and
// enforces SMB2/3 (rejecting SMB1) and authenticated sessions.
func EvaluateLinuxCifsMountOptions(fsType, vfsOpts, mountOpts string) (dialect string, authenticated bool, errReason string) {
	allOpts := strings.Join([]string{vfsOpts, mountOpts}, ",")
	vers := ""
	sec := ""
	hasGuest := false
	hasAuthHint := false

	for rawTok := range strings.SplitSeq(allOpts, ",") {
		tok := strings.TrimSpace(rawTok)
		if tok == "" {
			continue
		}
		low := strings.ToLower(tok)
		if low == "guest" {
			hasGuest = true
			continue
		}
		k, v, hasEq := strings.Cut(low, "=")
		if !hasEq {
			continue
		}
		switch k {
		case "vers":
			vers = v
		case "sec":
			sec = v
		case "username", "user", "cruid", "domain", "dom":
			if v != "" && !strings.EqualFold(v, "guest") && !strings.EqualFold(v, "anonymous") {
				hasAuthHint = true
			}
		}
	}

	if vers == "" {
		if fsType == "smb3" {
			vers = "3.x"
		} else {
			return "unknown", false, "unable to confirm SMB2/SMB3 dialect on cifs mount (remount explicitly with vers=2.0, vers=2.1, vers=3.0, or vers=3.1.1)"
		}
	}
	if strings.HasPrefix(vers, "1.") || vers == "1" {
		return vers, false, fmt.Sprintf("SMB dialect %s (SMB1) is forbidden; remount the share using SMB2 or SMB3 (e.g. vers=3.1.1)", vers)
	}
	if !strings.HasPrefix(vers, "2.") && !strings.HasPrefix(vers, "3.") && vers != "2" && vers != "3" {
		return vers, false, fmt.Sprintf("unsupported SMB dialect %q; mount the share using SMB2 or SMB3", vers)
	}

	if hasGuest || sec == "none" {
		return vers, false, ""
	}
	if sec != "" || hasAuthHint {
		return vers, true, ""
	}
	return vers, false, ""
}
