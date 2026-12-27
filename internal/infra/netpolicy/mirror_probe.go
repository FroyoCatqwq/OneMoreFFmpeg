package netpolicy

import (
	"cmp"
	"context"
	jsonv2 "encoding/json/v2"
	"net/http"
	"regexp"
	"slices"
	"strings"
	"sync"
	"time"
	"uuid"
)

const (
	// HiwikiMirrorPageEndpoint is the community live GitHub mirror directory page.
	HiwikiMirrorPageEndpoint = "https://git.hiwiki.org/zh-CN/mirrors"
	// AkamsMirrorPageEndpoint is the live Next.js mirror directory hosted at
	// https://github.akams.cn/ whose script chunks carry the dynamic node list.
	AkamsMirrorPageEndpoint = "https://github.akams.cn/"
	// AkamsMirrorListEndpoint is retained as an alias for AkamsMirrorPageEndpoint
	// for backwards compatibility with callers referencing the constant name.
	AkamsMirrorListEndpoint = AkamsMirrorPageEndpoint

	defaultMirrorProbeTimeout = 1500 * time.Millisecond
	mirrorPoolCacheTTL        = 10 * time.Minute
	maxDirectoryBytes         = 512 * 1024
	maxProbeConcurrency       = 16
	maxRankedMirrors          = 8
)

var hiwikiProxyNodeKeysRe = regexp.MustCompile(`proxyNodeKeys\s*:\s*(\[[^\]]+\])`)

var (
	mirrorPoolMu      sync.Mutex
	mirrorPoolCached  []string
	mirrorPoolExpires time.Time
)

// ParseHiwikiMirrorPage extracts the embedded proxyNodeKeys host list from
// https://git.hiwiki.org/zh-CN/mirrors HTML using Go 1.27's encoding/json/v2,
// validates each host, and returns normalized HTTPS mirror base URLs.
func ParseHiwikiMirrorPage(html []byte) ([]string, error) {
	match := hiwikiProxyNodeKeysRe.FindSubmatch(html)
	if len(match) < 2 {
		return nil, nil
	}
	var hosts []string
	if err := jsonv2.Unmarshal(match[1], &hosts); err != nil {
		return nil, err
	}
	var out []string
	for _, raw := range hosts {
		item := strings.TrimSpace(raw)
		if item == "" {
			continue
		}
		if !strings.Contains(item, "://") {
			item = "https://" + item
		}
		normalized := NormalizeMirrorBase(item)
		if ValidateStrictURL(normalized) != nil {
			continue
		}
		out = appendUnique(out, normalized)
	}
	return out, nil
}

func newProbeFallbackClient(timeout time.Duration) (*http.Client, func()) {
	tr, err := NewTransport(timeout, "")
	if err != nil {
		tr = &http.Transport{Proxy: ProxyFromEnvironment}
	}
	cl := &http.Client{Timeout: timeout, Transport: tr}
	return cl, cl.CloseIdleConnections
}

// DiscoverDynamicGitHubMirrors concurrently fetches live mirror directories
// (git.hiwiki.org and api.akams.cn) without hardcoding mirror nodes, returning
// the merged, validated, deduplicated pool for real-time latency probing.
func DiscoverDynamicGitHubMirrors(ctx context.Context, client *http.Client) []string {
	if client == nil {
		var closeFn func()
		client, closeFn = newProbeFallbackClient(4 * time.Second)
		defer closeFn()
	}
	var (
		wg         sync.WaitGroup
		mu         sync.Mutex
		discovered []string
	)
	addAll := func(items []string) {
		mu.Lock()
		defer mu.Unlock()
		for _, item := range items {
			discovered = appendUnique(discovered, item)
		}
	}

	wg.Add(2)
	go func() {
		defer wg.Done()
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, HiwikiMirrorPageEndpoint, nil)
		if err != nil {
			return
		}
		req.Header.Set("Accept-Encoding", "br, gzip, zstd")
		req.Header.Set("X-OMF-Probe-ID", uuid.New().String())
		resp, err := client.Do(req)
		if err != nil {
			return
		}
		defer resp.Body.Close()
		if resp.StatusCode < 200 || resp.StatusCode >= 300 {
			return
		}
		body, err := readDecodedResponseBody(resp, maxDirectoryBytes)
		if err != nil {
			return
		}
		if mirrors, err := ParseHiwikiMirrorPage(body); err == nil {
			addAll(mirrors)
		}
	}()

	go func() {
		defer wg.Done()
		if mirrors, err := FetchAkamsDynamicMirrors(ctx, client, AkamsMirrorPageEndpoint); err == nil {
			addAll(mirrors)
		}
	}()

	wg.Wait()
	return discovered
}

