// Package netpolicy separates URL acceptance rules from redirect-chain rules
// so strict control-plane endpoints (GitHub API, self-update) and user-supplied
// custom mirrors never accidentally share host/scheme acceptance semantics.
package netpolicy

import (
	"bytes"
	"context"
	"errors"
	"io"
	"net"
	"net/http"
	"net/url"
	"strings"
	"time"

	apperrors "github.com/FroyoCatqwq/OneMoreFFmpeg/internal/core/errors"
)

const defaultUserAgent = "OneMoreFFmpeg"

// IsLoopbackHost reports whether host refers to a local loopback address
// (localhost or any IPv4/IPv6 loopback IP such as 127.0.0.1, 127.0.0.2, ::1).
func IsLoopbackHost(host string) bool {
	trimmed := strings.TrimSpace(host)
	trimmed = strings.TrimPrefix(trimmed, "[")
	trimmed = strings.TrimSuffix(trimmed, "]")
	if strings.EqualFold(trimmed, "localhost") {
		return true
	}
	ip := net.ParseIP(trimmed)
	return ip != nil && ip.IsLoopback()
}

// IsStrictURL reports whether raw is an HTTPS URL or a loopback HTTP URL with
// a non-empty host and no embedded userinfo.
func IsStrictURL(raw string) bool {
	return ValidateStrictURL(raw) == nil
}

// ValidateStrictURL enforces strict control-plane acceptance: HTTPS on any
// host, or HTTP on a loopback host only. Userinfo and other schemes are denied.
func ValidateStrictURL(raw string) error {
	parsed, err := parseBaseURL(raw)
	if err != nil {
		return err
	}
	scheme := strings.ToLower(parsed.Scheme)
	if scheme == "https" {
		return nil
	}
	if scheme == "http" && IsLoopbackHost(parsed.Hostname()) {
		return nil
	}
	return apperrors.New(apperrors.E3008, "url must use https")
}

// IsCustomURL reports whether raw is an HTTP or HTTPS URL with a non-empty
// host and no embedded userinfo.
func IsCustomURL(raw string) bool {
	return ValidateCustomURL(raw) == nil
}

// ValidateCustomURL enforces user-supplied source acceptance: HTTP or HTTPS on
// any non-empty host, with embedded userinfo and all other schemes rejected.
func ValidateCustomURL(raw string) error {
	parsed, err := parseBaseURL(raw)
	if err != nil {
		return err
	}
	scheme := strings.ToLower(parsed.Scheme)
	if scheme != "http" && scheme != "https" {
		return apperrors.New(apperrors.E3008, "url scheme must be http or https")
	}
	return nil
}

func parseBaseURL(raw string) (*url.URL, error) {
	parsed, err := url.Parse(strings.TrimSpace(raw))
	if err != nil || parsed == nil || parsed.Host == "" || parsed.Hostname() == "" || parsed.User != nil {
		return nil, apperrors.New(apperrors.E3008, "url is invalid or contains credentials")
	}
	return parsed, nil
}

// RedirectOptions configures a RedirectPolicy. Callers must construct policies
// via NewStrictRedirectPolicy or NewCustomRedirectPolicy; the zero value fails
// closed.
type RedirectOptions struct {
	// MaxRedirects is the exact maximum number of redirect hops allowed
	// (0 forbids all redirects, 1 allows 1 hop and rejects the 2nd, etc.).
	MaxRedirects int

	// RequireStickyHTTPS rejects any redirect to plain http when either
	// InitialScheme or any previous hop in `via` used https.
	RequireStickyHTTPS bool

	// InitialScheme optionally seeds sticky HTTPS detection when `via` does not
	// begin with the original request.
	InitialScheme string

	InvalidURLCode       apperrors.Code
	InvalidURLMessage    string
	DowngradeMessage     string
	RedirectLimitCode    apperrors.Code
	RedirectLimitMessage string
	RedactDetailsURL     bool

	// Callback is an optional nested CheckRedirect hook. Both the incoming req
	// and the post-callback req are validated against this policy; http.ErrUseLastResponse
	// is returned verbatim.
	Callback func(req *http.Request, via []*http.Request) error
}

