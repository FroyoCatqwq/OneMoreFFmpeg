package env

import (
	"errors"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"

	apperrors "github.com/FroyoCatqwq/OneMoreFFmpeg/internal/core/errors"
	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/infra/fsatomic"
)

// --- PATH handling -------------------------------------------------------

// pathEntryEqual compares PATH entries with case folding only on Windows:
// Unix filesystems are case-sensitive, so EqualFold there would treat
// /home/u/.LOCAL/bin and /home/u/.local/bin as the same entry.
func pathEntryEqual(left, right string) bool {
	left = strings.TrimSpace(left)
	right = strings.TrimSpace(right)
	if left == "" || right == "" {
		return false
	}
	left, right = filepath.Clean(left), filepath.Clean(right)
	if runtime.GOOS == "windows" {
		return strings.EqualFold(left, right)
	}
	return left == right
}

func appendPath(previous, entry string) string {
	for _, part := range filepath.SplitList(previous) {
		if pathEntryEqual(part, entry) {
			return previous
		}
	}
	sep := string(os.PathListSeparator)
	trimmed := strings.TrimRight(previous, sep)
	if trimmed == "" {
		return entry
	}
	return trimmed + sep + entry
}

func removePath(previous, entry string) (string, bool) {
	parts := filepath.SplitList(previous)
	kept := make([]string, 0, len(parts))
	removed := false
	for _, part := range parts {
		if strings.TrimSpace(part) == "" {
			continue
		}
		if pathEntryEqual(part, entry) {
			removed = true
			continue
		}
		if runtime.GOOS == "windows" && strings.ContainsRune(part, os.PathListSeparator) {
			part = `"` + part + `"`
		}
		kept = append(kept, part)
	}
	return strings.Join(kept, string(os.PathListSeparator)), removed
}

// --- location resolution --------------------------------------------------

func shimDirectory(system bool) (string, error) {
	if system {
		return "/usr/local/bin", nil
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return "", apperrors.New(apperrors.E9003, "home directory cannot be determined").WithCause(err.Error())
	}
	return filepath.Join(home, ".local", "bin"), nil
}

type shellTarget struct {
	key    string // "" for primary profile, else short id (bashrc, zshrc, fish, zshenv)
	path   string
	syntax string // "posix" or "fish"
}

func shellProfile(system bool) (string, error) {
	if system {
		return "/etc/profile.d/onemoreffmpeg.sh", nil
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return "", apperrors.New(apperrors.E9003, "home directory cannot be determined").WithCause(err.Error())
	}
	return filepath.Join(home, ".profile"), nil
}

// shellProfiles returns all shell profile targets managed for the scope so
// POSIX sh, bash, zsh and fish all receive ffmpeg and one-more-ffmpeg on PATH.
func shellProfiles(system bool) ([]shellTarget, error) {
	if system {
		targets := []shellTarget{
			{key: "", path: "/etc/profile.d/onemoreffmpeg.sh", syntax: "posix"},
			{key: "fish", path: "/etc/fish/conf.d/onemoreffmpeg.fish", syntax: "fish"},
		}
		if fi, err := os.Stat("/etc/zsh"); err == nil && fi.IsDir() {
			targets = append(targets, shellTarget{key: "zshenv", path: "/etc/zsh/zshenv", syntax: "posix"})
		}
		return targets, nil
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return nil, apperrors.New(apperrors.E9003, "home directory cannot be determined").WithCause(err.Error())
	}
	targets := []shellTarget{
		{key: "", path: filepath.Join(home, ".profile"), syntax: "posix"},
		{key: "bashrc", path: filepath.Join(home, ".bashrc"), syntax: "posix"},
		{key: "zshrc", path: filepath.Join(home, ".zshrc"), syntax: "posix"},
		{key: "fish", path: filepath.Join(home, ".config", "fish", "conf.d", "onemoreffmpeg.fish"), syntax: "fish"},
	}
	if runtime.GOOS == "darwin" {
		targets = append(targets, shellTarget{key: "zprofile", path: filepath.Join(home, ".zprofile"), syntax: "posix"})
	}
	return targets, nil
}

func shellQuote(value string) string { return "'" + strings.ReplaceAll(value, "'", `'\''`) + "'" }

