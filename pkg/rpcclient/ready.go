package rpcclient

import (
	"bytes"
	"context"
	jsonv2 "encoding/json/v2"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"strings"
	"time"
)

// ErrMCPOnlyEndpoint is returned by NewFromReadyFile when the ready-file belongs
// to a pure read-only MCP Streamable HTTP server (`one-more-ffmpeg mcp serve --listen`)
// where Connect-RPC /omf.v2.Service/* procedures are intentionally disabled.
var ErrMCPOnlyEndpoint = errors.New("ready-file points to a pure MCP Streamable HTTP server (Connect-RPC disabled)")

// WaitReadyFile polls path until one-more-ffmpeg serve atomically writes a valid
// ReadyInfo JSON document with a non-empty Endpoint, or ctx is canceled.
func WaitReadyFile(ctx context.Context, path string) (ReadyInfo, error) {
	ticker := time.NewTicker(25 * time.Millisecond)
	defer ticker.Stop()

	for {
		if info, ok := tryReadReadyFile(path); ok {
			return info, nil
		}
		select {
		case <-ctx.Done():
			return ReadyInfo{}, fmt.Errorf("waiting for ready file %s: %w", path, ctx.Err())
		case <-ticker.C:
		}
	}
}

// NewFromReadyFile waits for readyPath written by `one-more-ffmpeg serve`,
// parses its canonical endpoint, automatically pins ReadyInfo.TLSFingerprint
// when no explicit CAFile/TLSConfig/InsecureSkipVerify was supplied, and
// constructs a ready-to-use *Client.
func NewFromReadyFile(ctx context.Context, readyPath string, baseCfg Config) (*Client, ReadyInfo, error) {
	info, err := WaitReadyFile(ctx, readyPath)
	if err != nil {
		return nil, ReadyInfo{}, err
	}
	if info.IsMCPOnly() {
		return nil, info, fmt.Errorf("%w: connect via MCP Streamable HTTP at %q instead", ErrMCPOnlyEndpoint, info.MCPURL)
	}
	ep, err := ParseEndpoint(info.Endpoint, "")
	if err != nil {
		return nil, info, fmt.Errorf("parse ready-file endpoint %q: %w", info.Endpoint, err)
	}
	cfg := baseCfg
	cfg.Endpoint = ep
	if ep.Kind == TransportHTTPS &&
		cfg.CAFile == "" &&
		cfg.TLSConfig == nil &&
		!cfg.InsecureSkipVerify &&
		cfg.ExpectedTLSFingerprint == "" &&
		info.TLSFingerprint != "" {
		cfg.ExpectedTLSFingerprint = info.TLSFingerprint
	}
	cl, err := New(cfg)
	if err != nil {
		return nil, info, err
	}
	return cl, info, nil
}

func tryReadReadyFile(path string) (ReadyInfo, bool) {
	// #nosec G304 -- caller-specified --ready-file path for managed serve lifecycle
	raw, err := os.ReadFile(path)
	if err != nil {
		return ReadyInfo{}, false
	}
	trimmed := bytes.TrimSpace(raw)
	if len(trimmed) == 0 {
		return ReadyInfo{}, false
	}
	var info ReadyInfo
	if err := jsonv2.Unmarshal(trimmed, &info); err != nil || info.Endpoint == "" {
		return ReadyInfo{}, false
	}
	return info, true
}

// Healthz performs an unauthenticated GET /healthz request against the configured
// endpoint, returning protocol, version, SIMD baseline, and optional MCP Streamable
// HTTP discovery metadata (mcp_url, mcp_mode) for both Connect-RPC (`serve`) and
// pure MCP HTTP (`mcp serve --listen`) servers.
func (c *Client) Healthz(ctx context.Context) (*PingResult, error) {
	if c.http == nil {
		return nil, errors.New("rpcclient: Healthz requires an HTTP transport")
	}
	url := strings.TrimRight(c.ep.BaseURL, "/") + "/healthz"
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Accept", "application/json")

	resp, err := c.http.Do(req)
	if err != nil {
		return nil, err
	}
	defer func() { _ = resp.Body.Close() }()

	body, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if err != nil {
		return nil, fmt.Errorf("read /healthz response: %w", err)
	}
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("healthz HTTP %d: %s", resp.StatusCode, strings.TrimSpace(string(body)))
	}
	var out PingResult
	if err := jsonv2.Unmarshal(body, &out); err != nil {
		return nil, fmt.Errorf("decode /healthz response: %w", err)
	}
	return &out, nil
}

// ProbeHealthz is a one-shot helper that dials cfg.Endpoint (supporting local IPC,
// http://, https://, quic://, CA files, and ExpectedTLSFingerprint) and queries
// GET /healthz to discover whether the target is a Connect-RPC v2 server or a
// pure read-only MCP Streamable HTTP server.
func ProbeHealthz(ctx context.Context, cfg Config) (*PingResult, error) {
	cl, err := New(cfg)
	if err != nil {
		return nil, err
	}
	defer cl.Close()
	return cl.Healthz(ctx)
}
