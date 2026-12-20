package rpcclient

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"iter"
	"net/http"
	"sync/atomic"
	"time"

	"github.com/failsafe-go/failsafe-go"
	"github.com/failsafe-go/failsafe-go/retrypolicy"
	"github.com/modelcontextprotocol/go-sdk/jsonrpc"
)

var _ API = (*Client)(nil)

// Config configures a Client.
type Config struct {
	Endpoint      Endpoint
	Timeout       time.Duration
	MaxRetries    int           // transient transport retry count for CallRaw (0 = disabled)
	RetryDelay    time.Duration // base backoff delay when MaxRetries > 0
	MaxRetryDelay time.Duration // max backoff delay when MaxRetries > 0
	HTTPClient    *http.Client  // optional custom HTTP client (overrides default transport)
}

// Client calls a OneMoreFFmpeg local IPC or remote HTTP JSON-RPC 2.0 server.
type Client struct {
	ep          Endpoint
	http        *http.Client
	retryPolicy retrypolicy.RetryPolicy[json.RawMessage]
	nextID      atomic.Int64
}

type transientTransportError struct {
	err error
}

func (e *transientTransportError) Error() string { return e.err.Error() }
func (e *transientTransportError) Unwrap() error { return e.err }

// New constructs a Client from a parsed Endpoint and optional failsafe-go retry policy.
func New(cfg Config) (*Client, error) {
	timeout := cfg.Timeout
	if timeout <= 0 {
		timeout = 30 * time.Second
	}
	hc := cfg.HTTPClient
	if hc == nil {
		var err error
		hc, err = NewHTTPClientForEndpoint(cfg.Endpoint, timeout)
		if err != nil {
			return nil, err
		}
	}
	var rp retrypolicy.RetryPolicy[json.RawMessage]
	if cfg.MaxRetries > 0 {
		baseDelay := cfg.RetryDelay
		if baseDelay <= 0 {
			baseDelay = 50 * time.Millisecond
		}
		maxDelay := cfg.MaxRetryDelay
		if maxDelay < baseDelay {
			maxDelay = baseDelay * 8
		}
		rp = retrypolicy.NewBuilder[json.RawMessage]().
			WithMaxRetries(cfg.MaxRetries).
			WithBackoff(baseDelay, maxDelay).
			HandleIf(func(_ json.RawMessage, err error) bool {
				if err == nil || errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
					return false
				}
				_, ok := errors.AsType[*transientTransportError](err)
				return ok
			}).
			Build()
	}
	return &Client{
		ep:          cfg.Endpoint,
		http:        hc,
		retryPolicy: rp,
	}, nil
}

// Close releases idle connections held by the underlying HTTP transport.
func (c *Client) Close() {
	if c.http != nil {
		c.http.CloseIdleConnections()
	}
}

// Ping invokes omf.ping over JSON-RPC 2.0.
func (c *Client) Ping(ctx context.Context) (*PingResult, error) {
	res, err := CallTyped[PingResult](ctx, c, "omf.ping", nil)
	if err != nil {
		return nil, err
	}
	return &res, nil
}

// Methods invokes omf.methods over JSON-RPC 2.0.
func (c *Client) Methods(ctx context.Context) ([]MethodInfo, error) {
	type methodsResp struct {
		Protocol string       `json:"protocol"`
		Methods  []MethodInfo `json:"methods"`
	}
	out, err := CallTyped[methodsResp](ctx, c, "omf.methods", nil)
	if err != nil {
		return nil, err
	}
	return out.Methods, nil
}

// Exec invokes omf.exec over JSON-RPC 2.0.
func (c *Client) Exec(ctx context.Context, p ExecParams) (*ExecResult, error) {
	res, err := CallTyped[ExecResult](ctx, c, "omf.exec", p)
	if err != nil {
		return nil, err
	}
	return &res, nil
}

// Call invokes any JSON-RPC 2.0 method and decodes its result into out (if non-nil).
func (c *Client) Call(ctx context.Context, method string, params any, out any) error {
	raw, err := c.CallRaw(ctx, method, params)
	if err != nil {
		return err
	}
	if out != nil && len(raw) > 0 {
		if err := json.Unmarshal(raw, out); err != nil {
			return fmt.Errorf("decode RPC result for %s failed: %w", method, err)
		}
	}
	return nil
}

// CallRaw invokes a JSON-RPC 2.0 method and returns the raw JSON result payload.
func (c *Client) CallRaw(ctx context.Context, method string, params any) (json.RawMessage, error) {
	rawParams, err := encodeRPCParams(params)
	if err != nil {
		return nil, err
	}
	doOnce := func() (json.RawMessage, error) {
		return c.callRawOnce(ctx, method, rawParams)
	}
	if c.retryPolicy == nil {
		return doOnce()
	}
	return failsafe.With(c.retryPolicy).WithContext(ctx).Get(doOnce)
}

