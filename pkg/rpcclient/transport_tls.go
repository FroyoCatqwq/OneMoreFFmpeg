package rpcclient

import (
	"crypto/sha256"
	"crypto/subtle"
	"crypto/tls"
	"crypto/x509"
	"encoding/hex"
	"fmt"
	"os"
	"strings"
)

func normalizeHTTPProto(proto string) string {
	switch strings.ToUpper(strings.TrimSpace(proto)) {
	case "HTTP/3.0", "HTTP/3":
		return "h3"
	case "HTTP/2.0", "HTTP/2":
		return "h2"
	case "HTTP/1.1":
		return "http/1.1"
	default:
		return strings.ToLower(strings.TrimSpace(proto))
	}
}

func buildClientTLSConfig(opts TransportOptions) (*tls.Config, error) {
	var cfg *tls.Config
	if opts.TLSConfig != nil {
		cfg = opts.TLSConfig.Clone()
	} else {
		cfg = &tls.Config{}
	}
	if cfg.MinVersion < tls.VersionTLS13 {
		cfg.MinVersion = tls.VersionTLS13
	}
	if opts.InsecureSkipVerify {
		cfg.InsecureSkipVerify = true //nolint:gosec // Explicit caller opt-in (--tls-insecure-skip-verify) for local self-signed testing.
	}
	if pin := normalizeTLSFingerprint(opts.ExpectedTLSFingerprint); pin != "" {
		// Pin the leaf certificate SHA-256 fingerprint (TOFU / ReadyInfo.TLSFingerprint)
		// via VerifyConnection (which also covers resumed TLS 1.3 sessions) using
		// constant-time comparison so self-signed LAN servers can be verified
		// without copying a CA file or disabling certificate validation.
		cfg.InsecureSkipVerify = true //nolint:gosec // Custom VerifyConnection enforces exact SHA-256 leaf cert pinning below.
		cfg.VerifyConnection = func(cs tls.ConnectionState) error {
			if len(cs.PeerCertificates) == 0 {
				return fmt.Errorf("TLS server presented no certificate for fingerprint pinning")
			}
			sum := sha256.Sum256(cs.PeerCertificates[0].Raw)
			got := hex.EncodeToString(sum[:])
			if subtle.ConstantTimeCompare([]byte(got), []byte(pin)) != 1 {
				return fmt.Errorf("TLS certificate SHA-256 fingerprint mismatch: got %s, expected %s", got, pin)
			}
			return nil
		}
	}
	if caFile := strings.TrimSpace(opts.CAFile); caFile != "" {
		// #nosec G304 -- loads user-configured TLS CA certificate for RPC client
		pemBytes, err := os.ReadFile(caFile)
		if err != nil {
			return nil, fmt.Errorf("read CA certificate %s: %w", caFile, err)
		}
		pool := cfg.RootCAs
		if pool == nil {
			pool, _ = x509.SystemCertPool()
			if pool == nil {
				pool = x509.NewCertPool()
			}
		}
		if !pool.AppendCertsFromPEM(pemBytes) {
			return nil, fmt.Errorf("parse PEM CA certificate %s failed", caFile)
		}
		cfg.RootCAs = pool
	}
	return cfg, nil
}

func normalizeTLSFingerprint(raw string) string {
	s := strings.ToLower(strings.TrimSpace(raw))
	s = strings.TrimPrefix(s, "sha256:")
	s = strings.ReplaceAll(s, ":", "")
	return s
}

func isEnvHTTP3Disabled() bool {
	v := strings.ToLower(strings.TrimSpace(os.Getenv(envDisableHTTP3)))
	return v == "1" || v == "true" || v == "yes" || v == "on"
}
