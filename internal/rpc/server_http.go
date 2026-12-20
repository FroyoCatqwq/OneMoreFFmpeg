package rpc

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"sync"
	"time"

	"github.com/modelcontextprotocol/go-sdk/jsonrpc"
)

func (s *Server) newHTTPServer() *http.Server {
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

	return &http.Server{
		Handler:           mux,
		ReadHeaderTimeout: defaultReadHeaderTime,
		Protocols:         protocols,
	}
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
	_ = json.NewEncoder(w).Encode(s.pingPayload())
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

	if trimmed[0] == '[' {
		s.handleRPCBatch(w, r, trimmed)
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

func (s *Server) handleRPCBatch(w http.ResponseWriter, r *http.Request, trimmed []byte) {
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
