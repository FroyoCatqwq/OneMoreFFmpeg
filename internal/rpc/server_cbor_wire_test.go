package rpc_test

import (
	"bytes"
	"encoding/binary"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/engine/enginetest"
	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/rpc"
	"github.com/FroyoCatqwq/OneMoreFFmpeg/pkg/rpcclient"
	"github.com/fxamacker/cbor/v2"
	"github.com/stretchr/testify/require"
)

// TestRPCRawCBORWirePayloadsAreNativeMaps verifies that raw HTTP Connect-RPC v2
// CBOR responses encode ExecResult.Payload, ExecResult.Frames, and
// StreamFrameMessage.Frame as native CBOR maps/arrays (never CBOR bstr).
func TestRPCRawCBORWirePayloadsAreNativeMaps(t *testing.T) {
	skipServeOnDarwin(t)
	stub := enginetest.NewStub()
	srv, err := rpc.NewServer(rpc.ServerConfig{
		Listen:       "http://127.0.0.1:0",
		InsecureHTTP: true,
		Version:      stub.BuildInfo(),
		Engine:       stub,
		Stderr:       io.Discard,
	})
	require.NoError(t, err)
	h := srv.Handler()

	t.Run("unary JSON output_format returns native CBOR map payload", func(t *testing.T) {
		reqBody, err := cbor.Marshal(map[string]any{"detail": "compact"})
		require.NoError(t, err)
		req := httptest.NewRequest(http.MethodPost, rpcclient.SpecVersion.Procedure, bytes.NewReader(reqBody))
		req.Header.Set("Content-Type", "application/cbor")
		req.Header.Set("Connect-Protocol-Version", "1")
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)

		require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
		require.Contains(t, rec.Header().Get("Content-Type"), "application/cbor")

		var wire map[string]any
		require.NoError(t, cbor.Unmarshal(rec.Body.Bytes(), &wire))
		require.Equal(t, uint64(0), wire["exit_code"])
		require.Equal(t, "json", wire["format"])

		_, isBstr := wire["payload"].([]byte)
		require.False(t, isBstr, "wire CBOR payload must not be a byte string")
		payloadMap, ok := wire["payload"].(map[any]any)
		require.True(t, ok, "wire CBOR payload must be a native CBOR map, got %T", wire["payload"])
		require.Equal(t, true, payloadMap["ok"])
		require.Equal(t, "omf.version/v2", payloadMap["schema"])
	})

	t.Run("unary NDJSON output_format returns native CBOR array of maps", func(t *testing.T) {
		reqBody, err := cbor.Marshal(map[string]any{"detail": "compact", "output_format": "ndjson"})
		require.NoError(t, err)
		req := httptest.NewRequest(http.MethodPost, rpcclient.SpecDoctor.Procedure, bytes.NewReader(reqBody))
		req.Header.Set("Content-Type", "application/cbor")
		req.Header.Set("Connect-Protocol-Version", "1")
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)

		require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
		var wire map[string]any
		require.NoError(t, cbor.Unmarshal(rec.Body.Bytes(), &wire))
		require.Equal(t, "ndjson", wire["format"])
		_, hasPayload := wire["payload"]
		require.False(t, hasPayload)

		frames, ok := wire["frames"].([]any)
		require.True(t, ok && len(frames) >= 2, "wire CBOR frames must be native array, got %T", wire["frames"])
		f0, ok := frames[0].(map[any]any)
		require.True(t, ok, "frames[0] must be native CBOR map, got %T", frames[0])
		require.Equal(t, "meta", f0["type"])
		fLast, ok := frames[len(frames)-1].(map[any]any)
		require.True(t, ok, "frames[last] must be native CBOR map, got %T", frames[len(frames)-1])
		require.Equal(t, "end", fLast["type"])
	})

	t.Run("server-streaming Connect+CBOR returns native CBOR map per frame", func(t *testing.T) {
		msgBytes, err := cbor.Marshal(map[string]any{
			"args":          []string{"version"},
			"output_format": "ndjson",
			"detail":        "compact",
		})
		require.NoError(t, err)

		var envelope bytes.Buffer
		var hdr [5]byte
		hdr[0] = 0 // uncompressed data envelope
		binary.BigEndian.PutUint32(hdr[1:5], uint32(len(msgBytes)))
		envelope.Write(hdr[:])
		envelope.Write(msgBytes)

		req := httptest.NewRequest(http.MethodPost, rpcclient.SpecExecStream.Procedure, &envelope)
		req.Header.Set("Content-Type", "application/connect+cbor")
		req.Header.Set("Connect-Protocol-Version", "1")
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)

		require.Equal(t, http.StatusOK, rec.Code)
		require.Contains(t, rec.Header().Get("Content-Type"), "application/connect+cbor")

		raw := rec.Body.Bytes()
		var frames []map[any]any
		for pos := 0; pos+5 <= len(raw); {
			flags := raw[pos]
			length := int(binary.BigEndian.Uint32(raw[pos+1 : pos+5]))
			pos += 5
			require.LessOrEqual(t, pos+length, len(raw))
			chunk := raw[pos : pos+length]
			pos += length
			if flags&0x02 != 0 {
				continue // Connect end-of-stream metadata envelope
			}
			var msg map[string]any
			require.NoError(t, cbor.Unmarshal(chunk, &msg))
			_, isBstr := msg["frame"].([]byte)
			require.False(t, isBstr, "streamed frame must NOT be CBOR bstr")
			frameMap, ok := msg["frame"].(map[any]any)
			require.True(t, ok, "streamed frame must be native CBOR map, got %T", msg["frame"])
			frames = append(frames, frameMap)
		}
		require.GreaterOrEqual(t, len(frames), 3)
		require.Equal(t, "meta", frames[0]["type"])
		require.Equal(t, "end", frames[len(frames)-1]["type"])
	})
}
