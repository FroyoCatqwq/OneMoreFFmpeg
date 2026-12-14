package netpolicy

import (
	"context"
	"net/http"
	"time"

	"github.com/hashicorp/go-retryablehttp"

	apperrors "github.com/FroyoCatqwq/OneMoreFFmpeg/internal/core/errors"
)

const (
	defaultRetryWaitMin = 150 * time.Millisecond
	defaultRetryWaitMax = 2 * time.Second
)

// RetryOptions configures idempotent HTTP retries powered by
// github.com/hashicorp/go-retryablehttp.
type RetryOptions struct {
	// MaxAttempts is the total number of attempts including the initial try.
	// Values <= 1 disable retries and return the base client unchanged.
	MaxAttempts int
	WaitMin     time.Duration
	WaitMax     time.Duration
}

// WrapRetryClient wraps base with an idempotent retryable HTTP client powered
// by hashicorp/go-retryablehttp.
//
// Security and contract invariants:
//   - Only idempotent GET and HEAD requests are retried.
//   - Context cancellation/deadlines are never retried.
//   - Typed domain errors from RedirectPolicy (e.g. HTTPS downgrade, redirect
//     limit) fail immediately without retry.
//   - On retry exhaustion the final HTTP response/error is passed through
//     verbatim so callers preserve exact status codes and error mapping.
//   - Base client transport, proxy, custom CA, timeout, and CheckRedirect are
//     preserved without mutating base.
func WrapRetryClient(base *http.Client, opts RetryOptions) *http.Client {
	if base == nil || opts.MaxAttempts <= 1 {
		return base
	}
	waitMin := opts.WaitMin
	if waitMin <= 0 {
		waitMin = defaultRetryWaitMin
	}
	waitMax := opts.WaitMax
	if waitMax <= 0 {
		waitMax = defaultRetryWaitMax
	}
	if waitMax < waitMin {
		waitMax = waitMin
	}

	inner := *base
	rc := retryablehttp.NewClient()
	rc.HTTPClient = &inner
	rc.Logger = nil
	rc.RetryMax = opts.MaxAttempts - 1
	rc.RetryWaitMin = waitMin
	rc.RetryWaitMax = waitMax
	rc.CheckRetry = idempotentCheckRetry
	rc.ErrorHandler = cleanPassthroughErrorHandler

	std := rc.StandardClient()
	std.Transport = &idempotentMethodTransport{
		retry:  std.Transport,
		direct: &inner,
	}
	return std
}

type idempotentMethodTransport struct {
	retry  http.RoundTripper
	direct *http.Client
}

func (t *idempotentMethodTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	if req != nil && req.Method != http.MethodGet && req.Method != http.MethodHead {
		return t.direct.Do(req)
	}
	return t.retry.RoundTrip(req)
}

func idempotentCheckRetry(ctx context.Context, resp *http.Response, err error) (bool, error) {
	if ctx != nil && ctx.Err() != nil {
		return false, ctx.Err()
	}
	if err != nil {
		// Never retry policy/security rejections from RedirectPolicy or URL guards.
		if _, isDomain := apperrors.As(err); isDomain {
			return false, err
		}
	}
	if resp != nil && resp.Request != nil {
		method := resp.Request.Method
		if method != http.MethodGet && method != http.MethodHead {
			return false, nil
		}
	}
	return retryablehttp.DefaultRetryPolicy(ctx, resp, err)
}

func cleanPassthroughErrorHandler(resp *http.Response, err error, _ int) (*http.Response, error) {
	if err != nil {
		if resp != nil && resp.Body != nil {
			_ = resp.Body.Close()
		}
		return nil, err
	}
	return resp, nil
}
