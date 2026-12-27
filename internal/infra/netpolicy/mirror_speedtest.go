package netpolicy

import (
	"bytes"
	"cmp"
	"compress/gzip"
	"context"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"slices"
	"strings"
	"sync"
	"time"
	"uuid"

	"github.com/andybalholm/brotli"
	"github.com/klauspost/compress/zstd"
)

const (
	maxAkamsChunksToFetch = 12
	maxAkamsChunkBytes    = 1024 * 1024
	speedTestRangeBytes   = 128 * 1024 // 128 KiB real payload probe
	defaultSpeedTestTime  = 4 * time.Second
	maxSpeedTestMirrors   = 6
)

var (
	akamsChunkPathRe = regexp.MustCompile(`/_next/static/chunks/[a-zA-Z0-9._-]+\.js`)
	akamsNodeEntryRe = regexp.MustCompile(`\{label:"(?:contribute|search)",value:"([^"]+)"\}`)
)

// readDecodedResponseBody transparently decompresses Brotli (br), Gzip, and
// Zstd HTTP response bodies while bounding decoded output to limit bytes.
// This is required because upstream CDNs such as Alibaba Cloud ESA on
// git.hiwiki.org unconditionally serve Content-Encoding: br even when a client
// does not advertise Brotli support.
func readDecodedResponseBody(resp *http.Response, limit int64) ([]byte, error) {
	if resp == nil || resp.Body == nil {
		return nil, nil
	}
	encoding := strings.ToLower(strings.TrimSpace(resp.Header.Get("Content-Encoding")))
	switch encoding {
	case "br":
		r := brotli.NewReader(resp.Body)
		return io.ReadAll(io.LimitReader(r, limit))
	case "gzip":
		gr, err := gzip.NewReader(resp.Body)
		if err != nil {
			return nil, err
		}
		defer func() { _ = gr.Close() }()
		return io.ReadAll(io.LimitReader(gr, limit))
	case "zstd":
		zr, err := zstd.NewReader(resp.Body)
		if err != nil {
			return nil, err
		}
		defer zr.Close()
		return io.ReadAll(io.LimitReader(zr, limit))
	default:
		return io.ReadAll(io.LimitReader(resp.Body, limit))
	}
}

// ExtractAkamsChunkPaths finds distinct Next.js static JS chunk paths referenced
// in the https://github.akams.cn/ HTML document.
func ExtractAkamsChunkPaths(html []byte) []string {
	matches := akamsChunkPathRe.FindAll(html, -1)
	var out []string
	for _, m := range matches {
		out = appendUnique(out, string(m))
	}
	return out
}

// ParseAkamsChunkJS extracts dynamically configured mirror hosts from a
// github.akams.cn Next.js script chunk ({label:"contribute"|"search",value:"..."}).
func ParseAkamsChunkJS(js []byte) []string {
	matches := akamsNodeEntryRe.FindAllSubmatch(js, -1)
	var out []string
	for _, m := range matches {
		if len(m) < 2 {
			continue
		}
		host := strings.TrimSpace(string(m[1]))
		if host == "" {
			continue
		}
		if !strings.Contains(host, "://") {
			host = "https://" + host
		}
		normalized := NormalizeMirrorBase(host)
		if ValidateStrictURL(normalized) != nil {
			continue
		}
		out = appendUnique(out, normalized)
	}
	return out
}

// FetchAkamsDynamicMirrors fetches mirror nodes dynamically from endpoint
// (defaults to https://github.akams.cn/). It supports both legacy JSON mirror
// list responses and the current Next.js app whose static JS chunks embed the
// community mirror directory without hardcoding chunk hashes or mirror domains.
func FetchAkamsDynamicMirrors(ctx context.Context, client *http.Client, endpoint string) ([]string, error) {
	target := strings.TrimSpace(endpoint)
	if target == "" {
		target = AkamsMirrorPageEndpoint
	}
	if err := ValidateStrictURL(target); err != nil {
		return nil, err
	}
	if client == nil {
		var closeFn func()
		client, closeFn = newProbeFallbackClient(4 * time.Second)
		defer closeFn()
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, target, nil)
	if err != nil {
		return nil, err
	}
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
	// If the endpoint returned JSON directly (legacy API or unit tests), parse it.
	trimmed := bytes.TrimSpace(body)
	if len(trimmed) > 0 && (trimmed[0] == '{' || trimmed[0] == '[') {
		return ParseAkamsMirrorList(trimmed)
	}
	// Otherwise parse Next.js chunk paths from the HTML and extract mirror entries.
	chunkPaths := ExtractAkamsChunkPaths(body)
	if len(chunkPaths) == 0 {
		return ParseAkamsChunkJS(body), nil
	}
	if len(chunkPaths) > maxAkamsChunksToFetch {
		chunkPaths = chunkPaths[:maxAkamsChunksToFetch]
	}
	baseURL, err := url.Parse(target)
	if err != nil {
		return nil, err
	}
	var (
		wg  sync.WaitGroup
		mu  sync.Mutex
		out []string
	)
	for _, cp := range chunkPaths {
		chunkURL := baseURL.ResolveReference(&url.URL{Path: cp}).String()
		if ValidateStrictURL(chunkURL) != nil {
			continue
		}
		wg.Add(1)
		go func(u string) {
			defer wg.Done()
			creq, cerr := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
			if cerr != nil {
				return
			}
			creq.Header.Set("Accept-Encoding", "br, gzip, zstd")
			cresp, cerr := client.Do(creq)
			if cerr != nil {
				return
			}
			defer cresp.Body.Close()
			if cresp.StatusCode < 200 || cresp.StatusCode >= 300 {
				return
			}
			cbody, cerr := readDecodedResponseBody(cresp, maxAkamsChunkBytes)
			if cerr != nil {
				return
			}
			nodes := ParseAkamsChunkJS(cbody)
			if len(nodes) == 0 {
				return
			}
			mu.Lock()
			for _, n := range nodes {
				out = appendUnique(out, n)
			}
			mu.Unlock()
		}(chunkURL)
	}
	wg.Wait()
	return out, nil
}

