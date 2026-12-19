package rpc

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"sync/atomic"
	"time"

	apperrors "github.com/FroyoCatqwq/OneMoreFFmpeg/internal/core/errors"
	"github.com/modelcontextprotocol/go-sdk/jsonrpc"
)

// Client calls a OneMoreFFmpeg local IPC or remote HTTP JSON-RPC 2.0 server.
type Client struct {
	ep     Endpoint
	http   *http.Client
	nextID atomic.Int64
}

// ClientConfig configures a Client.
type ClientConfig struct {
	Endpoint string
	Timeout  time.Duration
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
	return &Client{
		ep:   ep,
		http: hc,
	}, nil
}

// Close releases idle connections held by the underlying HTTP transport.
func (c *Client) Close() {
	if c.http != nil {
		c.http.CloseIdleConnections()
	}
}

func (c *Client) applyHeaders(req *http.Request) {
	req.Header.Set("Content-Type", "application/json")
}

// Ping invokes omf.ping over JSON-RPC 2.0.
func (c *Client) Ping(ctx context.Context) (*PingResult, error) {
	var out PingResult
	if err := c.Call(ctx, "omf.ping", nil, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

// Methods invokes omf.methods over JSON-RPC 2.0.
func (c *Client) Methods(ctx context.Context) ([]MethodInfo, error) {
	var out struct {
		Protocol string       `json:"protocol"`
		Methods  []MethodInfo `json:"methods"`
	}
	if err := c.Call(ctx, "omf.methods", nil, &out); err != nil {
		return nil, err
	}
	return out.Methods, nil
}

// Exec invokes omf.exec over JSON-RPC 2.0.
func (c *Client) Exec(ctx context.Context, p ExecParams) (*ExecResult, error) {
	var out ExecResult
	if err := c.Call(ctx, "omf.exec", p, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

// Call invokes any JSON-RPC 2.0 method and decodes its result into out (if non-nil).
func (c *Client) Call(ctx context.Context, method string, params any, out any) error {
	raw, err := c.CallRaw(ctx, method, params)
	if err != nil {
		return err
	}
	if out != nil && len(raw) > 0 {
		if err := json.Unmarshal(raw, out); err != nil {
			return apperrors.New(apperrors.E1001, fmt.Sprintf("decode RPC result for %s failed: %v", method, err))
		}
	}
	return nil
}

// CallRaw invokes a JSON-RPC 2.0 method and returns the raw JSON result payload.
func (c *Client) CallRaw(ctx context.Context, method string, params any) (json.RawMessage, error) {
	id, err := jsonrpc.MakeID(float64(c.nextID.Add(1)))
	if err != nil {
		return nil, err
	}
	var rawParams json.RawMessage
	if params != nil {
		switch v := params.(type) {
		case json.RawMessage:
			rawParams = v
		case []byte:
			rawParams = json.RawMessage(v)
		default:
			b, err := json.Marshal(v)
			if err != nil {
				return nil, apperrors.New(apperrors.E7005, fmt.Sprintf("marshal params failed: %v", err))
			}
			rawParams = json.RawMessage(b)
		}
	}
	reqMsg := &jsonrpc.Request{
		ID:     id,
		Method: method,
		Params: rawParams,
	}
	wireReq, err := jsonrpc.EncodeMessage(reqMsg)
	if err != nil {
		return nil, err
	}

	httpReq, err := http.NewRequestWithContext(ctx, http.MethodPost, c.ep.BaseURL+"/rpc", bytes.NewReader(wireReq))
	if err != nil {
		return nil, err
	}
	c.applyHeaders(httpReq)

	httpResp, err := c.http.Do(httpReq)
	if err != nil {
		return nil, apperrors.New(apperrors.E1001, fmt.Sprintf("rpc request to %s failed: %v", c.ep.Raw, err))
	}
	defer func() { _ = httpResp.Body.Close() }()

	body, err := io.ReadAll(io.LimitReader(httpResp.Body, 32*1024*1024))
	if err != nil {
		return nil, apperrors.New(apperrors.E1001, fmt.Sprintf("read rpc response failed: %v", err))
	}

	msg, decErr := jsonrpc.DecodeMessage(body)
	if decErr != nil {
		return nil, apperrors.New(apperrors.E1001, fmt.Sprintf("rpc server returned HTTP %d with invalid JSON-RPC payload: %v", httpResp.StatusCode, decErr))
	}
	resp, ok := msg.(*jsonrpc.Response)
	if !ok {
		return nil, apperrors.New(apperrors.E1001, "rpc server returned non-response JSON-RPC message")
	}
	if resp.Error != nil {
		var wireErr *jsonrpc.Error
		if errors.As(resp.Error, &wireErr) {
			return nil, apperrors.New(apperrors.E1001, fmt.Sprintf("rpc error (%d): %s", wireErr.Code, wireErr.Message))
		}
		return nil, apperrors.New(apperrors.E1001, fmt.Sprintf("rpc error: %v", resp.Error))
	}
	return resp.Result, nil
}

// ExecStream calls POST /stream and invokes onFrame for each NDJSON line as it arrives.
func (c *Client) ExecStream(ctx context.Context, p ExecParams, onFrame func(line []byte) error) error {
	p.OutputFormat = "ndjson"
	wireReq, err := json.Marshal(p)
	if err != nil {
		return err
	}
	httpReq, err := http.NewRequestWithContext(ctx, http.MethodPost, c.ep.BaseURL+"/stream", bytes.NewReader(wireReq))
	if err != nil {
		return err
	}
	c.applyHeaders(httpReq)

	httpResp, err := c.http.Do(httpReq)
	if err != nil {
		return apperrors.New(apperrors.E1001, fmt.Sprintf("rpc stream request to %s failed: %v", c.ep.Raw, err))
	}
	defer func() { _ = httpResp.Body.Close() }()

	if httpResp.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(io.LimitReader(httpResp.Body, 64*1024))
		return apperrors.New(apperrors.E1001, fmt.Sprintf("rpc stream failed with HTTP %d: %s", httpResp.StatusCode, string(bytes.TrimSpace(body))))
	}

	sc := bufio.NewScanner(httpResp.Body)
	sc.Buffer(make([]byte, 0, 64*1024), 8*1024*1024)
	for sc.Scan() {
		line := bytes.TrimSpace(sc.Bytes())
		if len(line) == 0 {
			continue
		}
		if err := onFrame(line); err != nil {
			return err
		}
	}
	return sc.Err()
}
