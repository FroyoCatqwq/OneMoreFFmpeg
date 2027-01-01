package rpc

import (
	"bytes"
	"compress/gzip"
	"context"
	"encoding/json/jsontext"
	"encoding/json/v2"
	"errors"
	"io"
	"net/http"
	"strconv"
	"strings"

	"connectrpc.com/connect/v2"
	"github.com/FroyoCatqwq/OneMoreFFmpeg/pkg/rpcclient"
)

// withRawNDJSON intercepts direct HTTP POST requests to /omf.v2.Service/* that
// explicitly negotiate raw NDJSON (`Accept: application/x-ndjson`) without a
// Connect binary stream envelope (`Content-Type: application/connect+*`).
// Each omf.stream/v2 JSON frame is flushed immediately as one newline-terminated line.
func (s *Server) withRawNDJSON(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !wantsRawNDJSONResponse(r) {
			next.ServeHTTP(w, r)
			return
		}
		s.handleRawNDJSONRequest(w, r)
	})
}

func wantsRawNDJSONResponse(r *http.Request) bool {
	if r.Method != http.MethodPost {
		return false
	}
	if !strings.HasPrefix(r.URL.Path, rpcclient.ServicePrefix) {
		return false
	}
	ct := strings.ToLower(strings.TrimSpace(r.Header.Get("Content-Type")))
	if strings.HasPrefix(ct, "application/connect+") {
		return false
	}
	accept := strings.ToLower(r.Header.Get("Accept"))
	return strings.Contains(accept, "application/x-ndjson")
}

func (s *Server) handleRawNDJSONRequest(w http.ResponseWriter, r *http.Request) {
	reqCtx, cancel := s.contextWithConnectTimeout(r)
	defer cancel()

	hdrTarget, hdrErr := parseRPCHeaderDefaultTarget(r.Header.Values)
	if hdrErr != nil {
		errStatus, errCode := connectErrToHTTP(hdrErr)
		writeNDJSONHTTPError(w, errStatus, errCode, hdrErr.Error())
		return
	}
	reqCtx = withHeaderDefaultTarget(reqCtx, hdrTarget)

	if !s.acquireSlot(reqCtx) {
		writeNDJSONHTTPError(w, http.StatusRequestTimeout, "canceled", "request cancelled while waiting for concurrency slot")
		return
	}
	defer s.releaseSlot()

	trimmed, status, code, readErr := s.readRawNDJSONBody(r)
	if readErr != nil {
		writeNDJSONHTTPError(w, status, code, readErr.Error())
		return
	}

	flusher, _ := w.(http.Flusher)
	headersWritten := false
	sendFrame := func(raw []byte) error {
		line := bytes.TrimSpace(raw)
		if len(line) == 0 {
			return nil
		}
		if !headersWritten {
			w.Header().Set("Content-Type", "application/x-ndjson; charset=utf-8")
			w.Header().Set("Cache-Control", "no-store")
			w.WriteHeader(http.StatusOK)
			headersWritten = true
		}
		if err := json.MarshalWrite(w, jsontext.Value(bytes.Clone(line))); err != nil {
			return err
		}
		if _, werr := w.Write([]byte{'\n'}); werr != nil {
			return werr
		}
		if flusher != nil {
			flusher.Flush()
		}
		return nil
	}

	runErr := s.dispatchRawNDJSON(reqCtx, r.URL.Path, trimmed, sendFrame)
	if runErr != nil && !headersWritten {
		errStatus, errCode := connectErrToHTTP(runErr)
		writeNDJSONHTTPError(w, errStatus, errCode, runErr.Error())
	}
}

func (s *Server) contextWithConnectTimeout(r *http.Request) (context.Context, context.CancelFunc) {
	raw := strings.TrimSpace(r.Header.Get("Connect-Timeout-Ms"))
	if raw == "" {
		return r.Context(), func() {}
	}
	ms, err := strconv.Atoi(raw)
	if err != nil || ms <= 0 {
		return r.Context(), func() {}
	}
	return context.WithTimeout(r.Context(), s.effectiveTimeout(ms))
}

