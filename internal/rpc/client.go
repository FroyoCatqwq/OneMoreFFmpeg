package rpc

import (
	"context"
	"encoding/json"
	"iter"
	"strings"
	"time"

	apperrors "github.com/FroyoCatqwq/OneMoreFFmpeg/internal/core/errors"
	"github.com/FroyoCatqwq/OneMoreFFmpeg/pkg/rpcclient"
)

var _ rpcclient.API = (*Client)(nil)

// Client calls a OneMoreFFmpeg local IPC or remote HTTP JSON-RPC 2.0 server,
// delegating transport & failsafe-go retry logic to pkg/rpcclient.Client.
type Client struct {
	inner *rpcclient.Client
}

// ClientConfig configures a Client.
type ClientConfig struct {
	Endpoint   string
	Timeout    time.Duration
	MaxRetries int
	RetryDelay time.Duration
}

// NewClient constructs a Client for local Named Pipe / UDS or remote plaintext HTTP.
func NewClient(cfg ClientConfig) (*Client, error) {
	ep, err := ParseEndpoint(cfg.Endpoint)
	if err != nil {
		return nil, err
	}
	timeout := cfg.Timeout
	if timeout <= 0 {
		timeout = 30 * time.Second
	}
	hc, err := NewHTTPClientForEndpoint(ep, timeout)
	if err != nil {
		return nil, err
	}
	inner, err := rpcclient.New(rpcclient.Config{
		Endpoint:   ep,
		Timeout:    timeout,
		MaxRetries: cfg.MaxRetries,
		RetryDelay: cfg.RetryDelay,
		HTTPClient: hc,
	})
	if err != nil {
		return nil, apperrors.New(apperrors.E1001, err.Error())
	}
	return &Client{inner: inner}, nil
}

// Close releases idle connections held by the underlying HTTP transport.
func (c *Client) Close() {
	if c.inner != nil {
		c.inner.Close()
	}
}

// Ping invokes omf.ping over JSON-RPC 2.0.
func (c *Client) Ping(ctx context.Context) (*PingResult, error) {
	res, err := c.inner.Ping(ctx)
	return res, wrapClientErr(err)
}

// Methods invokes omf.methods over JSON-RPC 2.0.
func (c *Client) Methods(ctx context.Context) ([]MethodInfo, error) {
	res, err := c.inner.Methods(ctx)
	return res, wrapClientErr(err)
}

// Exec invokes omf.exec over JSON-RPC 2.0.
func (c *Client) Exec(ctx context.Context, p ExecParams) (*ExecResult, error) {
	res, err := c.inner.Exec(ctx, p)
	return res, wrapClientErr(err)
}

// Call invokes any JSON-RPC 2.0 method and decodes its result into out (if non-nil).
func (c *Client) Call(ctx context.Context, method string, params any, out any) error {
	return wrapClientErr(c.inner.Call(ctx, method, params, out))
}

// CallRaw invokes a JSON-RPC 2.0 method and returns the raw JSON result payload.
func (c *Client) CallRaw(ctx context.Context, method string, params any) (json.RawMessage, error) {
	raw, err := c.inner.CallRaw(ctx, method, params)
	return raw, wrapClientErr(err)
}

// ExecStream calls POST /stream and invokes onFrame for each NDJSON line as it arrives.
func (c *Client) ExecStream(ctx context.Context, p ExecParams, onFrame func(line []byte) error) error {
	return wrapClientErr(c.inner.ExecStream(ctx, p, onFrame))
}

// StreamFrames returns a Go 1.27 push iterator yielding each NDJSON frame from POST /stream.
func (c *Client) StreamFrames(ctx context.Context, p ExecParams) iter.Seq2[[]byte, error] {
	return func(yield func([]byte, error) bool) {
		for line, err := range c.inner.StreamFrames(ctx, p) {
			if !yield(line, wrapClientErr(err)) {
				return
			}
		}
	}
}

func wrapClientErr(err error) error {
	if err == nil {
		return nil
	}
	if _, ok := apperrors.As(err); ok {
		return err
	}
	if strings.HasPrefix(err.Error(), "marshal params failed:") {
		return apperrors.New(apperrors.E7005, err.Error())
	}
	return apperrors.New(apperrors.E1001, err.Error())
}
