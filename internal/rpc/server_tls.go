package rpc

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/sha256"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/hex"
	"encoding/pem"
	"fmt"
	"math/big"
	"net"
	"os"
	"strings"
	"time"

	apperrors "github.com/FroyoCatqwq/OneMoreFFmpeg/internal/core/errors"
	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/infra/fsatomic"
)

func resolveServerTLSConfig(cfg ServerConfig, bindAddr string) (*tls.Config, string, error) {
	certFile := strings.TrimSpace(cfg.TLSCertFile)
	keyFile := strings.TrimSpace(cfg.TLSKeyFile)

	var (
		cert    tls.Certificate
		certPEM []byte
		err     error
	)
	switch {
	case certFile != "" || keyFile != "":
		if certFile == "" || keyFile == "" {
			return nil, "", apperrors.New(apperrors.E7001, "both --tls-cert and --tls-key must be specified together")
		}
		cert, err = tls.LoadX509KeyPair(certFile, keyFile)
		if err != nil {
			return nil, "", apperrors.New(apperrors.E7005, fmt.Sprintf("load TLS keypair failed: %v", err))
		}
	case cfg.TLSSelfSigned:
		cert, certPEM, err = generateSelfSignedTLS13Cert(bindAddr)
		if err != nil {
			return nil, "", apperrors.New(apperrors.E9001, fmt.Sprintf("generate self-signed TLS certificate failed: %v", err))
		}
		if outPath := strings.TrimSpace(cfg.TLSCAOut); outPath != "" {
			if werr := fsatomic.WriteFile(outPath, certPEM, 0o644); werr != nil {
				return nil, "", apperrors.New(apperrors.E1001, fmt.Sprintf("write --tls-ca-out %s failed: %v", outPath, werr))
			}
		}
	default:
		return nil, "", apperrors.New(apperrors.E7001,
			"https:// server requires --tls-cert and --tls-key, or --tls-self-signed for ephemeral TLS 1.3 testing")
	}

	fingerprint := ""
	if len(cert.Certificate) > 0 {
		sum := sha256.Sum256(cert.Certificate[0])
		fingerprint = hex.EncodeToString(sum[:])
	}

	tlsCfg := &tls.Config{
		MinVersion:   tls.VersionTLS13,
		Certificates: []tls.Certificate{cert},
	}
	return tlsCfg, fingerprint, nil
}

func generateSelfSignedTLS13Cert(bindAddr string) (tls.Certificate, []byte, error) {
	priv, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		return tls.Certificate{}, nil, err
	}
	serialLimit := new(big.Int).Lsh(big.NewInt(1), 128)
	serial, err := rand.Int(rand.Reader, serialLimit)
	if err != nil {
		return tls.Certificate{}, nil, err
	}
	now := time.Now().UTC()
	tmpl := x509.Certificate{
		SerialNumber: serial,
		Subject: pkix.Name{
			CommonName:   "OneMoreFFmpeg Local TLS 1.3",
			Organization: []string{"OneMoreFFmpeg"},
		},
		NotBefore:             now.Add(-24 * time.Hour),
		NotAfter:              now.Add(7 * 24 * time.Hour),
		KeyUsage:              x509.KeyUsageDigitalSignature | x509.KeyUsageKeyEncipherment | x509.KeyUsageCertSign,
		ExtKeyUsage:           []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth},
		BasicConstraintsValid: true,
		IsCA:                  true,
		DNSNames:              []string{"localhost"},
		IPAddresses: []net.IP{
			net.ParseIP("127.0.0.1"),
			net.ParseIP("::1"),
		},
	}

	if host, _, splitErr := net.SplitHostPort(bindAddr); splitErr == nil {
		host = strings.TrimSpace(host)
		ip := net.ParseIP(host)
		switch {
		case ip != nil && !ip.IsUnspecified():
			tmpl.IPAddresses = appendUniqueIP(tmpl.IPAddresses, ip)
		case host == "" || (ip != nil && ip.IsUnspecified()):
			// Wildcard bind (0.0.0.0 / ::): include host LAN/interface IPs and hostname
			// so remote LAN clients verifying with --tls-ca match the server's reachable address.
			if addrs, aErr := net.InterfaceAddrs(); aErr == nil {
				for _, addr := range addrs {
					if ipNet, ok := addr.(*net.IPNet); ok && ipNet.IP != nil && !ipNet.IP.IsUnspecified() && !ipNet.IP.IsLinkLocalMulticast() {
						tmpl.IPAddresses = appendUniqueIP(tmpl.IPAddresses, ipNet.IP)
					}
				}
			}
			if hn, hErr := os.Hostname(); hErr == nil && strings.TrimSpace(hn) != "" && hn != "localhost" {
				tmpl.DNSNames = append(tmpl.DNSNames, strings.TrimSpace(hn))
			}
		case host != "localhost":
			tmpl.DNSNames = append(tmpl.DNSNames, host)
		}
	}

	der, err := x509.CreateCertificate(rand.Reader, &tmpl, &tmpl, &priv.PublicKey, priv)
	if err != nil {
		return tls.Certificate{}, nil, err
	}
	certPEM := pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der})
	keyDER, err := x509.MarshalECPrivateKey(priv)
	if err != nil {
		return tls.Certificate{}, nil, err
	}
	keyPEM := pem.EncodeToMemory(&pem.Block{Type: "EC PRIVATE KEY", Bytes: keyDER})

	cert, err := tls.X509KeyPair(certPEM, keyPEM)
	if err != nil {
		return tls.Certificate{}, nil, err
	}
	return cert, certPEM, nil
}

func appendUniqueIP(list []net.IP, candidate net.IP) []net.IP {
	if candidate == nil {
		return list
	}
	if v4 := candidate.To4(); v4 != nil {
		candidate = v4
	}
	for _, existing := range list {
		if existing.Equal(candidate) {
			return list
		}
	}
	return append(list, candidate)
}