// MirrorSpeedResult holds one candidate's real-bandwidth Range probe outcome.
type MirrorSpeedResult struct {
	Candidate   string
	Host        string
	Direct      bool
	Reachable   bool
	StatusCode  int
	Latency     time.Duration
	BytesRead   int64
	BytesPerSec float64
}

// SpeedTestGitHubCandidates performs a real pre-download speed test for rawURL:
// it dynamically discovers live mirrors, filters by HEAD latency, then runs a
// concurrent 128 KiB Range GET against Direct + the fastest reachable mirrors
// to rank candidates by actual download throughput (bytes/sec), rejecting HTML
// error pages and dead proxies.
func SpeedTestGitHubCandidates(ctx context.Context, client *http.Client, rawURL, mirrorSetting string, probeTimeout time.Duration) ([]string, []MirrorSpeedResult) {
	target := strings.TrimSpace(rawURL)
	if target == "" {
		return nil, nil
	}
	if !IsGitHubDownloadURL(target) {
		return []string{target}, nil
	}
	mode := strings.ToLower(strings.TrimSpace(mirrorSetting))
	if mode == "off" || mode == "none" || mode == "direct" {
		return []string{target}, nil
	}
	if client == nil {
		var closeFn func()
		client, closeFn = newProbeFallbackClient(defaultSpeedTestTime)
		defer closeFn()
	}

	var candidates []string
	switch mode {
	case "", "auto", "fast", "gh-proxy", "proxy", "on":
		pool := getOrProbeDynamicMirrorPool(ctx, client, probeTimeout)
		candidates = append(candidates, target)
		limit := min(len(pool), maxSpeedTestMirrors)
		for i := range limit {
			candidates = appendUnique(candidates, FormatMirrorURL(pool[i], target))
		}
	default:
		// Explicit user-provided mirror URL(s) + direct.
		candidates = GitHubDownloadCandidates(target, mirrorSetting)
	}
	if len(candidates) <= 1 {
		return candidates, nil
	}

	speedTimeout := defaultSpeedTestTime
	if probeTimeout > speedTimeout {
		speedTimeout = probeTimeout
	}
	testCtx, cancel := context.WithTimeout(ctx, speedTimeout)
	defer cancel()

	results := make([]MirrorSpeedResult, len(candidates))
	var wg sync.WaitGroup
	for i, cand := range candidates {
		results[i] = MirrorSpeedResult{
			Candidate: cand,
			Host:      URLHostForDisplay(cand),
			Direct:    cand == target,
		}
		wg.Add(1)
		go func(idx int, candidateURL string) {
			defer wg.Done()
			req, err := http.NewRequestWithContext(testCtx, http.MethodGet, candidateURL, nil)
			if err != nil {
				return
			}
			req.Header.Set("Range", fmt.Sprintf("bytes=0-%d", speedTestRangeBytes-1))
			req.Header.Set("X-OMF-Probe-ID", uuid.New().String())

			start := time.Now()
			resp, err := client.Do(req)
			if err != nil {
				return
			}
			defer resp.Body.Close()
			results[idx].StatusCode = resp.StatusCode
			if resp.StatusCode != http.StatusOK && resp.StatusCode != http.StatusPartialContent {
				return
			}
			ct := strings.ToLower(resp.Header.Get("Content-Type"))
			if strings.Contains(ct, "text/html") {
				return
			}
			buf, err := io.ReadAll(io.LimitReader(resp.Body, speedTestRangeBytes))
			dur := time.Since(start)
			if err != nil && len(buf) == 0 {
				return
			}
			if len(buf) == 0 || bytes.HasPrefix(bytes.TrimSpace(buf), []byte("<")) {
				return
			}
			results[idx].Reachable = true
			results[idx].Latency = dur
			results[idx].BytesRead = int64(len(buf))
			if dur > 0 {
				results[idx].BytesPerSec = float64(len(buf)) / dur.Seconds()
			}
		}(i, cand)
	}
	wg.Wait()

	slices.SortFunc(results, func(a, b MirrorSpeedResult) int {
		if a.Reachable != b.Reachable {
			if a.Reachable {
				return -1
			}
			return 1
		}
		if a.Reachable && a.BytesPerSec != b.BytesPerSec {
			return cmp.Compare(b.BytesPerSec, a.BytesPerSec) // highest throughput first
		}
		return cmp.Compare(a.Latency, b.Latency)
	})

	ordered := make([]string, 0, len(results))
	for _, r := range results {
		ordered = appendUnique(ordered, r.Candidate)
	}
	return ordered, results
}
