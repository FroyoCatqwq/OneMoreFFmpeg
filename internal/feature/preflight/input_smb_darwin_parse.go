package preflight

import (
	"fmt"
	"path/filepath"
	"strings"
)

// DarwinSMBShare describes one mounted SMB share returned by `smbutil statshares -a`.
type DarwinSMBShare struct {
	Name       string
	MountPoint string
	ServerName string
	SMBVersion string
	UserName   string
	AuthType   string
	IsGuest    bool
}

// ParseDarwinSmbUtilStatshares parses `smbutil statshares -a` stdout on macOS.
func ParseDarwinSmbUtilStatshares(output string) []DarwinSMBShare {
	var shares []DarwinSMBShare
	var cur *DarwinSMBShare
	flush := func() {
		if cur != nil && (cur.MountPoint != "" || cur.Name != "") {
			shares = append(shares, *cur)
		}
		cur = nil
	}

	for rawLine := range strings.SplitSeq(strings.ReplaceAll(output, "\r\n", "\n"), "\n") {
		trimmed := strings.TrimSpace(rawLine)
		if trimmed == "" || strings.HasPrefix(trimmed, "====") || strings.HasPrefix(trimmed, "----") {
			continue
		}
		if strings.HasPrefix(trimmed, "SHARE") && strings.Contains(trimmed, "ATTRIBUTE TYPE") {
			continue
		}
		// New share header line starts at column 0 without leading whitespace and
		// has no wide-spaced key/value pair (or is followed by a `----` divider).
		if rawLine != "" && rawLine[0] != ' ' && rawLine[0] != '\t' && !strings.Contains(trimmed, "  ") {
			flush()
			cur = &DarwinSMBShare{Name: trimmed}
			continue
		}
		// Some macOS versions print "<share_name>  SERVER_NAME  <val>" on the first attribute line.
		fields := splitTwoOrMoreSpaces(rawLine)
		if len(fields) == 3 {
			if cur == nil || (fields[0] != "" && cur.Name != fields[0]) {
				flush()
				cur = &DarwinSMBShare{Name: fields[0]}
			}
			applyDarwinSMBAttr(cur, fields[1], fields[2])
			continue
		}
		if len(fields) == 2 && cur != nil {
			applyDarwinSMBAttr(cur, fields[0], fields[1])
		}
	}
	flush()
	return shares
}

func splitTwoOrMoreSpaces(line string) []string {
	var out []string
	var cur strings.Builder
	spaceRun := 0
	for i := 0; i < len(line); i++ {
		ch := line[i]
		if ch == ' ' || ch == '\t' {
			spaceRun++
			if spaceRun >= 2 && cur.Len() > 0 {
				out = append(out, strings.TrimSpace(cur.String()))
				cur.Reset()
			} else if spaceRun == 1 && cur.Len() > 0 {
				cur.WriteByte(' ')
			}
			continue
		}
		spaceRun = 0
		cur.WriteByte(ch)
	}
	if s := strings.TrimSpace(cur.String()); s != "" {
		out = append(out, s)
	}
	return out
}

func applyDarwinSMBAttr(share *DarwinSMBShare, key, val string) {
	k := strings.ToUpper(strings.TrimSpace(key))
	v := strings.TrimSpace(val)
	switch k {
	case "MOUNT_POINT", "MNT_FROM_NAME":
		if k == "MOUNT_POINT" || share.MountPoint == "" {
			if strings.HasPrefix(v, "/") {
				share.MountPoint = filepath.Clean(v)
			}
		}
	case "SERVER_NAME":
		share.ServerName = v
	case "SMB_VERSION":
		share.SMBVersion = v
	case "USER_NAME", "USER_ID":
		if k == "USER_NAME" {
			share.UserName = v
			low := strings.ToLower(v)
			if low == "guest" || low == "anonymous" {
				share.IsGuest = true
			}
		}
	case "AUTH_TYPE", "SMBFS_AUTH_TYPE":
		share.AuthType = v
		low := strings.ToLower(v)
		if low == "guest" || low == "none" || low == "anonymous" {
			share.IsGuest = true
		}
	}
}

// EvaluateDarwinSMBShare validates SMB2/SMB3 dialect and authentication state.
func EvaluateDarwinSMBShare(share DarwinSMBShare) (dialect string, authenticated bool, errReason string) {
	rawVer := strings.TrimSpace(share.SMBVersion)
	normVer := strings.TrimPrefix(strings.ToUpper(rawVer), "SMB_")
	normVer = strings.ReplaceAll(normVer, "_", ".")
	if normVer == "" {
		return "unknown", false, "unable to confirm SMB2/SMB3 dialect on macOS SMB mount"
	}
	if strings.HasPrefix(normVer, "1.") || normVer == "1" {
		return normVer, false, fmt.Sprintf("SMB dialect %s (SMB1) is forbidden; remount the share using SMB2 or SMB3", normVer)
	}
	if !strings.HasPrefix(normVer, "2.") && !strings.HasPrefix(normVer, "3.") && normVer != "2" && normVer != "3" {
		return normVer, false, fmt.Sprintf("unsupported SMB dialect %q; mount the share using SMB2 or SMB3", normVer)
	}
	if share.IsGuest {
		return normVer, false, ""
	}
	if strings.TrimSpace(share.UserName) != "" || strings.TrimSpace(share.AuthType) != "" {
		return normVer, true, ""
	}
	return normVer, false, ""
}
