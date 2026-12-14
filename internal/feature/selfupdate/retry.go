package selfupdate

import (
	"net/http"
	"time"

	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/infra/netpolicy"
)

// withRetry wraps client with bounded idempotent retries (5xx / 429 / transient
// transport failures) powered by hashicorp/go-retryablehttp so [network]
// max_attempts takes effect on the production go-github path.
func withRetry(client *http.Client, attempts int) *http.Client {
	if attempts <= 1 || client == nil {
		return client
	}
	return netpolicy.WrapRetryClient(client, netpolicy.RetryOptions{
		MaxAttempts: attempts,
		WaitMin:     300 * time.Millisecond,
		WaitMax:     4 * time.Second,
	})
}
