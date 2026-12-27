package rpcclient

import (
	"bufio"
	"bytes"
	"context"
	jsonv2 "encoding/json/v2"
	"errors"
	"fmt"
	"io"
	"iter"
	"net/http"
	"strconv"
	"time"
)

// StreamRawNDJSON invokes a OneMoreFFmpeg RPC procedure using direct raw NDJSON
// framing (`Accept: application/x-ndjson`), bypassing Connect's 5-byte binary
// envelope and yielding each newline-delimited omf.stream/v2 JSON frame as it
// arrives from the server.
func (c *Client) StreamRawNDJSON(ctx context.Context, method string, params any) iter.Seq2[[]byte, error] {
	return func(yield func([]byte, error) bool) {
		if c.http == nil {
			yield(nil, errors.New("StreamRawNDJSON requires an HTTP transport (not available with custom ConnectTransport)"))
			return
		}
		spec, _ := ResolveSpec(method)
		var bodyBytes []byte
		if params != nil {
			raw, err := jsonv2.Marshal(params)
			if err != nil {
				yield(nil, fmt.Errorf("marshal StreamRawNDJSON params for %s: %w", spec.Procedure, err))
				return
			}
			bodyBytes = raw
		} else {
			bodyBytes = []byte("{}")
		}

		req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.ep.BaseURL+spec.Procedure, bytes.NewReader(bodyBytes))
		if err != nil {
			yield(nil, fmt.Errorf("build StreamRawNDJSON request for %s: %w", spec.Procedure, err))
			return
		}
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Accept", "application/x-ndjson")
		if deadline, ok := ctx.Deadline(); ok {
			if rem := time.Until(deadline); rem > 0 {
				req.Header.Set("Connect-Timeout-Ms", strconv.FormatInt(rem.Milliseconds(), 10))
			}
		}

		resp, err := c.http.Do(req)
		if err != nil {
			yield(nil, fmt.Errorf("StreamRawNDJSON %s to %s failed: %w", spec.Procedure, c.ep.Raw, err))
			return
		}
		defer func() { _ = resp.Body.Close() }()

		if resp.StatusCode < 200 || resp.StatusCode >= 300 {
			errBody, _ := io.ReadAll(io.LimitReader(resp.Body, 16*1024))
			yield(nil, fmt.Errorf("StreamRawNDJSON %s returned HTTP %d: %s", spec.Procedure, resp.StatusCode, string(bytes.TrimSpace(errBody))))
			return
		}

		br := bufio.NewReaderSize(resp.Body, 64*1024)
		for {
			line, rerr := readBoundedNDJSONLine(br, maxCodecReadBytes)
			if rerr != nil && !errors.Is(rerr, io.EOF) {
				yield(nil, fmt.Errorf("read StreamRawNDJSON %s: %w", spec.Procedure, rerr))
				return
			}
			trimmed := bytes.TrimSpace(line)
			if len(trimmed) > 0 {
				if !yield(bytes.Clone(trimmed), nil) {
					return
				}
			}
			if errors.Is(rerr, io.EOF) {
				return
			}
		}
	}
}

func readBoundedNDJSONLine(br *bufio.Reader, maxBytes int) ([]byte, error) {
	var line []byte
	for {
		frag, err := br.ReadSlice('\n')
		if len(line)+len(frag) > maxBytes {
			return nil, fmt.Errorf("ndjson stream frame exceeds maximum size (%d bytes)", maxBytes)
		}
		line = append(line, frag...)
		if errors.Is(err, bufio.ErrBufferFull) {
			continue
		}
		return line, err
	}
}