// ResetMirrorPoolCache clears the in-memory probed mirror pool (primarily for tests).
func ResetMirrorPoolCache() {
	mirrorPoolMu.Lock()
	defer mirrorPoolMu.Unlock()
	mirrorPoolCached = nil
	mirrorPoolExpires = time.Time{}
}

type akamsEntry struct {
	URL    string `json:"url"`
	Host   string `json:"host"`
	Server string `json:"server"`
}

type akamsEnvelope struct {
	Data    []akamsEntry `json:"data"`
	Mirrors []string     `json:"mirrors"`
}

// ParseAkamsMirrorList decodes a dynamic mirror list JSON payload (such as the
// response from https://api.akams.cn/github) using Go 1.27's strict
// encoding/json/v2 (which rejects invalid UTF-8 and duplicate object keys),
// validates every candidate via ValidateStrictURL, and returns deduplicated
// normalized mirror base URLs.
func ParseAkamsMirrorList(payload []byte) ([]string, error) {
	trimmed := strings.TrimSpace(string(payload))
	if trimmed == "" {
		return nil, nil
	}

	var rawCandidates []string
	if strings.HasPrefix(trimmed, "[") {
		var list []string
		if err := jsonv2.Unmarshal(payload, &list); err != nil {
			var entries []akamsEntry
			if err2 := jsonv2.Unmarshal(payload, &entries); err2 != nil {
				return nil, err
			}
			for _, e := range entries {
				rawCandidates = append(rawCandidates, firstNonEmpty(e.URL, e.Host, e.Server))
			}
		} else {
			rawCandidates = list
		}
	} else {
		var env akamsEnvelope
		if err := jsonv2.Unmarshal(payload, &env); err != nil {
			return nil, err
		}
		rawCandidates = append(rawCandidates, env.Mirrors...)
		for _, e := range env.Data {
			rawCandidates = append(rawCandidates, firstNonEmpty(e.URL, e.Host, e.Server))
		}
	}

	var out []string
	for _, raw := range rawCandidates {
		item := strings.TrimSpace(raw)
		if item == "" {
			continue
		}
		if !strings.Contains(item, "://") {
			item = "https://" + item
		}
		// Strip accidental embedded target suffixes (e.g., ".../https://github.com/...")
		// using Go 1.27's strings.CutLast before validating the mirror origin.
		if prefix, _, found := strings.CutLast(item, "/https://"); found && prefix != "" {
			item = prefix
		}
		normalized := NormalizeMirrorBase(item)
		if ValidateStrictURL(normalized) != nil {
			continue
		}
		out = appendUnique(out, normalized)
	}
	return out, nil
}

// FetchDynamicGitHubMirrors fetches and strictly parses a dynamic mirror list
// from endpoint (defaults to AkamsMirrorListEndpoint when empty).
func FetchDynamicGitHubMirrors(ctx context.Context, client *http.Client, endpoint string) ([]string, error) {
	target := strings.TrimSpace(endpoint)
	if target == "" {
		target = AkamsMirrorListEndpoint
	}
	if err := ValidateStrictURL(target); err != nil {
		return nil, err
	}
	if client == nil {
		var closeFn func()
		client, closeFn = newProbeFallbackClient(3 * time.Second)
		defer closeFn()
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, target, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Accept", "application/json")
	req.Header.Set("Accept-Encoding", "br, gzip, zstd")
	req.Header.Set("X-OMF-Probe-ID", uuid.New().String())

	resp, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, nil
	}
	body, err := readDecodedResponseBody(resp, maxDirectoryBytes)
	if err != nil {
		return nil, err
	}
	return ParseAkamsMirrorList(body)
}

type mirrorProbeResult struct {
	mirror    string
	reachable bool
	latency   time.Duration
	index     int
}

