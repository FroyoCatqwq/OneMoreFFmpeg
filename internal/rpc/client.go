package rpc

import (
	"context"
	"crypto/tls"
	"encoding/json/jsontext"
	"iter"
	"strings"
	"time"

	apperrors "github.com/FroyoCatqwq/OneMoreFFmpeg/internal/core/errors"
	"github.com/FroyoCatqwq/OneMoreFFmpeg/pkg/rpcclient"
)

var (
	_ rpcclient.API         = (*Client)(nil)
	_ rpcclient.TypedCaller = (*Client)(nil)
)

// Client calls a OneMoreFFmpeg Connect-RPC v2 server over local IPC (Named Pipe / UDS),
// plaintext HTTP/1.1+h2c, or TLS 1.3 with automatic HTTP/3 -> HTTP/2 -> HTTP/1.1 fallback.
type Client struct {
	inner *rpcclient.Client
}

// ClientConfig configures a Connect-RPC v2 Client.
type ClientConfig struct {
	Endpoint               string
	Timeout                time.Duration
	Codec                  string // "json" (default), "cbor", or "ndjson"
	TLSConfig              *tls.Config
	CAFile                 string
	ExpectedTLSFingerprint string
	InsecureSkipVerify     bool
	DisableHTTP3           bool
	DisableHTTP2           bool
	DisableHTTP1           bool
	Proxy                  rpcclient.ProxyFunc
	AuthToken              string
	Headers                map[string]string
	DefaultTarget          rpcclient.DefaultTarget
	OnDeprecation          func(proto, warning string)
	OnDeprecatedPrefix     func(prefix, canonicalEndpoint, notice string)
	MaxRetries             int
	RetryDelay             time.Duration
	MaxRetryDelay          time.Duration
}

// NewClient constructs a Connect-RPC v2 Client.
func NewClient(cfg ClientConfig) (*Client, error) {
	ep, err := ParseEndpoint(cfg.Endpoint)
	if err != nil {
		return nil, err
	}
	timeout := cfg.Timeout
	if timeout <= 0 {
		timeout = 30 * time.Second
	}
	inner, err := rpcclient.New(rpcclient.Config{
		Endpoint:               ep,
		Timeout:                timeout,
		Codec:                  cfg.Codec,
		TLSConfig:              cfg.TLSConfig,
		CAFile:                 cfg.CAFile,
		ExpectedTLSFingerprint: cfg.ExpectedTLSFingerprint,
		InsecureSkipVerify:     cfg.InsecureSkipVerify,
		DisableHTTP3:           cfg.DisableHTTP3,
		DisableHTTP2:           cfg.DisableHTTP2,
		DisableHTTP1:           cfg.DisableHTTP1,
		Proxy:                  cfg.Proxy,
		AuthToken:              cfg.AuthToken,
		Headers:                cfg.Headers,
		DefaultTarget:          cfg.DefaultTarget,
		OnDeprecation:          cfg.OnDeprecation,
		OnDeprecatedPrefix:     cfg.OnDeprecatedPrefix,
		MaxRetries:             cfg.MaxRetries,
		RetryDelay:             cfg.RetryDelay,
		MaxRetryDelay:          cfg.MaxRetryDelay,
	})
	if err != nil {
		return nil, apperrors.New(apperrors.E1001, err.Error())
	}
	return &Client{inner: inner}, nil
}

// Endpoint returns the parsed and normalized endpoint metadata for this client.
func (c *Client) Endpoint() Endpoint {
	if c.inner == nil {
		return Endpoint{}
	}
	return c.inner.Endpoint()
}

// NegotiatedProtocol returns the active wire protocol ("h3", "h2", "http/1.1", "pipe", "unix").
func (c *Client) NegotiatedProtocol() string {
	if c.inner == nil {
		return ""
	}
	return c.inner.NegotiatedProtocol()
}

// Close releases idle HTTP and QUIC/HTTP3 connections held by the client.
func (c *Client) Close() {
	if c.inner != nil {
		c.inner.Close()
	}
}

func (c *Client) Healthz(ctx context.Context) (*PingResult, error) {
	res, err := c.inner.Healthz(ctx)
	return res, wrapClientErr(err)
}

func (c *Client) DiscoverCapabilities(ctx context.Context) (*rpcclient.ServerCapabilities, error) {
	res, err := c.inner.DiscoverCapabilities(ctx)
	return res, wrapClientErr(err)
}

func (c *Client) RefreshCapabilities(ctx context.Context) (*rpcclient.ServerCapabilities, error) {
	res, err := c.inner.RefreshCapabilities(ctx)
	return res, wrapClientErr(err)
}

func (c *Client) SupportsMethod(ctx context.Context, nameOrProcedure string) (bool, error) {
	ok, err := c.inner.SupportsMethod(ctx, nameOrProcedure)
	return ok, wrapClientErr(err)
}

func (c *Client) SupportsFeature(ctx context.Context, feature string) (bool, error) {
	ok, err := c.inner.SupportsFeature(ctx, feature)
	return ok, wrapClientErr(err)
}

func (c *Client) Ping(ctx context.Context) (*PingResult, error) {
	res, err := c.inner.Ping(ctx)
	return res, wrapClientErr(err)
}

func (c *Client) Methods(ctx context.Context) ([]MethodInfo, error) {
	res, err := c.inner.Methods(ctx)
	return res, wrapClientErr(err)
}

