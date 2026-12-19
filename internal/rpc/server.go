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
	"os"
	"runtime"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/core/buildinfo"
	apperrors "github.com/FroyoCatqwq/OneMoreFFmpeg/internal/core/errors"
	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/infra/fsatomic"
	"github.com/modelcontextprotocol/go-sdk/jsonrpc"
)

const (
	defaultMaxBodyBytes    = 4 * 1024 * 1024 // 4 MiB
	defaultMaxConcurrent   = 16
	defaultRequestTimeout  = 60 * time.Second
	defaultReadHeaderTime  = 10 * time.Second
	maxCapturedStderrBytes = 16 * 1024
)

// ServerConfig configures a unified local IPC / plaintext HTTP JSON-RPC 2.0 server.
type ServerConfig struct {
	Listen         string
	InsecureHTTP   bool
	MaxConcurrent  int
	RequestTimeout time.Duration
	IdleTimeout    time.Duration
	MaxBodyBytes   int64
	ReadyFile      string
	Version        buildinfo.Info
	Executor       CommandExecutor
	Stderr         io.Writer
}

// Server serves JSON-RPC 2.0 (/rpc), NDJSON streaming (/stream), and health (/healthz)
// over Named Pipe, Unix Domain Socket, or plaintext HTTP/1.1 + h2c.
type Server struct {
	cfg           ServerConfig
	ep            Endpoint
	boundEndpoint string
	sem           chan struct{}
	lastActivity  atomic.Int64
}

// NewServer validates configuration and builds a Server ready to Serve(ctx).
func NewServer(cfg ServerConfig) (*Server, error) {
	if runtime.GOOS == "darwin" {
		return nil, apperrors.New(apperrors.E1001,
			"one-more-ffmpeg serve is not supported on macOS (client-only platform); run serve on Linux or Windows and connect with one-more-ffmpeg client")
	}
	if cfg.Executor == nil {
		return nil, apperrors.New(apperrors.E9001, "rpc server requires a non-nil CommandExecutor")
	}
	ep, err := ParseEndpoint(cfg.Listen)
	if err != nil {
		return nil, err
	}
	if ep.Kind == TransportHTTP && !cfg.InsecureHTTP {
		return nil, apperrors.New(apperrors.E1001,
			"plaintext HTTP server requires explicit --insecure-http (or OMF_INSECURE_HTTP=1); TLS 1.3 + HTTP/3 will be added before stable v1.4.0. For local-only IPC, use --listen local")
	}
	if cfg.MaxConcurrent <= 0 {
		cfg.MaxConcurrent = defaultMaxConcurrent
	}
	if cfg.RequestTimeout <= 0 {
		cfg.RequestTimeout = defaultRequestTimeout
	}
	if cfg.MaxBodyBytes <= 0 {
		cfg.MaxBodyBytes = defaultMaxBodyBytes
	}
	if cfg.Stderr == nil {
		cfg.Stderr = os.Stderr
	}
	s := &Server{
		cfg: cfg,
		ep:  ep,
		sem: make(chan struct{}, cfg.MaxConcurrent),
	}
	s.touchActivity()
	return s, nil
}

func (s *Server) touchActivity() {
	s.lastActivity.Store(time.Now().UnixNano())
}