// fishQuote quotes value as a single-quoted fish string. In fish, backslash
// and single quote are special inside single quotes.
func fishQuote(value string) string {
	escaped := strings.ReplaceAll(value, `\`, `\\`)
	escaped = strings.ReplaceAll(escaped, `'`, `\'`)
	return "'" + escaped + "'"
}

// --- shell rc file handling ----------------------------------------------

func findShellRCBlock(body string) (start, end int, ok bool) {
	start = strings.Index(body, shellRCMarkerStart)
	if start < 0 {
		return -1, -1, false
	}
	afterStart := start + len(shellRCMarkerStart)
	relEnd := strings.Index(body[afterStart:], shellRCMarkerEnd)
	if relEnd < 0 {
		return -1, -1, false
	}
	return start, afterStart + relEnd, true
}

func ensureManagedDir(dir string, system bool) error {
	if system {
		// #nosec G301 -- system-wide FHS shell/bin directories (/etc/profile.d, /etc/fish/conf.d, /usr/local/bin) must remain 0755 so non-root users can traverse them
		return os.MkdirAll(dir, 0o755)
	}
	return os.MkdirAll(dir, 0o750)
}

func readShellRC(profile string, allowUnreadable bool) (hasBlock bool, body string, existed bool, mode os.FileMode, err error) {
	mode = 0o644
	info, statErr := os.Stat(profile)
	if statErr == nil {
		existed = true
		if perm := info.Mode().Perm(); perm != 0 {
			mode = perm
		}
	} else if !errors.Is(statErr, os.ErrNotExist) {
		if allowUnreadable && errors.Is(statErr, os.ErrPermission) {
			return false, "", false, mode, nil
		}
		return false, "", false, mode, apperrors.New(apperrors.E5009, "shell rc cannot be inspected").WithCause(statErr.Error())
	}
	// #nosec G304 -- reads user shell RC profile before updating managed PATH block
	raw, readErr := os.ReadFile(profile)
	if readErr != nil && !errors.Is(readErr, os.ErrNotExist) {
		if allowUnreadable && errors.Is(readErr, os.ErrPermission) {
			return false, "", existed, mode, nil
		}
		return false, "", existed, mode, apperrors.New(apperrors.E5009, "shell rc cannot be read").WithCause(readErr.Error())
	}
	_, _, found := findShellRCBlock(string(raw))
	return found, string(raw), existed, mode, nil
}

func currentShellRCBlock(body string) string {
	start, end, ok := findShellRCBlock(body)
	if !ok {
		return ""
	}
	return strings.Trim(body[start:end+len(shellRCMarkerEnd)], "\n")
}

func stripShellRCBlock(body string) string {
	start, end, ok := findShellRCBlock(body)
	if !ok {
		return body
	}
	return body[:start] + body[end+len(shellRCMarkerEnd):]
}

func filterUnsetShellRCBlock(block string, opts ApplyOptions, syntax string) string {
	if block == "" {
		return ""
	}
	kept := []string{shellRCMarkerStart}
	for line := range strings.SplitSeq(block, "\n") {
		trimmed := strings.TrimSpace(line)
		if trimmed == "" || trimmed == shellRCMarkerStart || trimmed == shellRCMarkerEnd {
			continue
		}
		if syntax == "fish" {
			if strings.Contains(trimmed, "$PATH") || strings.HasPrefix(trimmed, "fish_add_path ") {
				if opts.NoPath {
					kept = append(kept, line)
				}
				continue
			}
			if strings.HasPrefix(trimmed, "set -gx ONE_MORE_FFMPEG_DIR ") ||
				strings.HasPrefix(trimmed, "set -gx FFMPEG_DIR ") {
				if opts.NoVariables {
					kept = append(kept, line)
				}
				continue
			}
			continue
		}
		if strings.HasPrefix(trimmed, "export PATH=") || strings.HasPrefix(trimmed, `case ":$PATH:" in`) {
			if opts.NoPath {
				kept = append(kept, line)
			}
			continue
		}
		if strings.HasPrefix(trimmed, "export ONE_MORE_FFMPEG_DIR=") ||
			strings.HasPrefix(trimmed, "export FFMPEG_DIR=") {
			if opts.NoVariables {
				kept = append(kept, line)
			}
			continue
		}
	}
	if len(kept) == 1 {
		return ""
	}
	kept = append(kept, shellRCMarkerEnd)
	return "\n" + strings.Join(kept, "\n") + "\n"
}

func parseShellRCMode(raw string) os.FileMode {
	if raw == "" {
		return 0o644
	}
	parsed, err := strconv.ParseUint(raw, 8, 32)
	if err != nil || parsed == 0 {
		return 0o644
	}
	return os.FileMode(parsed) & 0o777
}

func updateShellRCWithPrefix(profile, body, desired, journalDir string, details map[string]string, prefix string, system bool) error {
	if err := os.MkdirAll(journalDir, 0o750); err != nil {
		return apperrors.New(apperrors.E5009, "shell rc backup directory cannot be created").WithCause(err.Error())
	}
	backup, err := os.CreateTemp(journalDir, "profile-*.bak")
	if err != nil {
		return apperrors.New(apperrors.E5009, "shell rc backup cannot be created").WithCause(err.Error())
	}
	backupPath := backup.Name()
	_, writeErr := backup.WriteString(body)
	closeErr := backup.Close()
	if writeErr != nil || closeErr != nil {
		return apperrors.New(apperrors.E5009, "shell rc backup cannot be written").WithCause(fmt.Sprint(writeErr, closeErr))
	}
	details[prefix+"backup"] = backupPath
	stripped := stripShellRCBlock(body)
	updated := stripped
	if desired != "" {
		updated = strings.TrimRight(stripped, "\n") + desired
	}
	// If this is a dedicated drop-in file we own (or a file that did not exist
	// before) and stripping leaves it empty, remove it cleanly instead of leaving
	// an empty file behind.
	baseName := strings.ToLower(filepath.Base(profile))
	isDedicatedDropIn := baseName == "onemoreffmpeg.fish" || baseName == "onemoreffmpeg.sh"
	if strings.TrimSpace(updated) == "" && (details[prefix+"existed"] == "0" || isDedicatedDropIn) {
		if err := os.Remove(profile); err != nil && !errors.Is(err, os.ErrNotExist) {
			return apperrors.New(apperrors.E5009, "shell rc cannot be removed").WithCause(err.Error())
		}
		return nil
	}
	if err := ensureManagedDir(filepath.Dir(profile), system); err != nil {
		return apperrors.New(apperrors.E5009, "shell rc directory cannot be created").WithCause(err.Error())
	}
	mode := parseShellRCMode(details[prefix+"mode"])
	if err := writeFileAtomic(profile, []byte(updated), mode); err != nil {
		return apperrors.New(apperrors.E5009, "shell rc cannot be written").WithCause(err.Error())
	}
	return nil
}

func restoreShellRC(backup, profile string, existed bool, mode os.FileMode, system bool) error {
	if !existed {
		if err := os.Remove(profile); err != nil && !errors.Is(err, os.ErrNotExist) {
			return apperrors.New(apperrors.E5009, "shell rc cannot be removed").WithCause(err.Error())
		}
		return nil
	}
	// #nosec G304 -- reads journaled shell RC backup file during rollback
	content, err := os.ReadFile(backup)
	if err != nil {
		return apperrors.New(apperrors.E5009, "shell rc backup cannot be read").WithCause(err.Error())
	}
	if mode == 0 {
		mode = 0o644
	}
	if err := ensureManagedDir(filepath.Dir(profile), system); err != nil {
		return apperrors.New(apperrors.E5009, "shell rc directory cannot be created").WithCause(err.Error())
	}
	return writeFileAtomic(profile, content, mode)
}

// --- shim files -----------------------------------------------------------

func writeShim(path, target string, system bool) error {
	body := "#!/bin/sh\n" + shimMarker + "\nexec " + shellQuote(target) + " \"$@\"\n"
	if err := ensureManagedDir(filepath.Dir(path), system); err != nil {
		return apperrors.New(apperrors.E6002, "shim directory cannot be created").WithCause(err.Error())
	}
	return writeFileAtomic(path, []byte(body), 0o755)
}

// validManagedShimBody reports whether body exactly matches the shim template
// this tool produces. Only the fixed three-line template with a single quoted
// exec target is accepted.
func validManagedShimBody(body string) bool {
	prefix := "#!/bin/sh\n" + shimMarker + "\nexec "
	afterPrefix, ok := strings.CutPrefix(body, prefix)
	if !ok {
		return false
	}
	middle, ok := strings.CutSuffix(afterPrefix, " \"$@\"\n")
	if !ok {
		return false
	}
	if len(middle) < 2 || middle[0] != '\'' || middle[len(middle)-1] != '\'' {
		return false
	}
	if strings.Contains(middle, "\n") {
		return false
	}
	inner := middle[1 : len(middle)-1]
	if inner == "" {
		return false
	}
	for {
		before, rest, found := strings.Cut(inner, `'\''`)
		if strings.Contains(before, "'") || strings.Contains(before, "\x00") {
			return false
		}
		if !found {
			return true
		}
		inner = rest
	}
}

func formatWindowsShimBody(targetExe string) (string, bool) {
	if !filepath.IsAbs(targetExe) || strings.ContainsAny(targetExe, "\"\r\n&|<>%^!\x00") {
		return "", false
	}
	return "@echo off\r\n" + winShimMarker + "\r\n\"" + targetExe + "\" %*\r\n", true
}

func validManagedWindowsShimBody(body string) bool {
	normalized := strings.ReplaceAll(body, "\r\n", "\n")
	prefix := "@echo off\n" + winShimMarker + "\n\""
	after, ok := strings.CutPrefix(normalized, prefix)
	if !ok {
		return false
	}
	target, ok := strings.CutSuffix(after, "\" %*\n")
	if !ok || target == "" {
		return false
	}
	if strings.ContainsAny(target, "\"\r\n&|<>%^!\x00") {
		return false
	}
	return filepath.IsAbs(target)
}

func writeFileAtomic(path string, payload []byte, mode os.FileMode) error {
	return fsatomic.WriteFile(path, payload, mode)
}

// --- small helpers --------------------------------------------------------

func copyDetails(source map[string]string) map[string]string {
	if source == nil {
		return map[string]string{}
	}
	return maps.Clone(source)
}

func boolString(value bool) string {
	if value {
		return "1"
	}
	return "0"
}
