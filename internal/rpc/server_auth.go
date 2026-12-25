package rpc

import (
	"crypto/rand"
	"crypto/subtle"
	"encoding/hex"
	"encoding/json/v2"
	"fmt"
	"net/http"
	"strings"
	"sync/atomic"
)

const maxRequestIDLen = 128

var (
	reqIDPrefix = initRequestIDPrefix()
	reqIDSeq    atomic.Uint64
)

func initRequestIDPrefix() string {
	var b [4]byte
	if _, err := rand.Read(b[:]); err == nil {
		return "omf-" + hex.EncodeToString(b[:])
	}
	return "omf-00000000"
}

func resolveRequestID(r *http.Request) string {
	if raw := strings.TrimSpace(r.Header.Get("X-Request-Id")); isValidRequestID(raw) {
		return raw
	}
	return fmt.Sprintf("%s-%x", reqIDPrefix, reqIDSeq.Add(1))
}

func isValidRequestID(s string) bool {
	if s == "" || len(s) > maxRequestIDLen {
		return false
	}
	for i := range len(s) {
		c := s[i]
		if c < 0x21 || c > 0x7e {
			return false
		}
	}
	return true
}

// withAuth enforces optional Bearer token authentication on /omf.v2.Service/*
// procedures while keeping GET/HEAD /healthz unauthenticated for load-balancer
// checks and QUIC/h2c transport probing.
func (s *Server) withAuth(next http.Handler) http.Handler {
	expected := []byte(s.cfg.AuthToken)
	if len(expected) == 0 {
		return next
	}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/healthz" {
			next.ServeHTTP(w, r)
			return
		}
		if s.cfg.MCPAuthHandled && s.isMCPRequest(r) {
			next.ServeHTTP(w, r)
			return
		}
		if !hasValidBearerToken(r.Header.Get("Authorization"), expected) {
			w.Header().Set("WWW-Authenticate", `Bearer realm="omf.rpc/v2"`)
			if wantsRawNDJSONResponse(r) {
				writeNDJSONHTTPError(w, http.StatusUnauthorized, "unauthenticated", "missing or invalid bearer token")
				return
			}
			writeConnectAuthError(w, "missing or invalid bearer token")
			return
		}
		next.ServeHTTP(w, r)
	})
}

func hasValidBearerToken(authHeader string, expected []byte) bool {
	scheme, token, ok := strings.Cut(strings.TrimSpace(authHeader), " ")
	if !ok || !strings.EqualFold(scheme, "Bearer") {
		return false
	}
	actual := []byte(strings.TrimSpace(token))
	return subtle.ConstantTimeCompare(actual, expected) == 1
}

func writeConnectAuthError(w http.ResponseWriter, msg string) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(http.StatusUnauthorized)
	_ = json.MarshalWrite(w, map[string]string{
		"code":    "unauthenticated",
		"message": msg,
	})
}