// Serve binds the listener, emits startup/security notices, optionally writes
// --ready-file, and serves until ctx is cancelled or idle timeout fires.
func (s *Server) Serve(ctx context.Context) error {
	ln, bound, cleanup, err := ListenEndpoint(s.ep)
	if err != nil {
		return err
	}
	defer cleanup()
	s.boundEndpoint = bound

	s.emitStartupNotices()

	if s.cfg.ReadyFile != "" {
		ready := ReadyInfo{
			Protocol:  ProtocolVersion,
			Version:   s.cfg.Version.Version,
			Transport: s.ep.Kind,
			Endpoint:  bound,
			PID:       os.Getpid(),
			StartedAt: time.Now().UTC().Format(time.RFC3339),
		}
		raw, err := json.MarshalIndent(ready, "", "  ")
		if err != nil {
			_ = ln.Close()
			return err
		}
		if err := fsatomic.WriteFile(s.cfg.ReadyFile, append(raw, '\n'), 0o644); err != nil {
			_ = ln.Close()
			return apperrors.New(apperrors.E1001, fmt.Sprintf("write ready-file %s failed: %v", s.cfg.ReadyFile, err))
		}
		defer func() { _ = os.Remove(s.cfg.ReadyFile) }()
	}

	mux := http.NewServeMux()
	mux.HandleFunc("/healthz", s.withCORS(s.handleHealthz))
	mux.HandleFunc("/rpc", s.withCORS(s.handleRPC))
	mux.HandleFunc("/stream", s.withCORS(s.handleStream))

	protocols := new(http.Protocols)
	protocols.SetHTTP1(true)
	if s.ep.Kind == TransportHTTP {
		// Enable unencrypted HTTP/2 (h2c) alongside HTTP/1.1 for plaintext HTTP testing.
		protocols.SetUnencryptedHTTP2(true)
	}

	httpSrv := &http.Server{
		Handler:           mux,
		ReadHeaderTimeout: defaultReadHeaderTime,
		Protocols:         protocols,
	}

	serveCtx, cancelServe := context.WithCancel(ctx)
	defer cancelServe()

	if s.cfg.IdleTimeout > 0 {
		go func() {
			ticker := time.NewTicker(max(s.cfg.IdleTimeout/4, 100*time.Millisecond))
			defer ticker.Stop()
			for {
				select {
				case <-serveCtx.Done():
					return
				case <-ticker.C:
					last := time.Unix(0, s.lastActivity.Load())
					if time.Since(last) >= s.cfg.IdleTimeout {
						_, _ = fmt.Fprintf(s.cfg.Stderr, "one-more-ffmpeg serve: idle timeout (%s) reached, shutting down\n", s.cfg.IdleTimeout)
						cancelServe()
						return
					}
				}
			}
		}()
	}

	errCh := make(chan error, 1)
	go func() {
		if err := httpSrv.Serve(ln); err != nil && !errors.Is(err, http.ErrServerClosed) {
			errCh <- err
			return
		}
		errCh <- nil
	}()

	select {
	case <-serveCtx.Done():
		shutCtx, cancelShut := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancelShut()
		_ = httpSrv.Shutdown(shutCtx)
		return <-errCh
	case err := <-errCh:
		return err
	}
}

func (s *Server) emitStartupNotices() {
	if s.ep.Kind == TransportHTTP {
		if !s.ep.IsLoopback {
			_, _ = fmt.Fprintf(s.cfg.Stderr,
				"SECURITY WARNING [OMF-W1008]: Plaintext HTTP server listening on non-loopback address %s.\n"+
					"  DO NOT expose this port on the public internet! Traffic is UNENCRYPTED and UNAUTHENTICATED.\n"+
					"  Use only on trusted private LANs or behind a TLS reverse proxy until TLS 1.3 + HTTP/3 and auth land in future releases.\n",
				s.boundEndpoint)
		} else {
			_, _ = fmt.Fprintf(s.cfg.Stderr,
				"WARNING [OMF-W1008]: Running plaintext HTTP server on %s (development/testing mode; no TLS encryption and no authentication).\n",
				s.boundEndpoint)
		}
	}
	_, _ = fmt.Fprintf(s.cfg.Stderr, "one-more-ffmpeg serve ready: endpoint=%s transport=%s protocol=%s\n",
		s.boundEndpoint, s.ep.Kind, ProtocolVersion)
}

func (s *Server) withCORS(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Access-Control-Allow-Origin", "*")
		w.Header().Set("Access-Control-Allow-Methods", "GET, POST, OPTIONS")
		w.Header().Set("Access-Control-Allow-Headers", "Content-Type, Accept")
		if r.Method == http.MethodOptions {
			w.WriteHeader(http.StatusNoContent)
			return
		}
		next(w, r)
	}
}

func (s *Server) handleHealthz(w http.ResponseWriter, r *http.Request) {
	s.touchActivity()
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	res := s.pingPayload()
	_ = json.NewEncoder(w).Encode(res)
}

func (s *Server) pingPayload() PingResult {
	return PingResult{
		OK:         true,
		Status:     "ready",
		Protocol:   ProtocolVersion,
		Version:    s.cfg.Version.Version,
		Transport:  s.ep.Kind,
		Endpoint:   s.boundEndpoint,
		ServerTime: time.Now().UTC().Format(time.RFC3339),
	}
}

