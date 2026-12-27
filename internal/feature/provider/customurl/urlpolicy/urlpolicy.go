// Package urlpolicy centralizes URL/TLS/redirect safety for custom-URL
// downloads. No SSRF host filtering is applied (by design: this is a local CLI
// with user-supplied URLs, not a server proxying arbitrary requests).
package urlpolicy

import (
	"crypto/tls"
	"crypto/x509"
	"net/http"
	"os"

	apperrors "github.com/FroyoCatqwq/OneMoreFFmpeg/internal/core/errors"
	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/infra/netpolicy"
)

// Policy controls HTTP client behavior.
type Policy struct {
	MaxRedirects int
	CAPath       string // optional PEM bundle for a private CA
	MinTLS       uint16 // 0 => TLS 1.2
}

// ValidateURL accepts absolute http(s) URLs with a host and no userinfo.
func ValidateURL(raw string) error {
	return netpolicy.ValidateCustomURL(raw)
}

// NewClient builds an http.Client with TLS >=1.2, normal certificate
// verification and redirect-chain checks (no downgrade at any hop).
func NewClient(base *http.Client, p Policy) (*http.Client, error) {
	if p.MaxRedirects <= 0 {
		p.MaxRedirects = 10
	}
	if p.MinTLS == 0 {
		p.MinTLS = tls.VersionTLS12
	}
	client := &http.Client{}
	if base != nil {
		*client = *base
	}
	var transport *http.Transport
	switch {
	case base != nil && base.Transport != nil:
		if t, ok := base.Transport.(*http.Transport); ok {
			transport = t.Clone()
		} else if prov, ok := base.Transport.(interface{ BaseTransport() *http.Transport }); ok && prov.BaseTransport() != nil {
			transport = prov.BaseTransport().Clone()
		} else if p.CAPath != "" {
			return nil, apperrors.New(apperrors.E7007, "custom CA file requires *http.Transport")
		} else {
			client.Transport = base.Transport
		}
	default:
		if def, ok := http.DefaultTransport.(*http.Transport); ok {
			transport = def.Clone()
		} else {
			transport = &http.Transport{}
		}
		transport.Proxy = netpolicy.ProxyFromEnvironment
	}
	if transport != nil {
		var tlsConfig *tls.Config
		if transport.TLSClientConfig != nil {
			tlsConfig = transport.TLSClientConfig.Clone()
		} else {
			tlsConfig = &tls.Config{}
		}
		if tlsConfig.MinVersion < p.MinTLS {
			tlsConfig.MinVersion = p.MinTLS
		}
		tlsConfig.InsecureSkipVerify = false
		if p.CAPath != "" {
			pem, err := os.ReadFile(p.CAPath)
			if err != nil {
				return nil, apperrors.New(apperrors.E7007, "CA file cannot be read").WithCause(err.Error())
			}
			pool, err := x509.SystemCertPool()
			if err != nil || pool == nil {
				pool = x509.NewCertPool()
			}
			if !pool.AppendCertsFromPEM(pem) {
				return nil, apperrors.New(apperrors.E7007, "CA file contains no valid certificates")
			}
			tlsConfig.RootCAs = pool
		}
		transport.TLSClientConfig = tlsConfig
		client.Transport = transport
	}

	client.CheckRedirect = netpolicy.NewCustomRedirectPolicy(netpolicy.RedirectOptions{
		MaxRedirects:         p.MaxRedirects,
		RequireStickyHTTPS:   true,
		InvalidURLCode:       apperrors.E3008,
		InvalidURLMessage:    "redirect url is invalid or not http(s)",
		DowngradeMessage:     "redirect must not downgrade https",
		RedirectLimitCode:    apperrors.E3007,
		RedirectLimitMessage: "too many redirects",
		RedactDetailsURL:     true,
	}).Check
	return client, nil
}