func (s *Server) readRawNDJSONBody(r *http.Request) ([]byte, int, string, error) {
	var reader io.Reader = r.Body
	if strings.EqualFold(strings.TrimSpace(r.Header.Get("Content-Encoding")), "gzip") {
		gz, err := gzip.NewReader(r.Body)
		if err != nil {
			return nil, http.StatusBadRequest, "invalid_argument", errors.New("invalid gzip request body: " + err.Error())
		}
		defer func() { _ = gz.Close() }()
		if s.cfg.MaxBodyBytes > 0 {
			reader = io.LimitReader(gz, s.cfg.MaxBodyBytes+1)
		} else {
			reader = gz
		}
	}
	body, err := io.ReadAll(reader)
	if err != nil {
		if _, ok := errors.AsType[*http.MaxBytesError](err); ok {
			return nil, http.StatusRequestEntityTooLarge, "resource_exhausted", errors.New("request body exceeds maximum allowed size")
		}
		return nil, http.StatusBadRequest, "invalid_argument", errors.New("read request body failed: " + err.Error())
	}
	if s.cfg.MaxBodyBytes > 0 && int64(len(body)) > s.cfg.MaxBodyBytes {
		return nil, http.StatusRequestEntityTooLarge, "resource_exhausted", errors.New("decompressed request body exceeds maximum allowed size")
	}
	return bytes.TrimSpace(body), http.StatusOK, "", nil
}

func (s *Server) dispatchRawNDJSON(ctx context.Context, path string, trimmed []byte, sendFrame func([]byte) error) error {
	switch path {
	case rpcclient.SpecExecStream.Procedure:
		var p ExecParams
		if err := decodeOptionalJSON(trimmed, &p); err != nil {
			return connect.NewError(connect.CodeInvalidArgument, err.Error())
		}
		return s.streamCommand(ctx, p, sendFrame)

	case rpcclient.SpecPreflightStream.Procedure:
		var p PreflightParams
		if err := decodeOptionalJSON(trimmed, &p); err != nil {
			return connect.NewError(connect.CodeInvalidArgument, err.Error())
		}
		return s.streamPreflight(ctx, p, sendFrame)

	case rpcclient.SpecVersion.Procedure,
		rpcclient.SpecHardware.Procedure,
		rpcclient.SpecDoctor.Procedure:
		var p SimpleQueryParams
		if err := decodeOptionalJSON(trimmed, &p); err != nil {
			return connect.NewError(connect.CodeInvalidArgument, err.Error())
		}
		p.OutputFormat = "ndjson"
		cmdName := strings.ToLower(strings.TrimPrefix(path, rpcclient.ServicePrefix))
		res, err := s.invokeSimpleQuery(ctx, cmdName, p)
		return emitExecResultOrErr(res, err, sendFrame)

	case rpcclient.SpecDetect.Procedure:
		var p DetectParams
		if err := decodeOptionalJSON(trimmed, &p); err != nil {
			return connect.NewError(connect.CodeInvalidArgument, err.Error())
		}
		p.OutputFormat = "ndjson"
		res, err := s.invokeDetect(ctx, p)
		return emitExecResultOrErr(res, err, sendFrame)

	case rpcclient.SpecValidate.Procedure:
		var p ValidateParams
		if err := decodeOptionalJSON(trimmed, &p); err != nil {
			return connect.NewError(connect.CodeInvalidArgument, err.Error())
		}
		p.OutputFormat = "ndjson"
		res, err := s.invokeValidate(ctx, p)
		return emitExecResultOrErr(res, err, sendFrame)

	case rpcclient.SpecCapabilitiesList.Procedure:
		var p CapabilitiesListParams
		if err := decodeOptionalJSON(trimmed, &p); err != nil {
			return connect.NewError(connect.CodeInvalidArgument, err.Error())
		}
		p.OutputFormat = "ndjson"
		res, err := s.invokeCapabilitiesList(ctx, p)
		return emitExecResultOrErr(res, err, sendFrame)

	case rpcclient.SpecCapabilitiesTopic.Procedure:
		var p CapabilitiesTopicParams
		if err := decodeOptionalJSON(trimmed, &p); err != nil {
			return connect.NewError(connect.CodeInvalidArgument, err.Error())
		}
		p.OutputFormat = "ndjson"
		res, err := s.invokeCapabilitiesTopic(ctx, p)
		return emitExecResultOrErr(res, err, sendFrame)

	case rpcclient.SpecCapabilitiesOptions.Procedure:
		var p CapabilitiesOptionsParams
		if err := decodeOptionalJSON(trimmed, &p); err != nil {
			return connect.NewError(connect.CodeInvalidArgument, err.Error())
		}
		p.OutputFormat = "ndjson"
		res, err := s.invokeCapabilitiesOptions(ctx, p)
		return emitExecResultOrErr(res, err, sendFrame)

	case rpcclient.SpecCapabilitiesProfile.Procedure:
		var p CapabilitiesProfileParams
		if err := decodeOptionalJSON(trimmed, &p); err != nil {
			return connect.NewError(connect.CodeInvalidArgument, err.Error())
		}
		p.OutputFormat = "ndjson"
		res, err := s.invokeCapabilitiesProfile(ctx, p)
		return emitExecResultOrErr(res, err, sendFrame)

	case rpcclient.SpecCapabilitiesCommonArgs.Procedure:
		var p CapabilitiesCommonArgsParams
		if err := decodeOptionalJSON(trimmed, &p); err != nil {
			return connect.NewError(connect.CodeInvalidArgument, err.Error())
		}
		p.OutputFormat = "ndjson"
		res, err := s.invokeCapabilitiesCommonArgs(ctx, p)
		return emitExecResultOrErr(res, err, sendFrame)

	case rpcclient.SpecCapabilitiesInspect.Procedure:
		var p CapabilitiesInspectParams
		if err := decodeOptionalJSON(trimmed, &p); err != nil {
			return connect.NewError(connect.CodeInvalidArgument, err.Error())
		}
		p.OutputFormat = "ndjson"
		res, err := s.invokeCapabilitiesInspect(ctx, p)
		return emitExecResultOrErr(res, err, sendFrame)

	case rpcclient.SpecCapabilitiesBatch.Procedure:
		var p CapabilitiesBatchParams
		if err := decodeOptionalJSON(trimmed, &p); err != nil {
			return connect.NewError(connect.CodeInvalidArgument, err.Error())
		}
		p.OutputFormat = "ndjson"
		res, err := s.invokeCapabilitiesBatch(ctx, p)
		return emitExecResultOrErr(res, err, sendFrame)

	case rpcclient.SpecCapabilitiesCheckArgs.Procedure:
		var p CapabilitiesCheckArgsParams
		if err := decodeOptionalJSON(trimmed, &p); err != nil {
			return connect.NewError(connect.CodeInvalidArgument, err.Error())
		}
		p.OutputFormat = "ndjson"
		res, err := s.invokeCapabilitiesCheckArgs(ctx, p)
		return emitExecResultOrErr(res, err, sendFrame)

	case rpcclient.SpecPreflight.Procedure:
		var p PreflightParams
		if err := decodeOptionalJSON(trimmed, &p); err != nil {
			return connect.NewError(connect.CodeInvalidArgument, err.Error())
		}
		p.OutputFormat = "ndjson"
		res, err := s.invokePreflight(ctx, p)
		return emitExecResultOrErr(res, err, sendFrame)

	case rpcclient.SpecExec.Procedure:
		var p ExecParams
		if err := decodeOptionalJSON(trimmed, &p); err != nil {
			return connect.NewError(connect.CodeInvalidArgument, err.Error())
		}
		p.OutputFormat = "ndjson"
		res, err := s.executeCommand(ctx, p)
		return emitExecResultOrErr(res, err, sendFrame)

	default:
		return connect.NewError(connect.CodeUnimplemented, "procedure does not support raw application/x-ndjson streaming: "+path)
	}
}

