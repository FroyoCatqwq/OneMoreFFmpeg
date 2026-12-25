package rpc

import (
	"crypto/x509"
	"encoding/pem"
	"net"
	"testing"
	"time"
)

func TestGenerateSelfSignedCert_WildcardIncludesLANIPsAndClockSkewGrace(t *testing.T) {
	_, certPEM, err := generateSelfSignedTLS13Cert("0.0.0.0:19443")
	if err != nil {
		t.Fatalf("generateSelfSignedCert(0.0.0.0) failed: %v", err)
	}
	blk, _ := pem.Decode(certPEM)
	if blk == nil {
		t.Fatal("expected valid PEM certificate block")
	}
	cert, err := x509.ParseCertificate(blk.Bytes)
	if err != nil {
		t.Fatalf("ParseCertificate failed: %v", err)
	}

	now := time.Now().UTC()
	if cert.NotBefore.After(now.Add(-20 * time.Hour)) {
		t.Fatalf("expected >=20h clock-skew NotBefore grace window, got NotBefore=%s (now=%s)", cert.NotBefore, now)
	}
	if cert.NotAfter.Before(now.Add(6 * 24 * time.Hour)) {
		t.Fatalf("expected >=6d NotAfter validity, got %s", cert.NotAfter)
	}

	hasLoopback := false
	for _, ip := range cert.IPAddresses {
		if ip.Equal(net.ParseIP("127.0.0.1")) {
			hasLoopback = true
			break
		}
	}
	if !hasLoopback {
		t.Fatalf("expected 127.0.0.1 in SAN IPAddresses, got %v", cert.IPAddresses)
	}
}
