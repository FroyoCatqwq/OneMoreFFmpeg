package capabilities

import (
	"bufio"
	"cmp"
	"regexp"
	"slices"
	"strings"

	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/core/model"
	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/infra/simd"
)

var (
	flagPattern         = regexp.MustCompile(`^[A-Za-z.]{1,8}$`)
	versionPattern      = regexp.MustCompile(`(?im)^(?:ffmpeg|ffprobe|ffplay)\s+version\s+(\S+)`)
	helpMissPattern     = regexp.MustCompile(`^(?:Codec '[^']+' is not recognized by FFmpeg\.|Codec '[^']+' is known to FFmpeg, but no (?:decoders?|encoders?) for it (?:is|are) available\.|Unknown (?:filter|format|decoder|encoder|bitstream filter|protocol) '[^']+'\.|No help available for )`)
	helpAVOptionDashRe  = regexp.MustCompile(`^(\s+)(-[A-Za-z0-9._+-]+)\s+(?:(<[^>]+>|\[\s*<[^>]+>\s*\])\s*)?([A-Za-z.]{4,12})(?:\s+(.*))?$`)
	helpAVOptionBareRe  = regexp.MustCompile(`^(\s+)([A-Za-z0-9][A-Za-z0-9._+-]*)\s+(<[^>]+>|\[\s*<[^>]+>\s*\])\s*([A-Za-z.]{4,12})(?:\s+(.*))?$`)
	helpEnumValueNumRe  = regexp.MustCompile(`^(\s+)([A-Za-z0-9._+:-]+)\s+(-?(?:0x[0-9A-Fa-f]+|\d+(?:\.\d+)?))\s+([A-Za-z.]{4,12})(?:\s+(.*))?$`)
	helpEnumValueFlagRe = regexp.MustCompile(`^(\s+)([A-Za-z0-9._+:-]+)\s+([A-Za-z.]{4,12})(?:\s+(.*))?$`)
	helpCLIOptionLineRe = regexp.MustCompile(`^(-[A-Za-z0-9._+?-]+(?:\[:<[^>]+>\]|\[:[A-Za-z0-9_]+\])?)(?:\s+(<[^>]*>|[^\s]+))?\s{2,}(.+)$`)
	helpOptionRangeRe   = regexp.MustCompile(`\(from\s+([^\s)]+)\s+to\s+([^\s)]+)\)`)
	helpOptionDefaultRe = regexp.MustCompile(`\(default\s+([^)]+)\)`)
)

func parseVersion(raw string) model.VersionInfo {
	info := model.VersionInfo{Raw: raw}
	if match := versionPattern.FindStringSubmatch(raw); len(match) >= 2 {
		info.Version = match[1]
	}
	for line := range strings.SplitSeq(raw, "\n") {
		trimmed := strings.TrimSpace(line)
		if strings.HasPrefix(strings.ToLower(trimmed), "configuration:") {
			info.Configuration = strings.TrimSpace(trimmed[len("configuration:"):])
			break
		}
	}
	return info
}

func parseLicense(primary, fallback string) model.LicenseInfo {
	raw := primary
	if strings.TrimSpace(raw) == "" {
		raw = fallback
	}
	info := model.LicenseInfo{Raw: raw}
	for line := range strings.SplitSeq(raw, "\n") {
		trimmed := strings.TrimSpace(line)
		if trimmed == "" || isBannerLine(trimmed) {
			continue
		}
		info.Summary = trimmed
		break
	}
	return info
}

// isBannerLine keeps a leaked build banner from being reported as the license.
func isBannerLine(line string) bool {
	lower := strings.ToLower(line)
	for _, prefix := range []string{"ffmpeg version ", "ffprobe version ", "ffplay version ", "built with ", "configuration:", "libav", "libsw", "libpostproc"} {
		if strings.HasPrefix(lower, prefix) {
			return true
		}
	}
	return false
}

// helpTopicMissing reports whether FFmpeg answered a help topic with a
// "not found" message instead of help text. FFmpeg exits 0 in that case and
// has written the diagnostic to stdout or stderr depending on version.
func helpTopicMissing(stdout, stderr string) bool {
	if firstContentLineMatches(stdout) || firstContentLineMatches(stderr) {
		return true
	}
	// A successful help command always prints something; empty stdout means
	// the topic produced no help at all.
	return strings.TrimSpace(stdout) == ""
}

func firstContentLineMatches(raw string) bool {
	// Scan every non-empty line, not just the first: a version banner printed
	// before "Unknown filter ..." must not hide the diagnostic (some FFmpeg
	// builds emit both, and exit 0).
	for line := range strings.SplitSeq(raw, "\n") {
		trimmed := strings.TrimSpace(line)
		if trimmed == "" {
			continue
		}
		if helpMissPattern.MatchString(trimmed) {
			return true
		}
	}
	return false
}

