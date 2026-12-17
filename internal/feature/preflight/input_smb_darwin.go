//go:build darwin

package preflight

import (
	"context"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	apperrors "github.com/FroyoCatqwq/OneMoreFFmpeg/internal/core/errors"
)

// inspectInputTransport detects whether absPath resides on a local APFS/HFS+
// volume or a mounted macOS SMB share (via `smbutil statshares -a`), enforcing
// SMB2/SMB3 (rejecting SMB1) and authenticated sessions (rejecting guest).
func inspectInputTransport(rawPath, absPath string) (inputTransportMeta, error) {
	trimmed := strings.TrimSpace(rawPath)
	if strings.HasPrefix(strings.ToLower(trimmed), "smb://") {
		return inputTransportMeta{}, apperrors.New(apperrors.E7005,
			"unmounted smb:// URLs are not supported; mount the SMB2/SMB3 share under /Volumes first").
			WithDetails(map[string]any{"input": rawPath})
	}

	resolved := absPath
	if eval, err := filepath.EvalSymlinks(absPath); err == nil && eval != "" {
		resolved = eval
	}

	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	out, err := exec.CommandContext(ctx, "smbutil", "statshares", "-a").Output()
	if err != nil || len(out) == 0 {
		return inputTransportMeta{SourceType: "local"}, nil
	}

	shares := ParseDarwinSmbUtilStatshares(string(out))
	var best *DarwinSMBShare
	for i := range shares {
		mp := filepath.Clean(shares[i].MountPoint)
		if mp == "" || mp == "." {
			continue
		}
		if resolved == mp || strings.HasPrefix(resolved, mp+string(filepath.Separator)) {
			if best == nil || len(mp) > len(best.MountPoint) {
				best = &shares[i]
			}
		}
	}
	if best == nil {
		return inputTransportMeta{SourceType: "local"}, nil
	}

	remote := best.Name
	if best.ServerName != "" {
		remote = "//" + best.ServerName + "/" + best.Name
	}
	dialect, authenticated, reason := EvaluateDarwinSMBShare(*best)
	if reason != "" {
		return inputTransportMeta{}, apperrors.New(apperrors.E1004, reason).
			WithDetails(map[string]any{
				"mount_point":  best.MountPoint,
				"remote_share": remote,
				"smb_dialect":  dialect,
			})
	}
	if !authenticated {
		return inputTransportMeta{}, apperrors.New(apperrors.E1004,
			"SMB share must be authenticated (guest or anonymous mounts are forbidden)").
			WithDetails(map[string]any{
				"mount_point":  best.MountPoint,
				"remote_share": remote,
				"smb_dialect":  dialect,
			})
	}
	return inputTransportMeta{
		SourceType:    "smb",
		Mounted:       true,
		Authenticated: true,
		SMBDialect:    dialect,
		RemoteShare:   remote,
		MountPoint:    best.MountPoint,
	}, nil
}