func (c *Client) Exec(ctx context.Context, p ExecParams) (*ExecResult, error) {
	res, err := c.inner.Exec(ctx, p)
	return res, wrapClientErr(err)
}

func (c *Client) Version(ctx context.Context, p SimpleQueryParams) (*ExecResult, error) {
	res, err := c.inner.Version(ctx, p)
	return res, wrapClientErr(err)
}

func (c *Client) Hardware(ctx context.Context, p SimpleQueryParams) (*ExecResult, error) {
	res, err := c.inner.Hardware(ctx, p)
	return res, wrapClientErr(err)
}

func (c *Client) Detect(ctx context.Context, p DetectParams) (*ExecResult, error) {
	res, err := c.inner.Detect(ctx, p)
	return res, wrapClientErr(err)
}

func (c *Client) Doctor(ctx context.Context, p SimpleQueryParams) (*ExecResult, error) {
	res, err := c.inner.Doctor(ctx, p)
	return res, wrapClientErr(err)
}

func (c *Client) Validate(ctx context.Context, p ValidateParams) (*ExecResult, error) {
	res, err := c.inner.Validate(ctx, p)
	return res, wrapClientErr(err)
}

func (c *Client) CapabilitiesList(ctx context.Context, p CapabilitiesListParams) (*ExecResult, error) {
	res, err := c.inner.CapabilitiesList(ctx, p)
	return res, wrapClientErr(err)
}

func (c *Client) CapabilitiesTopic(ctx context.Context, p CapabilitiesTopicParams) (*ExecResult, error) {
	res, err := c.inner.CapabilitiesTopic(ctx, p)
	return res, wrapClientErr(err)
}

func (c *Client) CapabilitiesOptions(ctx context.Context, p CapabilitiesOptionsParams) (*ExecResult, error) {
	res, err := c.inner.CapabilitiesOptions(ctx, p)
	return res, wrapClientErr(err)
}

func (c *Client) CapabilitiesProfile(ctx context.Context, p CapabilitiesProfileParams) (*ExecResult, error) {
	res, err := c.inner.CapabilitiesProfile(ctx, p)
	return res, wrapClientErr(err)
}

func (c *Client) CapabilitiesCommonArgs(ctx context.Context, p CapabilitiesCommonArgsParams) (*ExecResult, error) {
	res, err := c.inner.CapabilitiesCommonArgs(ctx, p)
	return res, wrapClientErr(err)
}

func (c *Client) CapabilitiesInspect(ctx context.Context, p CapabilitiesInspectParams) (*ExecResult, error) {
	res, err := c.inner.CapabilitiesInspect(ctx, p)
	return res, wrapClientErr(err)
}

func (c *Client) CapabilitiesBatch(ctx context.Context, p CapabilitiesBatchParams) (*ExecResult, error) {
	res, err := c.inner.CapabilitiesBatch(ctx, p)
	return res, wrapClientErr(err)
}

func (c *Client) CapabilitiesCheckArgs(ctx context.Context, p CapabilitiesCheckArgsParams) (*ExecResult, error) {
	res, err := c.inner.CapabilitiesCheckArgs(ctx, p)
	return res, wrapClientErr(err)
}

func (c *Client) Preflight(ctx context.Context, p PreflightParams) (*ExecResult, error) {
	res, err := c.inner.Preflight(ctx, p)
	return res, wrapClientErr(err)
}

func (c *Client) Call(ctx context.Context, method string, params any, out any) error {
	return wrapClientErr(c.inner.Call(ctx, method, params, out))
}

func (c *Client) CallRaw(ctx context.Context, method string, params any) (jsontext.Value, error) {
	raw, err := c.inner.CallRaw(ctx, method, params)
	return raw, wrapClientErr(err)
}

func (c *Client) ExecStream(ctx context.Context, p ExecParams, onFrame func(line []byte) error) error {
	return wrapClientErr(c.inner.ExecStream(ctx, p, onFrame))
}

func (c *Client) StreamFrames(ctx context.Context, p ExecParams) iter.Seq2[[]byte, error] {
	return func(yield func([]byte, error) bool) {
		for line, err := range c.inner.StreamFrames(ctx, p) {
			if !yield(line, wrapClientErr(err)) {
				return
			}
		}
	}
}

func (c *Client) PreflightStream(ctx context.Context, p PreflightParams) iter.Seq2[[]byte, error] {
	return func(yield func([]byte, error) bool) {
		for line, err := range c.inner.PreflightStream(ctx, p) {
			if !yield(line, wrapClientErr(err)) {
				return
			}
		}
	}
}

func (c *Client) StreamRawNDJSON(ctx context.Context, method string, params any) iter.Seq2[[]byte, error] {
	return func(yield func([]byte, error) bool) {
		for line, err := range c.inner.StreamRawNDJSON(ctx, method, params) {
			if !yield(line, wrapClientErr(err)) {
				return
			}
		}
	}
}

func (c *Client) LastDeprecationWarning() string {
	if c.inner == nil {
		return ""
	}
	return c.inner.LastDeprecationWarning()
}

func wrapClientErr(err error) error {
	if err == nil {
		return nil
	}
	if _, ok := apperrors.As(err); ok {
		return err
	}
	if strings.HasPrefix(err.Error(), "invalid JSON params:") {
		return apperrors.New(apperrors.E7005, err.Error())
	}
	return apperrors.New(apperrors.E1001, err.Error())
}