func emitExecResultOrErr(res *ExecResult, err error, send func([]byte) error) error {
	if err != nil || res == nil {
		return err
	}
	for _, f := range res.Frames {
		if serr := send(f); serr != nil {
			return serr
		}
	}
	return nil
}

func decodeOptionalJSON(raw []byte, dst any) error {
	if len(raw) == 0 {
		return nil
	}
	return json.Unmarshal(raw, dst)
}

func connectErrToHTTP(err error) (int, string) {
	if errors.Is(err, context.DeadlineExceeded) {
		return http.StatusGatewayTimeout, "deadline_exceeded"
	}
	if errors.Is(err, context.Canceled) {
		return http.StatusRequestTimeout, "canceled"
	}
	if cerr, ok := errors.AsType[*connect.Error](err); ok {
		switch cerr.Code() {
		case connect.CodeInvalidArgument:
			return http.StatusBadRequest, "invalid_argument"
		case connect.CodePermissionDenied:
			return http.StatusForbidden, "permission_denied"
		case connect.CodeUnimplemented:
			return http.StatusNotFound, "unimplemented"
		case connect.CodeResourceExhausted:
			return http.StatusRequestEntityTooLarge, "resource_exhausted"
		case connect.CodeDeadlineExceeded:
			return http.StatusGatewayTimeout, "deadline_exceeded"
		case connect.CodeCanceled:
			return http.StatusRequestTimeout, "canceled"
		default:
			return http.StatusInternalServerError, cerr.Code().String()
		}
	}
	return http.StatusInternalServerError, "internal"
}

func writeNDJSONHTTPError(w http.ResponseWriter, status int, code, msg string) {
	w.Header().Set("Content-Type", "application/x-ndjson; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	raw, err := json.Marshal(map[string]any{
		"type":  "error",
		"seq":   1,
		"error": map[string]string{"code": code, "message": msg},
	})
	if err == nil {
		_, _ = w.Write(append(raw, '\n'))
	}
}
