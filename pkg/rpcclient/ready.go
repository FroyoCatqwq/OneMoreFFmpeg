package rpcclient

import (
	"bytes"
	"context"
	jsonv2 "encoding/json/v2"
	"fmt"
	"os"
	"time"
)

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