func encodeRPCParams(params any) (json.RawMessage, error) {
	if params == nil {
		return nil, nil
	}
	switch v := params.(type) {
	case json.RawMessage:
		return v, nil
	case []byte:
		return json.RawMessage(v), nil
	default:
		b, err := json.Marshal(v)
		if err != nil {
			return nil, fmt.Errorf("marshal params failed: %w", err)
		}
		return json.RawMessage(b), nil
	}
}

func (c *Client) callRawOnce(ctx context.Context, method string, rawParams json.RawMessage) (json.RawMessage, error) {
	id, err := jsonrpc.MakeID(float64(c.nextID.Add(1)))
	if err != nil {
		return nil, err
	}
	wireReq, err := jsonrpc.EncodeMessage(&jsonrpc.Request{
		ID:     id,
		Method: method,
		Params: rawParams,
	})
	if err != nil {
		return nil, err
	}
	httpReq, err := http.NewRequestWithContext(ctx, http.MethodPost, c.ep.BaseURL+"/rpc", bytes.NewReader(wireReq))
	if err != nil {
		return nil, err
	}
	httpReq.Header.Set("Content-Type", "application/json")

	httpResp, err := c.http.Do(httpReq)
	if err != nil {
		return nil, &transientTransportError{err: fmt.Errorf("rpc request to %s failed: %w", c.ep.Raw, err)}
	}
	defer func() { _ = httpResp.Body.Close() }()

	body, err := io.ReadAll(io.LimitReader(httpResp.Body, 32*1024*1024))
	if err != nil {
		return nil, &transientTransportError{err: fmt.Errorf("read rpc response failed: %w", err)}
	}

	msg, decErr := jsonrpc.DecodeMessage(body)
	if decErr != nil {
		return nil, fmt.Errorf("rpc server returned HTTP %d with invalid JSON-RPC payload: %w", httpResp.StatusCode, decErr)
	}
	resp, ok := msg.(*jsonrpc.Response)
	if !ok {
		return nil, errors.New("rpc server returned non-response JSON-RPC message")
	}
	if resp.Error != nil {
		if wireErr, ok := errors.AsType[*jsonrpc.Error](resp.Error); ok {
			return nil, &WireError{Code: wireErr.Code, Message: wireErr.Message}
		}
		return nil, fmt.Errorf("rpc error: %v", resp.Error)
	}
	return resp.Result, nil
}

// ExecStream calls POST /stream and invokes onFrame for each NDJSON line as it arrives.
func (c *Client) ExecStream(ctx context.Context, p ExecParams, onFrame func(line []byte) error) error {
	for line, err := range c.StreamFrames(ctx, p) {
		if err != nil {
			return err
		}
		if err := onFrame(line); err != nil {
			return err
		}
	}
	return nil
}

// StreamFrames returns a Go 1.27 push iterator yielding each NDJSON frame from
// POST /stream as it arrives; breaking early cancels the underlying HTTP stream.
func (c *Client) StreamFrames(ctx context.Context, p ExecParams) iter.Seq2[[]byte, error] {
	return func(yield func([]byte, error) bool) {
		p.OutputFormat = "ndjson"
		wireReq, err := json.Marshal(p)
		if err != nil {
			yield(nil, err)
			return
		}
		streamCtx, cancel := context.WithCancel(ctx)
		defer cancel()

		httpReq, err := http.NewRequestWithContext(streamCtx, http.MethodPost, c.ep.BaseURL+"/stream", bytes.NewReader(wireReq))
		if err != nil {
			yield(nil, err)
			return
		}
		httpReq.Header.Set("Content-Type", "application/json")

		httpResp, err := c.http.Do(httpReq)
		if err != nil {
			yield(nil, fmt.Errorf("rpc stream request to %s failed: %w", c.ep.Raw, err))
			return
		}
		defer func() { _ = httpResp.Body.Close() }()

		if httpResp.StatusCode != http.StatusOK {
			body, _ := io.ReadAll(io.LimitReader(httpResp.Body, 64*1024))
			yield(nil, fmt.Errorf("rpc stream failed with HTTP %d: %s", httpResp.StatusCode, string(bytes.TrimSpace(body))))
			return
		}

		sc := bufio.NewScanner(httpResp.Body)
		sc.Buffer(make([]byte, 0, 64*1024), 8*1024*1024)
		for sc.Scan() {
			line := bytes.TrimSpace(sc.Bytes())
			if len(line) == 0 {
				continue
			}
			if !yield(bytes.Clone(line), nil) {
				return
			}
		}
		if err := sc.Err(); err != nil {
			yield(nil, err)
		}
	}
}
