package provider

import (
	"context"
	"net/http"
	"net/url"
	"strings"
	"time"

	apperrors "github.com/FroyoCatqwq/OneMoreFFmpeg/internal/core/errors"
	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/infra/netpolicy"
)

// fetchURL downloads a small checksums file using the custom-source URL policy
// (allowing arbitrary-host HTTP/HTTPS while enforcing sticky HTTPS across the
// entire redirect chain) and a bounded response body.
func fetchURL(ctx context.Context, rawURL string, maxRedirects int, timeout time.Duration) ([]byte, error) {
	return fetchURLWithClient(ctx, nil, rawURL, maxRedirects, timeout)
}

func fetchURLWithClient(ctx context.Context, base *http.Client, rawURL string, maxRedirects int, timeout time.Duration) ([]byte, error) {
	if err := netpolicy.ValidateCustomURL(rawURL); err != nil {
		return nil, apperrors.New(apperrors.E3008, "checksums url is invalid").WithDetails(map[string]any{"url": rawURL})
	}
	parsed, _ := url.Parse(strings.TrimSpace(rawURL))
	originScheme := ""
	if parsed != nil {
		originScheme = strings.ToLower(parsed.Scheme)
	}
	if maxRedirects <= 0 {
		maxRedirects = 5
	}
	if timeout <= 0 {
		timeout = 30 * time.Second
	}
	var client *http.Client
	if base != nil {
		cloned := *base
		cloned.Timeout = timeout
		client = &cloned
	} else {
		var err error
		client, err = netpolicy.NewHTTPClient(timeout, "")
		if err != nil {
			return nil, err
		}
	}
	client.CheckRedirect = netpolicy.NewCustomRedirectPolicy(netpolicy.RedirectOptions{
		MaxRedirects:         maxRedirects,
		RequireStickyHTTPS:   true,
		InitialScheme:        originScheme,
		InvalidURLCode:       apperrors.E3008,
		InvalidURLMessage:    "redirect must stay http(s)",
		DowngradeMessage:     "redirect must not downgrade https",
		RedirectLimitCode:    apperrors.E3007,
		RedirectLimitMessage: "too many redirects",
		RedactDetailsURL:     true,
	}).Check
	return netpolicy.FetchLimited(ctx, rawURL, netpolicy.FetchOptions{
		Client:           client,
		MaxBytes:         defaultChecksumsLimit,
		RequestErrorCode: apperrors.E3007,
		StatusErrorCode:  apperrors.E3007,
		SizeErrorCode:    apperrors.E4004,
		TargetLabel:      "checksums file",
	})
}
