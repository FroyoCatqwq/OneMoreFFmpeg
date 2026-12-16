package capabilities

import (
	"cmp"
	"path/filepath"
	"slices"
	"strings"
	"unicode"

	"mvdan.cc/sh/v3/shell"
)

// tokenizeFFmpegCommand splits a raw FFmpeg command string into CLI tokens
// using mvdan.cc/sh/v3/shell.Fields (with env expansion disabled), while
// preserving Windows drive/UNC backslashes (e.g. D:\Videos\a.mp4 or
// \\server\share\file.flac) outside single quotes.
func tokenizeFFmpegCommand(raw string) ([]string, error) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return nil, nil
	}
	// Normalize multi-line shell continuations (`\` + newline).
	normalized := strings.ReplaceAll(trimmed, "\\\r\n", " ")
	normalized = strings.ReplaceAll(normalized, "\\\n", " ")
	prepared := escapeWindowsPathBackslashes(normalized)

	tokens, err := shell.Fields(prepared, func(string) string { return "" })
	if err != nil {
		return nil, err
	}
	return tokens, nil
}

// escapeWindowsPathBackslashes doubles backslashes that belong to Windows drive
// paths (`C:\...`) or UNC paths (`\\server\share\...`) when outside single
// quotes so POSIX shell tokenization preserves them verbatim.
func escapeWindowsPathBackslashes(s string) string {
	var out strings.Builder
	out.Grow(len(s) + 16)
	var quote rune
	inWinPath := false

	runes := []rune(s)
	for i := 0; i < len(runes); i++ {
		r := runes[i]
		if quote == '\'' {
			out.WriteRune(r)
			if r == '\'' {
				quote = 0
			}
			continue
		}
		if quote == '"' {
			if !inWinPath && isWinPathStart(runes, i) {
				inWinPath = true
			}
			if r == '"' {
				quote = 0
				inWinPath = false
				out.WriteRune(r)
				continue
			}
			if r == '\\' && inWinPath {
				out.WriteString(`\\`)
				continue
			}
			out.WriteRune(r)
			continue
		}

		// Unquoted context.
		if r == '\'' || r == '"' {
			quote = r
			inWinPath = false
			out.WriteRune(r)
			continue
		}
		if unicode.IsSpace(r) {
			inWinPath = false
			out.WriteRune(r)
			continue
		}
		if !inWinPath && isWinPathStart(runes, i) {
			inWinPath = true
		}
		if r == '\\' && inWinPath {
			out.WriteString(`\\`)
			continue
		}
		out.WriteRune(r)
	}
	return out.String()
}

func isWinPathStart(runes []rune, i int) bool {
	// Drive letter path: e.g. C:\ or I:\
	if i+2 < len(runes) &&
		((runes[i] >= 'A' && runes[i] <= 'Z') || (runes[i] >= 'a' && runes[i] <= 'z')) &&
		runes[i+1] == ':' && runes[i+2] == '\\' {
		if i == 0 || unicode.IsSpace(runes[i-1]) || runes[i-1] == '"' || runes[i-1] == '=' {
			return true
		}
	}
	// UNC path: \\server\share
	if i+1 < len(runes) && runes[i] == '\\' && runes[i+1] == '\\' {
		if i == 0 || unicode.IsSpace(runes[i-1]) || runes[i-1] == '"' || runes[i-1] == '=' {
			return true
		}
	}
	return false
}

// stripLeadingFFmpegBinary strips an optional leading `ffmpeg` / `ffmpeg.exe`
// executable token and reports whether one was present.
func stripLeadingFFmpegBinary(tokens []string) ([]string, bool) {
	if len(tokens) == 0 {
		return tokens, false
	}
	base := strings.ToLower(filepath.Base(strings.ReplaceAll(tokens[0], `\`, `/`)))
	if base == "ffmpeg" || base == "ffmpeg.exe" {
		return tokens[1:], true
	}
	return tokens, false
}

// closestMatches returns up to maxResults strings from pool with the smallest
// case-insensitive Levenshtein distance to query (within a sensible edit bound).
func closestMatches(query string, pool []string, maxResults int) []string {
	q := strings.ToLower(strings.TrimSpace(query))
	if q == "" || len(pool) == 0 || maxResults <= 0 {
		return nil
	}
	maxDist := max(2, len(q)/3+1)
	if len(q) <= 3 {
		maxDist = 1
	}

	type scored struct {
		val   string
		dist  int
		bonus int
	}
	var matches []scored
	seen := make(map[string]struct{}, len(pool))
	for _, cand := range pool {
		lc := strings.ToLower(strings.TrimSpace(cand))
		if lc == "" || lc == q {
			continue
		}
		if _, dup := seen[lc]; dup {
			continue
		}
		seen[lc] = struct{}{}
		d := levenshteinDistance(q, lc)
		if d > maxDist {
			// Also allow prefix/substring matches for longer component names (e.g. "x264" -> "libx264").
			if len(q) >= 3 && (strings.Contains(lc, q) || strings.HasPrefix(lc, q)) {
				d = maxDist
			} else {
				continue
			}
		}
		bonus := 0
		if strings.HasPrefix(lc, q) || strings.Contains(lc, q) {
			bonus = -1
		}
		matches = append(matches, scored{val: cand, dist: d, bonus: bonus})
	}
	slices.SortFunc(matches, func(a, b scored) int {
		if c := cmp.Compare(a.dist+a.bonus, b.dist+b.bonus); c != 0 {
			return c
		}
		if c := cmp.Compare(a.dist, b.dist); c != 0 {
			return c
		}
		return cmp.Compare(a.val, b.val)
	})
	if len(matches) > maxResults {
		matches = matches[:maxResults]
	}
	out := make([]string, len(matches))
	for i, m := range matches {
		out[i] = m.val
	}
	return out
}

func levenshteinDistance(a, b string) int {
	ra, rb := []rune(a), []rune(b)
	la, lb := len(ra), len(rb)
	if la == 0 {
		return lb
	}
	if lb == 0 {
		return la
	}
	prev := make([]int, lb+1)
	curr := make([]int, lb+1)
	for j := range lb + 1 {
		prev[j] = j
	}
	for i := 1; i <= la; i++ {
		curr[0] = i
		for j := 1; j <= lb; j++ {
			cost := 1
			if ra[i-1] == rb[j-1] {
				cost = 0
			}
			curr[j] = min(
				prev[j]+1,
				min(curr[j-1]+1, prev[j-1]+cost),
			)
		}
		prev, curr = curr, prev
	}
	return prev[lb]
}

// formatSuggestedFFmpegCommand joins tokens with minimal shell quoting so the
// suggested command is readable and copy-pasteable across shells.
func formatSuggestedFFmpegCommand(hadBinary bool, tokens []string) string {
	if len(tokens) == 0 {
		return ""
	}
	parts := make([]string, 0, len(tokens)+1)
	if hadBinary {
		parts = append(parts, "ffmpeg")
	}
	for _, tok := range tokens {
		if strings.ContainsAny(tok, " \t;\"'") {
			parts = append(parts, `"`+strings.ReplaceAll(tok, `"`, `\"`)+`"`)
		} else {
			parts = append(parts, tok)
		}
	}
	return strings.Join(parts, " ")
}
