package netpolicy

import (
	"net/url"
	"slices"
	"strings"

	apperrors "github.com/FroyoCatqwq/OneMoreFFmpeg/internal/core/errors"
)

// DefaultGitHubMirrors holds the minimal offline bootstrap fallback used ONLY
// when live mirror discovery (git.hiwiki.org / api.akams.cn) is unreachable or
// bypassed in offline unit tests. Production downloads dynamically discover and
// latency-rank mirrors on the user's current network via ResolveDynamicGitHubCandidates.
// Every downloaded artifact is still verified end-to-end against its pinned
// SHA-256 digest; mirrors never receive API tokens.
var DefaultGitHubMirrors = []string{
	"https://gh-proxy.com",
	"https://gh-proxy.org",
}

// ValidateGitHubMirror checks a github_mirror setting.
// Allowed values:
//   - "", "auto": try direct URL first, fall back to DefaultGitHubMirrors on failure
//   - "fast": concurrently probe DefaultGitHubMirrors by latency and try fastest mirror first
//   - "gh-proxy", "proxy", "on": try DefaultGitHubMirrors first, fall back to direct
//   - "off", "none", "direct": direct URL only (disable mirror acceleration)
//   - one or more comma-separated strict URLs (https://, or loopback http:// for tests)
func ValidateGitHubMirror(raw string) error {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return nil
	}
	switch strings.ToLower(trimmed) {
	case "auto", "fast", "off", "none", "direct", "gh-proxy", "proxy", "on":
		return nil
	}
	count := 0
	for part := range strings.SplitSeq(trimmed, ",") {
		item := strings.TrimSpace(part)
		if item == "" {
			continue
		}
		if err := ValidateStrictURL(item); err != nil {
			return apperrors.New(apperrors.E7005, "github_mirror must be auto, fast, gh-proxy, off, or comma-separated https:// URLs")
		}
		count++
	}
	if count == 0 {
		return apperrors.New(apperrors.E7005, "github_mirror must not be empty")
	}
	return nil
}

// IsGitHubDownloadURL reports whether rawURL points to a public GitHub file
// download host eligible for gh-proxy prefix acceleration. API endpoints such
// as api.github.com and private/custom hosts are intentionally excluded.
func IsGitHubDownloadURL(rawURL string) bool {
	parsed, err := parseBaseURL(rawURL)
	if err != nil {
		return false
	}
	if !strings.EqualFold(parsed.Scheme, "https") {
		return false
	}
	switch strings.ToLower(parsed.Hostname()) {
	case "github.com",
		"raw.githubusercontent.com",
		"objects.githubusercontent.com",
		"release-assets.githubusercontent.com",
		"codeload.github.com":
		return true
	default:
		return false
	}
}

// NormalizeMirrorBase normalizes a gh-proxy mirror base URL using Go 1.27's
// (*net/url.URL).Clone(), stripping query strings, fragments, and trailing slashes
// so prefixing never produces malformed paths like ".../go/xxx/https://...".
func NormalizeMirrorBase(mirrorBase string) string {
	trimmed := strings.TrimSpace(mirrorBase)
	if trimmed == "" {
		return ""
	}
	parsed, err := url.Parse(trimmed)
	if err != nil || parsed == nil || parsed.Scheme == "" || parsed.Host == "" {
		return strings.TrimRight(trimmed, "/")
	}
	cloned := parsed.Clone()
	cloned.RawQuery = ""
	cloned.Fragment = ""
	cloned.RawFragment = ""
	cloned.Path = strings.TrimRight(cloned.Path, "/")
	cloned.RawPath = ""
	return strings.TrimRight(cloned.String(), "/")
}

// FormatMirrorURL prefixes targetURL with a gh-proxy style reverse-proxy base.
func FormatMirrorURL(mirrorBase, targetURL string) string {
	base := NormalizeMirrorBase(mirrorBase)
	target := strings.TrimSpace(targetURL)
	if base == "" {
		return target
	}
	return base + "/" + target
}

// GitHubDownloadCandidates returns the ordered list of download URLs to try
// for rawURL according to mirrorSetting. Non-GitHub URLs are returned as-is.
func GitHubDownloadCandidates(rawURL, mirrorSetting string) []string {
	return githubDownloadCandidatesWithDefaults(rawURL, mirrorSetting, DefaultGitHubMirrors)
}

func githubDownloadCandidatesWithDefaults(rawURL, mirrorSetting string, defaults []string) []string {
	target := strings.TrimSpace(rawURL)
	if target == "" {
		return nil
	}
	if !IsGitHubDownloadURL(target) {
		return []string{target}
	}
	mode := strings.TrimSpace(mirrorSetting)
	lower := strings.ToLower(mode)
	switch lower {
	case "off", "none", "direct":
		return []string{target}
	case "", "auto":
		out := []string{target}
		for _, m := range defaults {
			out = appendUnique(out, FormatMirrorURL(m, target))
		}
		return out
	case "fast", "gh-proxy", "proxy", "on":
		var out []string
		for _, m := range defaults {
			out = appendUnique(out, FormatMirrorURL(m, target))
		}
		return appendUnique(out, target)
	default:
		var out []string
		for part := range strings.SplitSeq(mode, ",") {
			item := strings.TrimSpace(part)
			if item == "" {
				continue
			}
			if ValidateStrictURL(item) != nil {
				continue
			}
			out = appendUnique(out, FormatMirrorURL(item, target))
		}
		return appendUnique(out, target)
	}
}

// URLHostForDisplay extracts scheme+host from rawURL for concise user-facing
// fallback warnings without leaking query parameters or credentials.
func URLHostForDisplay(rawURL string) string {
	parsed, err := url.Parse(strings.TrimSpace(rawURL))
	if err != nil || parsed == nil || parsed.Host == "" {
		return "remote"
	}
	return parsed.Host
}

func appendUnique(items []string, value string) []string {
	if value == "" || slices.Contains(items, value) {
		return items
	}
	return append(items, value)
}
