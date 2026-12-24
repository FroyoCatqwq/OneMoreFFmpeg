package rpcclient

import (
	"context"
	"fmt"
	"net"
	"net/http"
	"time"
)

func newH2CAndH1Transports(
	dialFn func(ctx context.Context, network, addr string) (net.Conn, error),
	disableH2, disableH1 bool,
) (h2cTr, h1Tr *http.Transport) {
	if !disableH2 {
		h2cProtos := new(http.Protocols)
		h2cProtos.SetUnencryptedHTTP2(true)
		h2cTr = &http.Transport{
			DialContext:         dialFn,
			MaxIdleConns:        32,
			MaxIdleConnsPerHost: 16,
			IdleConnTimeout:     30 * time.Second,
			Protocols:           h2cProtos,
		}
	}
	if !disableH1 {
		h1Protos := new(http.Protocols)
		h1Protos.SetHTTP1(true)
		h1Tr = &http.Transport{
			DialContext:         dialFn,
			MaxIdleConns:        32,
			MaxIdleConnsPerHost: 16,
			IdleConnTimeout:     30 * time.Second,
			Protocols:           h1Protos,
		}
	}
	return h2cTr, h1Tr
}

func newLocalIPCClient(ep Endpoint, opts TransportOptions, timeout time.Duration) (*http.Client, *FallbackRoundTripper, error) {
	if opts.DisableHTTP2 && opts.DisableHTTP1 {
		return nil, nil, fmt.Errorf("cannot disable both HTTP/2 (h2c) and HTTP/1.1 on local IPC endpoint %s", ep.Raw)
	}
	dialFn, err := localDialContext(ep)
	if err != nil {
		return nil, nil, err
	}
	h2cTr, h1Tr := newH2CAndH1Transports(dialFn, opts.DisableHTTP2, opts.DisableHTTP1)
	fb := &FallbackRoundTripper{
		baseURL:    ep.BaseURL,
		isHTTPS:    false,
		tcp:        h1Tr,
		h2c:        h2cTr,
		h2Disabled: opts.DisableHTTP2,
		h1Disabled: opts.DisableHTTP1,
	}
	if opts.DisableHTTP1 {
		fb.useH2C = true
		fb.lastProto = "h2c"
	}
	return &http.Client{Transport: fb, Timeout: timeout}, fb, nil
}

func newPlaintextHTTPClient(ep Endpoint, opts TransportOptions, timeout time.Duration) (*http.Client, *FallbackRoundTripper, error) {
	forceH2C := ep.ForceProtocol == "h2c"
	if forceH2C && opts.DisableHTTP2 {
		return nil, nil, fmt.Errorf("h2c:// endpoint %s conflicts with --disable-http2", ep.Raw)
	}
	h1Disabled := opts.DisableHTTP1 || forceH2C
	if opts.DisableHTTP2 && h1Disabled {
		return nil, nil, fmt.Errorf("cannot disable both HTTP/2 (h2c) and HTTP/1.1 on plaintext endpoint %s", ep.Raw)
	}
	dialer := &net.Dialer{Timeout: 10 * time.Second, KeepAlive: 30 * time.Second}
	h2cTr, h1Tr := newH2CAndH1Transports(dialer.DialContext, opts.DisableHTTP2, h1Disabled)
	fb := &FallbackRoundTripper{
		baseURL:    ep.BaseURL,
		isHTTPS:    false,
		forceProto: ep.ForceProtocol,
		tcp:        h1Tr,
		h2c:        h2cTr,
		h2Disabled: opts.DisableHTTP2,
		h1Disabled: h1Disabled,
	}
	if forceH2C || h1Disabled {
		fb.useH2C = true
		fb.lastProto = "h2c"
	}
	return &http.Client{Transport: fb, Timeout: timeout}, fb, nil
}
