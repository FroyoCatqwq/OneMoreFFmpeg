package rpc

import (
	"bytes"
	"context"
	"io"
	"net/http"

	apperrors "github.com/FroyoCatqwq/OneMoreFFmpeg/internal/core/errors"
	"github.com/modelcontextprotocol/go-sdk/jsonrpc"
)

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

	if !s.acquireSlot(r.Context()) {
		return
	}
	defer s.releaseSlot()

	execCtx, cancel := context.WithTimeout(r.Context(), s.effectiveTimeout(p.TimeoutMS))
	defer cancel()

	w.Header().Set("Content-Type", "application/x-ndjson")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(http.StatusOK)

	flusher, _ := w.(http.Flusher)
	fw := &flushingWriter{w: w, flusher: flusher}
	if s.tryStreamEngineExec(execCtx, fw, p) {
		return
	}
	if s.cfg.Executor == nil {
		writeEngineStreamErrorFrame(fw, p.Args[0], apperrors.New(apperrors.E7001, "streaming arbitrary CLI commands requires ServerConfig.Executor"))
		return
	}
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