// RankGitHubMirrors concurrently probes mirrors with HTTP HEAD requests and
// returns them ordered with reachable lowest-latency mirrors first, followed
// by any unreached mirrors in their original fallback order.
func RankGitHubMirrors(ctx context.Context, client *http.Client, mirrors []string, probeTimeout time.Duration) []string {
	if len(mirrors) <= 1 {
		return slices.Clone(mirrors)
	}
	if probeTimeout <= 0 {
		probeTimeout = defaultMirrorProbeTimeout
	}
	if client == nil {
		var closeFn func()
		client, closeFn = newProbeFallbackClient(probeTimeout)
		defer closeFn()
	}

	probeCtx, cancel := context.WithTimeout(ctx, probeTimeout)
	defer cancel()

	results := make([]mirrorProbeResult, len(mirrors))
	sem := make(chan struct{}, maxProbeConcurrency)
	var wg sync.WaitGroup
	for i, m := range mirrors {
		results[i] = mirrorProbeResult{mirror: m, index: i}
		wg.Add(1)
		go func(idx int, mirrorBase string) {
			defer wg.Done()
			select {
			case sem <- struct{}{}:
				defer func() { <-sem }()
			case <-probeCtx.Done():
				return
			}
			start := time.Now()
			req, err := http.NewRequestWithContext(probeCtx, http.MethodHead, NormalizeMirrorBase(mirrorBase)+"/", nil)
			if err != nil {
				return
			}
			req.Header.Set("X-OMF-Probe-ID", uuid.New().String())
			resp, err := client.Do(req)
			if err != nil {
				return
			}
			_ = resp.Body.Close()
			if (resp.StatusCode >= 200 && resp.StatusCode < 400) || resp.StatusCode == http.StatusMethodNotAllowed {
				results[idx].reachable = true
				results[idx].latency = time.Since(start)
			}
		}(i, m)
	}
	wg.Wait()

	slices.SortFunc(results, func(a, b mirrorProbeResult) int {
		if a.reachable != b.reachable {
			if a.reachable {
				return -1
			}
			return 1
		}
		if a.reachable && a.latency != b.latency {
			return cmp.Compare(a.latency, b.latency)
		}
		return cmp.Compare(a.index, b.index)
	})

	ranked := make([]string, 0, len(results))
	for _, r := range results {
		ranked = appendUnique(ranked, r.mirror)
	}
	return ranked
}

// ResolveDynamicGitHubCandidates dynamically discovers live GitHub mirrors,
// probes them concurrently on the user's current network (respecting proxy
// settings via client), caches the fastest reachable pool for 10 minutes, and
// builds the ordered candidate list without relying on a hardcoded mirror list.
func ResolveDynamicGitHubCandidates(ctx context.Context, client *http.Client, rawURL, mirrorSetting string, probeTimeout time.Duration) []string {
	if !IsGitHubDownloadURL(rawURL) {
		return GitHubDownloadCandidates(rawURL, mirrorSetting)
	}
	mode := strings.ToLower(strings.TrimSpace(mirrorSetting))
	switch mode {
	case "off", "none", "direct":
		return GitHubDownloadCandidates(rawURL, mirrorSetting)
	case "", "auto", "fast", "gh-proxy", "proxy", "on":
		pool := getOrProbeDynamicMirrorPool(ctx, client, probeTimeout)
		if len(pool) == 0 {
			pool = DefaultGitHubMirrors
		}
		return githubDownloadCandidatesWithDefaults(rawURL, mirrorSetting, pool)
	default:
		// Explicit user-provided mirror URL(s).
		return GitHubDownloadCandidates(rawURL, mirrorSetting)
	}
}

func getOrProbeDynamicMirrorPool(ctx context.Context, client *http.Client, probeTimeout time.Duration) []string {
	mirrorPoolMu.Lock()
	if len(mirrorPoolCached) > 0 && time.Now().Before(mirrorPoolExpires) {
		out := slices.Clone(mirrorPoolCached)
		mirrorPoolMu.Unlock()
		return out
	}
	mirrorPoolMu.Unlock()

	discovered := DiscoverDynamicGitHubMirrors(ctx, client)
	if len(discovered) == 0 {
		return nil
	}
	ranked := RankGitHubMirrors(ctx, client, discovered, probeTimeout)
	if len(ranked) > maxRankedMirrors {
		ranked = ranked[:maxRankedMirrors]
	}

	mirrorPoolMu.Lock()
	mirrorPoolCached = slices.Clone(ranked)
	mirrorPoolExpires = time.Now().Add(mirrorPoolCacheTTL)
	mirrorPoolMu.Unlock()
	return ranked
}

// SelectFastestGitHubCandidates is retained as a convenience wrapper over
// ResolveDynamicGitHubCandidates.
func SelectFastestGitHubCandidates(ctx context.Context, client *http.Client, rawURL, mirrorSetting string, probeTimeout time.Duration) []string {
	return ResolveDynamicGitHubCandidates(ctx, client, rawURL, mirrorSetting, probeTimeout)
}

func firstNonEmpty(values ...string) string {
	for _, v := range values {
		if s := strings.TrimSpace(v); s != "" {
			return s
		}
	}
	return ""
}