// RedirectPolicy validates redirect chains. Zero value always rejects.
type RedirectPolicy struct {
	initialized          bool
	strict               bool
	maxRedirects         int
	requireStickyHTTPS   bool
	initialScheme        string
	invalidURLCode       apperrors.Code
	invalidURLMessage    string
	downgradeMessage     string
	redirectLimitCode    apperrors.Code
	redirectLimitMessage string
	redactDetailsURL     bool
	callback             func(req *http.Request, via []*http.Request) error
}

// NewStrictRedirectPolicy builds a redirect policy enforcing strict URL
// acceptance (HTTPS or loopback HTTP) on every hop.
func NewStrictRedirectPolicy(opts RedirectOptions) RedirectPolicy {
	return newRedirectPolicy(true, opts)
}

// NewCustomRedirectPolicy builds a redirect policy enforcing custom-source URL
// acceptance (HTTP/HTTPS) and optional sticky HTTPS across the entire chain.
func NewCustomRedirectPolicy(opts RedirectOptions) RedirectPolicy {
	return newRedirectPolicy(false, opts)
}

func newRedirectPolicy(strict bool, opts RedirectOptions) RedirectPolicy {
	if opts.MaxRedirects < 0 {
		opts.MaxRedirects = 0
	}
	invalidCode := opts.InvalidURLCode
	if invalidCode == "" {
		invalidCode = apperrors.E3008
	}
	invalidMsg := opts.InvalidURLMessage
	if invalidMsg == "" {
		if strict {
			invalidMsg = "redirect target must be https"
		} else {
			invalidMsg = "redirect target must be http(s)"
		}
	}
	downgradeMsg := opts.DowngradeMessage
	if downgradeMsg == "" {
		downgradeMsg = "redirect must not downgrade https"
	}
	limitCode := opts.RedirectLimitCode
	if limitCode == "" {
		limitCode = apperrors.E3007
	}
	limitMsg := opts.RedirectLimitMessage
	if limitMsg == "" {
		limitMsg = "too many redirects"
	}
	return RedirectPolicy{
		initialized:          true,
		strict:               strict,
		maxRedirects:         opts.MaxRedirects,
		requireStickyHTTPS:   opts.RequireStickyHTTPS,
		initialScheme:        strings.ToLower(strings.TrimSpace(opts.InitialScheme)),
		invalidURLCode:       invalidCode,
		invalidURLMessage:    invalidMsg,
		downgradeMessage:     downgradeMsg,
		redirectLimitCode:    limitCode,
		redirectLimitMessage: limitMsg,
		redactDetailsURL:     opts.RedactDetailsURL,
		callback:             opts.Callback,
	}
}

// Check implements http.Client.CheckRedirect safely.
func (p RedirectPolicy) Check(req *http.Request, via []*http.Request) error {
	if !p.initialized {
		return apperrors.New(apperrors.E9001, "redirect policy is not initialized")
	}
	if req == nil || req.URL == nil {
		return apperrors.New(p.invalidURLCode, p.invalidURLMessage)
	}
	if err := p.validateTarget(req, via); err != nil {
		return err
	}
	if len(via) > p.maxRedirects {
		return apperrors.New(p.redirectLimitCode, p.redirectLimitMessage)
	}
	if p.callback != nil {
		if err := p.callback(req, via); err != nil {
			if errors.Is(err, http.ErrUseLastResponse) {
				return http.ErrUseLastResponse
			}
			return err
		}
		if req == nil || req.URL == nil {
			return apperrors.New(p.invalidURLCode, p.invalidURLMessage)
		}
		if err := p.validateTarget(req, via); err != nil {
			return err
		}
	}
	return nil
}

func (p RedirectPolicy) validateTarget(req *http.Request, via []*http.Request) error {
	raw := req.URL.String()
	var validErr error
	if p.strict {
		validErr = ValidateStrictURL(raw)
	} else {
		validErr = ValidateCustomURL(raw)
	}
	if validErr != nil {
		err := apperrors.New(p.invalidURLCode, p.invalidURLMessage)
		if p.redactDetailsURL {
			err = err.WithDetails(map[string]any{"url": req.URL.Redacted()})
		} else {
			err = err.WithDetails(map[string]any{"url": raw})
		}
		return err
	}
	if p.requireStickyHTTPS && strings.EqualFold(req.URL.Scheme, "http") {
		if p.hasHTTPSHop(via) {
			err := apperrors.New(p.invalidURLCode, p.downgradeMessage)
			if p.redactDetailsURL {
				err = err.WithDetails(map[string]any{"url": req.URL.Redacted()})
			} else {
				err = err.WithDetails(map[string]any{"url": raw})
			}
			return err
		}
	}
	return nil
}