func parseBuildConf(raw string) ([]model.CapabilityEntry, int) {
	entries := make([]model.CapabilityEntry, 0, simd.CountByteString(raw, '\n')+1)
	unknown := 0
	scanner := newScanner(raw)
	for scanner.Scan() {
		rawLine := strings.TrimRight(scanner.Text(), "\r")
		line := strings.TrimSpace(rawLine)
		if line == "" || isBannerLine(line) {
			continue
		}
		if strings.EqualFold(line, "configuration:") {
			continue
		}
		indent := rawLine[:len(rawLine)-len(strings.TrimLeft(rawLine, " \t"))]
		// FFmpeg -buildconf usually emits one --flag per line, but some builds
		// pack multiple flags on one line (e.g. --pkg-config=pkg-config --cross-prefix=...)
		// and quote values containing spaces (e.g. --extra-libs='-lgomp -ldl').
		// Tokenize shell-style so quoted values stay intact and each flag gets
		// its own clean raw line without duplication under --raw.
		for _, field := range splitBuildConfTokens(line) {
			if !strings.HasPrefix(field, "-") {
				continue
			}
			name, desc, hasEq := strings.Cut(field, "=")
			if hasEq {
				desc = unquoteBuildConfValue(desc)
			}
			entries = append(entries, model.CapabilityEntry{
				Name:        name,
				Description: desc,
				Raw:         indent + field,
			})
		}
	}
	if scanner.Err() != nil {
		unknown++
	}
	return normalizeEntries(entries), unknown
}

// splitBuildConfTokens splits a buildconf line on unquoted ASCII whitespace
// while preserving single-quoted, double-quoted, and backslash-escaped spans
// inside a single token (for example: --extra-libs='-lgomp -ldl').
func splitBuildConfTokens(line string) []string {
	var tokens []string
	var buf strings.Builder
	inSingle := false
	inDouble := false
	escaped := false

	for i := 0; i < len(line); i++ {
		ch := line[i]
		switch {
		case inSingle:
			buf.WriteByte(ch)
			if ch == '\'' {
				inSingle = false
			}
		case inDouble:
			buf.WriteByte(ch)
			if escaped {
				escaped = false
			} else if ch == '\\' {
				escaped = true
			} else if ch == '"' {
				inDouble = false
			}
		default:
			if escaped {
				buf.WriteByte(ch)
				escaped = false
				continue
			}
			switch ch {
			case '\\':
				buf.WriteByte(ch)
				escaped = true
			case '\'':
				buf.WriteByte(ch)
				inSingle = true
			case '"':
				buf.WriteByte(ch)
				inDouble = true
			case ' ', '\t', '\r':
				if buf.Len() > 0 {
					tokens = append(tokens, buf.String())
					buf.Reset()
				}
			default:
				buf.WriteByte(ch)
			}
		}
	}
	if buf.Len() > 0 {
		tokens = append(tokens, buf.String())
	}
	return tokens
}

// unquoteBuildConfValue removes matching outer single or double quotes from a
// buildconf flag value (e.g. "'-lgomp -ldl'" -> "-lgomp -ldl") while leaving
// embedded quotes (e.g. -DMSG="hi") untouched.
func unquoteBuildConfValue(val string) string {
	if len(val) < 2 {
		return val
	}
	if val[0] == '\'' && val[len(val)-1] == '\'' {
		inner := val[1 : len(val)-1]
		if !strings.ContainsRune(inner, '\'') {
			return inner
		}
		return val
	}
	if val[0] == '"' && val[len(val)-1] == '"' {
		inner := val[1 : len(val)-1]
		var out strings.Builder
		out.Grow(len(inner))
		escaped := false
		for i := 0; i < len(inner); i++ {
			ch := inner[i]
			if escaped {
				if ch != '"' && ch != '\\' {
					out.WriteByte('\\')
				}
				out.WriteByte(ch)
				escaped = false
				continue
			}
			if ch == '\\' {
				escaped = true
				continue
			}
			if ch == '"' {
				return val
			}
			out.WriteByte(ch)
		}
		if escaped {
			return val
		}
		return out.String()
	}
	return val
}

func newScanner(raw string) *bufio.Scanner {
	scanner := bufio.NewScanner(strings.NewReader(raw))
	scanner.Buffer(make([]byte, 64*1024), 8*1024*1024)
	return scanner
}

func skipCapabilityLine(line string) bool {
	if line == "" || isBannerLine(line) {
		return true
	}
	lower := strings.ToLower(line)
	if strings.HasSuffix(line, ":") {
		return true
	}
	if strings.HasPrefix(line, "--") {
		return true
	}
	if strings.Contains(line, " = ") {
		return true
	}
	if strings.HasPrefix(lower, "configuration:") {
		return true
	}
	if lower == "name depth" || lower == "name description" || lower == "name decomposition" {
		return true
	}
	if strings.HasPrefix(lower, "name ") && (strings.Contains(lower, "description") || strings.Contains(lower, "depth") || strings.Contains(lower, "decomposition")) {
		return true
	}
	if lower == "input:" || lower == "output:" || lower == "supported:" {
		return true
	}
	return false
}

func normalizeEntries(entries []model.CapabilityEntry) []model.CapabilityEntry {
	out := slices.Clone(entries)
	slices.SortStableFunc(out, func(a, b model.CapabilityEntry) int {
		return cmp.Or(
			cmp.Compare(a.Name, b.Name),
			cmp.Compare(a.Flags, b.Flags),
			cmp.Compare(a.Description, b.Description),
		)
	})
	return slices.CompactFunc(out, func(a, b model.CapabilityEntry) bool {
		return a.Name == b.Name && a.Flags == b.Flags && a.Description == b.Description
	})
}