func (s *Server) handleRPC(w http.ResponseWriter, r *http.Request) {
	s.touchActivity()
	if r.Method != http.MethodPost {
		w.Header().Set("Allow", http.MethodPost)
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}

	r.Body = http.MaxBytesReader(w, r.Body, s.cfg.MaxBodyBytes)
	body, err := io.ReadAll(r.Body)
	if err != nil {
		writeJSONRPCErrorHTTP(w, http.StatusRequestEntityTooLarge, jsonrpc.ID{}, jsonrpc.CodeParseError, "request body read failed: "+err.Error())
		return
	}
	trimmed := bytes.TrimSpace(body)
	if len(trimmed) == 0 {
		writeJSONRPCErrorHTTP(w, http.StatusBadRequest, jsonrpc.ID{}, jsonrpc.CodeParseError, "empty request body")
		return
	}

	// JSON-RPC 2.0 batch support.
	if trimmed[0] == '[' {
		var rawItems []json.RawMessage
		if err := json.Unmarshal(trimmed, &rawItems); err != nil {
			writeJSONRPCErrorHTTP(w, http.StatusBadRequest, jsonrpc.ID{}, jsonrpc.CodeParseError, "invalid JSON batch: "+err.Error())
			return
		}
		if len(rawItems) == 0 {
			writeJSONRPCErrorHTTP(w, http.StatusBadRequest, jsonrpc.ID{}, jsonrpc.CodeInvalidRequest, "empty JSON-RPC batch")
			return
		}
		if len(rawItems) > 64 {
			writeJSONRPCErrorHTTP(w, http.StatusBadRequest, jsonrpc.ID{}, jsonrpc.CodeInvalidRequest, "JSON-RPC batch size exceeds limit (64)")
			return
		}
		responses := make([]json.RawMessage, 0, len(rawItems))
		var mu sync.Mutex
		var wg sync.WaitGroup
		for _, raw := range rawItems {
			wg.Go(func() {
				resp := s.dispatchSingleRaw(r.Context(), raw)
				if resp == nil {
					return
				}
				encoded, encErr := jsonrpc.EncodeMessage(resp)
				if encErr != nil {
					return
				}
				mu.Lock()
				responses = append(responses, json.RawMessage(encoded))
				mu.Unlock()
			})
		}
		wg.Wait()
		if len(responses) == 0 {
			w.WriteHeader(http.StatusNoContent)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(responses)
		return
	}

	resp := s.dispatchSingleRaw(r.Context(), trimmed)
	if resp == nil {
		w.WriteHeader(http.StatusNoContent)
		return
	}
	encoded, err := jsonrpc.EncodeMessage(resp)
	if err != nil {
		writeJSONRPCErrorHTTP(w, http.StatusInternalServerError, resp.ID, jsonrpc.CodeInternalError, "encode response failed")
		return
	}
	w.Header().Set("Content-Type", "application/json")
	_, _ = w.Write(encoded)
}

func (s *Server) dispatchSingleRaw(ctx context.Context, raw []byte) *jsonrpc.Response {
	msg, err := jsonrpc.DecodeMessage(raw)
	if err != nil {
		return &jsonrpc.Response{
			Error: &jsonrpc.Error{
				Code:    jsonrpc.CodeParseError,
				Message: "invalid JSON-RPC 2.0 message: " + err.Error(),
			},
		}
	}
	req, ok := msg.(*jsonrpc.Request)
	if !ok {
		return &jsonrpc.Response{
			Error: &jsonrpc.Error{
				Code:    jsonrpc.CodeInvalidRequest,
				Message: "expected JSON-RPC 2.0 request object",
			},
		}
	}
	if strings.TrimSpace(req.Method) == "" {
		if !req.ID.IsValid() {
			return nil
		}
		return &jsonrpc.Response{
			ID: req.ID,
			Error: &jsonrpc.Error{
				Code:    jsonrpc.CodeInvalidRequest,
				Message: "method is required",
			},
		}
	}

	// Acquire concurrency slot.
	select {
	case s.sem <- struct{}{}:
		defer func() { <-s.sem }()
	case <-ctx.Done():
		if !req.ID.IsValid() {
			return nil
		}
		return &jsonrpc.Response{
			ID: req.ID,
			Error: &jsonrpc.Error{
				Code:    jsonrpc.CodeInternalError,
				Message: "request cancelled while waiting for concurrency slot",
			},
		}
	}

	result, rpcErr := s.invokeMethod(ctx, req.Method, req.Params)
	if !req.ID.IsValid() {
		// JSON-RPC 2.0 notification: no response emitted.
		return nil
	}
	if rpcErr != nil {
		return &jsonrpc.Response{ID: req.ID, Error: rpcErr}
	}
	encodedResult, err := json.Marshal(result)
	if err != nil {
		return &jsonrpc.Response{
			ID: req.ID,
			Error: &jsonrpc.Error{
				Code:    jsonrpc.CodeInternalError,
				Message: "marshal result failed: " + err.Error(),
			},
		}
	}
	return &jsonrpc.Response{
		ID:     req.ID,
		Result: json.RawMessage(encodedResult),
	}
}

func (s *Server) invokeMethod(ctx context.Context, method string, rawParams json.RawMessage) (any, *jsonrpc.Error) {
	switch method {
	case "omf.ping":
		return s.pingPayload(), nil

	case "omf.methods":
		return map[string]any{
			"protocol": ProtocolVersion,
			"methods":  MethodCatalog(),
		}, nil

	case "omf.exec":
		var p ExecParams
		if err := decodeParams(rawParams, &p); err != nil {
			return nil, &jsonrpc.Error{Code: jsonrpc.CodeInvalidParams, Message: err.Error()}
		}
		return s.executeCommand(ctx, p)

	case "omf.version":
		var p SimpleQueryParams
		if err := decodeParams(rawParams, &p); err != nil {
			return nil, &jsonrpc.Error{Code: jsonrpc.CodeInvalidParams, Message: err.Error()}
		}
		return s.executeCommand(ctx, ExecParams{
			Args: []string{"version"}, OutputFormat: "json", Detail: p.Detail, Where: p.Where, NoCache: p.NoCache,
		})

	case "omf.hardware":
		var p SimpleQueryParams
		if err := decodeParams(rawParams, &p); err != nil {
			return nil, &jsonrpc.Error{Code: jsonrpc.CodeInvalidParams, Message: err.Error()}
		}
		return s.executeCommand(ctx, ExecParams{
			Args: []string{"hardware"}, OutputFormat: "json", Detail: p.Detail, Where: p.Where, NoCache: p.NoCache,
		})

	case "omf.detect":
		var p SimpleQueryParams
		if err := decodeParams(rawParams, &p); err != nil {
			return nil, &jsonrpc.Error{Code: jsonrpc.CodeInvalidParams, Message: err.Error()}
		}
		return s.executeCommand(ctx, ExecParams{
			Args: []string{"detect"}, OutputFormat: "json", Detail: p.Detail, Where: p.Where, NoCache: p.NoCache,
		})

	case "omf.doctor":
		var p SimpleQueryParams
		if err := decodeParams(rawParams, &p); err != nil {
			return nil, &jsonrpc.Error{Code: jsonrpc.CodeInvalidParams, Message: err.Error()}
		}
		return s.executeCommand(ctx, ExecParams{
			Args: []string{"doctor"}, OutputFormat: "json", Detail: p.Detail, Where: p.Where, NoCache: p.NoCache,
		})

	case "omf.capabilities.list":
		var p CapabilitiesListParams
		if err := decodeParams(rawParams, &p); err != nil {
			return nil, &jsonrpc.Error{Code: jsonrpc.CodeInvalidParams, Message: err.Error()}
		}
		args := []string{"capabilities"}
		if strings.TrimSpace(p.Kind) != "" {
			args = append(args, strings.TrimSpace(p.Kind))
		}
		if p.Dir != "" {
			args = append(args, "--dir", p.Dir)
		}
		if p.FFmpeg != "" {
			args = append(args, "--ffmpeg", p.FFmpeg)
		}
		return s.executeCommand(ctx, ExecParams{
			Args: args, OutputFormat: "json", Detail: p.Detail, Where: p.Where, Limit: p.Limit, Cursor: p.Cursor, NoCache: p.NoCache,
		})

	case "omf.preflight":
		var p PreflightParams
		if err := decodeParams(rawParams, &p); err != nil {
			return nil, &jsonrpc.Error{Code: jsonrpc.CodeInvalidParams, Message: err.Error()}
		}
		args := []string{"preflight"}
		if p.Format != "" {
			args = append(args, "--format", p.Format)
		}
		if p.Codecs != "" {
			args = append(args, "--codecs", p.Codecs)
		}
		if p.Input != "" {
			args = append(args, "--input", p.Input)
		}
		if p.Dir != "" {
			args = append(args, "--dir", p.Dir)
		}
		if p.FFmpeg != "" {
			args = append(args, "--ffmpeg", p.FFmpeg)
		}
		return s.executeCommand(ctx, ExecParams{
			Args: args, OutputFormat: "json", Detail: p.Detail, Where: p.Where, NoCache: p.NoCache,
		})

	default:
		return nil, &jsonrpc.Error{
			Code:    jsonrpc.CodeMethodNotFound,
			Message: fmt.Sprintf("unknown method %q", method),
		}
	}
}

func decodeParams(raw json.RawMessage, dst any) error {
	trimmed := bytes.TrimSpace(raw)
	if len(trimmed) == 0 || bytes.Equal(trimmed, []byte("null")) {
		return nil
	}
	dec := json.NewDecoder(bytes.NewReader(trimmed))
	dec.DisallowUnknownFields()
	if err := dec.Decode(dst); err != nil {
		return fmt.Errorf("invalid params: %w", err)
	}
	return nil
}

func (s *Server) buildCLIArgs(p ExecParams, defaultFormat string) ([]string, string, *jsonrpc.Error) {
	if len(p.Args) == 0 {
		return nil, "", &jsonrpc.Error{Code: jsonrpc.CodeInvalidParams, Message: "args must not be empty"}
	}
	first := strings.TrimSpace(p.Args[0])
	if first == "" {
		return nil, "", &jsonrpc.Error{Code: jsonrpc.CodeInvalidParams, Message: "args[0] must not be empty"}
	}
	// Block recursive daemon/client invocations inside the RPC server.
	if first == "serve" || first == "client" {
		return nil, "", &jsonrpc.Error{Code: jsonrpc.CodeInvalidParams, Message: fmt.Sprintf("command %q cannot be invoked recursively over RPC", first)}
	}
	// Block --output file writes via RPC to avoid arbitrary server-side file writes.
	for _, a := range p.Args {
		if a == "--output" || strings.HasPrefix(a, "--output=") {
			return nil, "", &jsonrpc.Error{Code: jsonrpc.CodeInvalidParams, Message: "--output file writes are not permitted over RPC"}
		}
	}

	format := strings.TrimSpace(p.OutputFormat)
	if format == "" {
		format = defaultFormat
	}
	switch format {
	case "json", "ndjson", "text":
	default:
		return nil, "", &jsonrpc.Error{Code: jsonrpc.CodeInvalidParams, Message: fmt.Sprintf("unsupported RPC output_format %q (use json, ndjson, or text)", format)}
	}

	hasFlag := func(name string) bool {
		return slices.ContainsFunc(p.Args, func(a string) bool {
			return a == name || strings.HasPrefix(a, name+"=")
		})
	}
	// Global v2 flags must precede the subcommand for urfave/cli/v3 root flag parsing.
	args := []string{"one-more-ffmpeg"}
	if !hasFlag("--output-format") && format != "text" {
		args = append(args, "--output-format", format)
	}
	if p.Detail != "" && !hasFlag("--detail") {
		args = append(args, "--detail", p.Detail)
	}
	if p.Where != "" && !hasFlag("--where") {
		args = append(args, "--where", p.Where)
	}
	if p.Limit > 0 && !hasFlag("--limit") {
		args = append(args, "--limit", fmt.Sprintf("%d", p.Limit))
	}
	if p.Cursor != "" && !hasFlag("--cursor") {
		args = append(args, "--cursor", p.Cursor)
	}
	if p.NoCache && !hasFlag("--no-cache") {
		args = append(args, "--no-cache")
	}
	args = append(args, p.Args...)
	return args, format, nil
}

func (s *Server) executeCommand(ctx context.Context, p ExecParams) (*ExecResult, *jsonrpc.Error) {
	cliArgs, format, rpcErr := s.buildCLIArgs(p, "json")
	if rpcErr != nil {
		return nil, rpcErr
	}
	timeout := s.cfg.RequestTimeout
	if p.TimeoutMS > 0 {
		reqT := time.Duration(p.TimeoutMS) * time.Millisecond
		if reqT < timeout {
			timeout = reqT
		}
	}
	execCtx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()

	var stdout, stderr bytes.Buffer
	start := time.Now()
	exitCode := s.cfg.Executor(execCtx, cliArgs, &stdout, &stderr)
	durMS := time.Since(start).Milliseconds()

	stderrText := stderr.String()
	if len(stderrText) > maxCapturedStderrBytes {
		stderrText = stderrText[:maxCapturedStderrBytes] + "\n...(truncated)"
	}

	res := &ExecResult{
		ExitCode:   exitCode,
		Format:     format,
		Stderr:     stderrText,
		DurationMS: durMS,
	}

	rawOut := bytes.TrimSpace(stdout.Bytes())
	switch format {
	case "json":
		if len(rawOut) > 0 && json.Valid(rawOut) {
			res.Payload = json.RawMessage(bytes.Clone(rawOut))
		} else {
			res.Text = string(rawOut)
		}
	case "ndjson":
		sc := bufio.NewScanner(bytes.NewReader(rawOut))
		sc.Buffer(make([]byte, 0, 64*1024), 8*1024*1024)
		for sc.Scan() {
			line := bytes.TrimSpace(sc.Bytes())
			if len(line) == 0 {
				continue
			}
			if json.Valid(line) {
				res.Frames = append(res.Frames, json.RawMessage(bytes.Clone(line)))
			}
		}
	default:
		res.Text = stdout.String()
	}
	return res, nil
}

// handleStream executes an omf command with --output-format ndjson and flushes
// each NDJSON frame immediately to the HTTP response stream.
func (s *Server) handleStream(w http.ResponseWriter, r *http.Request) {
	s.touchActivity()
	if r.Method != http.MethodPost {
		w.Header().Set("Allow", http.MethodPost)
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, s.cfg.MaxBodyBytes)
	body, err := io.ReadAll(r.Body)
	if err != nil {
		writeJSONRPCErrorHTTP(w, http.StatusRequestEntityTooLarge, jsonrpc.ID{}, jsonrpc.CodeParseError, err.Error())
		return
	}
	var p ExecParams
	if err := decodeParams(body, &p); err != nil {
		writeJSONRPCErrorHTTP(w, http.StatusBadRequest, jsonrpc.ID{}, jsonrpc.CodeInvalidParams, err.Error())
		return
	}
	p.OutputFormat = "ndjson"
	cliArgs, _, rpcErr := s.buildCLIArgs(p, "ndjson")
	if rpcErr != nil {
		writeJSONRPCErrorHTTP(w, http.StatusBadRequest, jsonrpc.ID{}, rpcErr.Code, rpcErr.Message)
		return
	}

	select {
	case s.sem <- struct{}{}:
		defer func() { <-s.sem }()
	case <-r.Context().Done():
		return
	}

	timeout := s.cfg.RequestTimeout
	if p.TimeoutMS > 0 {
		if reqT := time.Duration(p.TimeoutMS) * time.Millisecond; reqT < timeout {
			timeout = reqT
		}
	}
	execCtx, cancel := context.WithTimeout(r.Context(), timeout)
	defer cancel()

	w.Header().Set("Content-Type", "application/x-ndjson")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(http.StatusOK)

	flusher, _ := w.(http.Flusher)
	fw := &flushingWriter{w: w, flusher: flusher}
	var stderr bytes.Buffer
	_ = s.cfg.Executor(execCtx, cliArgs, fw, &stderr)
}

type flushingWriter struct {
	w       io.Writer
	flusher http.Flusher
}

func (f *flushingWriter) Write(p []byte) (int, error) {
	n, err := f.w.Write(p)
	if f.flusher != nil {
		f.flusher.Flush()
	}
	return n, err
}

func writeJSONRPCErrorHTTP(w http.ResponseWriter, status int, id jsonrpc.ID, code int64, msg string) {
	resp := &jsonrpc.Response{
		ID:    id,
		Error: &jsonrpc.Error{Code: code, Message: msg},
	}
	encoded, err := jsonrpc.EncodeMessage(resp)
	if err != nil {
		http.Error(w, msg, status)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_, _ = w.Write(encoded)
}