func (p RedirectPolicy) hasHTTPSHop(via []*http.Request) bool {
	if p.initialScheme == "https" {
		return true
	}
	for _, previous := range via {
		if previous != nil && previous.URL != nil && strings.EqualFold(previous.URL.Scheme, "https") {
			return true
		}
	}
	return false
}

// FetchOptions configures bounded HTTP text retrieval via FetchLimited.
type FetchOptions struct {
	Client           *http.Client
	Timeout          time.Duration
	MaxAttempts      int // <=0 defaults to 2 (1 retry on transient 5xx/429); set 1 to disable retry
	UserAgent        string
	MaxBytes         int64
	RequestErrorCode apperrors.Code
	StatusErrorCode  apperrors.Code
	SizeErrorCode    apperrors.Code
	TargetLabel      string
}

// FetchLimited fetches a bounded HTTP response body without mutating caller
// client state. Exceeding MaxBytes returns a typed SizeErrorCode (default
// E4004) instead of silently truncating.
func FetchLimited(ctx context.Context, rawURL string, opts FetchOptions) ([]byte, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	client := opts.Client
	if client == nil {
		timeout := opts.Timeout
		if timeout <= 0 {
			timeout = 30 * time.Second
		}
		tr, trErr := NewRoundTripper(timeout, "")
		if trErr != nil {
			return nil, trErr
		}
		client = &http.Client{
			Timeout:   timeout,
			Transport: tr,
			CheckRedirect: NewCustomRedirectPolicy(RedirectOptions{
				MaxRedirects:       10,
				RequireStickyHTTPS: true,
			}).Check,
		}
	}
	reqCode := opts.RequestErrorCode
	if reqCode == "" {
		reqCode = apperrors.E3007
	}
	statusCode := opts.StatusErrorCode
	if statusCode == "" {
		statusCode = reqCode
	}
	sizeCode := opts.SizeErrorCode
	if sizeCode == "" {
		sizeCode = apperrors.E4004
	}
	label := strings.TrimSpace(opts.TargetLabel)
	if label == "" {
		label = "resource"
	}
	ua := strings.TrimSpace(opts.UserAgent)
	if ua == "" {
		ua = defaultUserAgent
	}

	attempts := opts.MaxAttempts
	if attempts <= 0 {
		attempts = 2
	}
	if attempts > 1 {
		client = WrapRetryClient(client, RetryOptions{MaxAttempts: attempts})
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, rawURL, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", ua)
	resp, err := client.Do(req)
	if err != nil {
		if ctxErr := ctx.Err(); ctxErr != nil {
			return nil, apperrors.ContextError(ctxErr, reqCode, apperrors.E9004, label+" fetch timed out", "context canceled")
		}
		if typed, ok := apperrors.As(err); ok {
			return nil, typed
		}
		return nil, apperrors.New(reqCode, label+" cannot be fetched").WithCause(err.Error())
	}
	defer resp.Body.Close()

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, apperrors.New(statusCode, label+" returned an error").
			WithDetails(map[string]any{"status": resp.StatusCode})
	}
	readErr := func(err error) error {
		if ctxErr := ctx.Err(); ctxErr != nil {
			return apperrors.ContextError(ctxErr, reqCode, apperrors.E9004, label+" fetch timed out", "context canceled")
		}
		if typed, ok := apperrors.As(err); ok {
			return typed
		}
		return apperrors.New(reqCode, label+" response cannot be read").WithCause(err.Error())
	}
	if opts.MaxBytes <= 0 {
		body, err := io.ReadAll(resp.Body)
		if err != nil {
			return nil, readErr(err)
		}
		return bytes.Clone(body), nil
	}
	limited := io.LimitReader(resp.Body, opts.MaxBytes+1)
	body, err := io.ReadAll(limited)
	if err != nil {
		return nil, readErr(err)
	}
	if int64(len(body)) > opts.MaxBytes {
		return nil, apperrors.New(sizeCode, label+" exceeds size limit").
			WithDetails(map[string]any{"limit": opts.MaxBytes})
	}
	return bytes.Clone(body), nil
}
