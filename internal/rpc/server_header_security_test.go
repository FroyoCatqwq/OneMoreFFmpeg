package rpc_test

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"

	"connectrpc.com/connect/v2"
	"connectrpc.com/connect/v2/connectinprocess"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/engine/enginetest"
	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/rpc"
	"github.com/FroyoCatqwq/OneMoreFFmpeg/pkg/rpcclient"
)

func TestRPCHeaderDefaultTargetAuthOrderingAndSmugglingGuards(t *testing.T) {
	skipServeOnDarwin(t)

	stub := enginetest.NewStub()
	readyPath := filepath.Join(t.TempDir(), "header-sec-ready.json")
	srv, err := rpc.NewServer(rpc.ServerConfig{
		Listen:       "http://127.0.0.1:0",
		InsecureHTTP: true,
		ReadyFile:    readyPath,
		AuthToken:    "tok-sec-guard",
		Version:      stub.BuildInfo(),
		Engine:       stub,
		Executor: func(_ context.Context, _ []string, stdout, _ io.Writer) int {
			_, _ = io.WriteString(stdout, `{"ok":true}`)
			return 0
		},
		Stderr: io.Discard,
	})
	require.NoError(t, err)

	ctx, cancel := context.WithCancel(t.Context())
	done := make(chan error, 1)
	go func() { done <- srv.Serve(ctx) }()
	defer func() {
		cancel()
		require.NoError(t, <-done)
	}()

	info := waitReadyFile(t, readyPath)
	handler := srv.Handler()

	// 1. /healthz stays unauthenticated and ignores X-OMF-Default-* headers even if malformed.
	hzReq := httptest.NewRequest(http.MethodGet, "/healthz", nil)
	hzReq.Header.Set(rpcclient.HeaderDefaultFFmpeg, "http://evil.example/ffmpeg")
	hzReq.Header.Set(rpcclient.HeaderDefaultDir, "/conflict")
	hzRec := httptest.NewRecorder()
	handler.ServeHTTP(hzRec, hzReq)
	require.Equal(t, http.StatusOK, hzRec.Code)

	// 2. Unauthenticated callers receive 401 Unauthorized BEFORE header validation (Connect + raw NDJSON).
	for _, tc := range []struct {
		name   string
		accept string
	}{
		{"connect_unary", "application/json"},
		{"raw_ndjson", "application/x-ndjson"},
	} {
		req := httptest.NewRequest(http.MethodPost, rpcclient.SpecPing.Procedure, strings.NewReader(`{}`))
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Accept", tc.accept)
		req.Header.Set(rpcclient.HeaderDefaultFFmpeg, "http://evil.example/ffmpeg")
		req.Header.Set(rpcclient.HeaderDefaultDir, "/conflict")
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, req)
		require.Equal(t, http.StatusUnauthorized, rec.Code, "expected 401 before 400 for %s", tc.name)
	}

	// 3. Identical duplicate header values are allowed; conflicting duplicates are rejected.
	dupOKReq := httptest.NewRequest(http.MethodPost, rpcclient.SpecPing.Procedure, strings.NewReader(`{}`))
	dupOKReq.Header.Set("Authorization", "Bearer tok-sec-guard")
	dupOKReq.Header.Set("Content-Type", "application/json")
	dupOKReq.Header.Add(rpcclient.HeaderDefaultDir, "/opt/ffmpeg")
	dupOKReq.Header.Add(rpcclient.HeaderDefaultDir, " /opt/ffmpeg ")
	dupOKRec := httptest.NewRecorder()
	handler.ServeHTTP(dupOKRec, dupOKReq)
	require.Equal(t, http.StatusOK, dupOKRec.Code, dupOKRec.Body.String())

	// 4. Exhaustive invalid/smuggling header matrix rejected with HTTP 400 on Connect unary, Connect stream, and raw NDJSON.
	badHeaders := []struct {
		name string
		hdrs [][2]string
	}{
		{"mutually_exclusive_ffmpeg_and_dir", [][2]string{
			{rpcclient.HeaderDefaultFFmpeg, "/usr/bin/ffmpeg"},
			{rpcclient.HeaderDefaultDir, "/usr/bin"},
		}},
		{"conflicting_duplicate_dir", [][2]string{
			{rpcclient.HeaderDefaultDir, "/opt/a"},
			{rpcclient.HeaderDefaultDir, "/opt/b"},
		}},
		{"smuggle_usage_on_dir", [][2]string{{rpcclient.HeaderDefaultDir, "--usage"}}},
		{"smuggle_help_on_ffmpeg", [][2]string{{rpcclient.HeaderDefaultFFmpeg, "--help"}}},
		{"smuggle_short_h_on_id", [][2]string{{rpcclient.HeaderDefaultInstallationID, "-h"}}},
		{"smuggle_in_detail_usage_on_id", [][2]string{{rpcclient.HeaderDefaultInstallationID, "--in-detail-usage"}}},
		{"smuggle_completion_on_id", [][2]string{{rpcclient.HeaderDefaultInstallationID, "--generate-shell-completion"}}},
		{"smuggle_double_dash_on_dir", [][2]string{{rpcclient.HeaderDefaultDir, "--"}}},
		{"unc_backslash", [][2]string{{rpcclient.HeaderDefaultFFmpeg, `\\evil\share\ffmpeg.exe`}}},
		{"unc_forward_slash", [][2]string{{rpcclient.HeaderDefaultDir, `//evil/share/ffmpeg`}}},
		{"unc_mixed_fwd_back", [][2]string{{rpcclient.HeaderDefaultDir, `/\evil\share\ffmpeg`}}},
		{"unc_mixed_back_fwd", [][2]string{{rpcclient.HeaderDefaultFFmpeg, `\/evil/share/ffmpeg`}}},
		{"remote_http_scheme", [][2]string{{rpcclient.HeaderDefaultFFmpeg, "http://evil.example/ffmpeg"}}},
		{"remote_file_scheme", [][2]string{{rpcclient.HeaderDefaultDir, "file:///etc/passwd"}}},
		{"remote_pipe_scheme", [][2]string{{rpcclient.HeaderDefaultFFmpeg, "pipe:0"}}},
	}

	for _, tc := range badHeaders {
		for _, path := range []string{rpcclient.SpecPing.Procedure, rpcclient.SpecCapabilitiesList.Procedure} {
			req := httptest.NewRequest(http.MethodPost, path, strings.NewReader(`{}`))
			req.Header.Set("Authorization", "Bearer tok-sec-guard")
			req.Header.Set("Content-Type", "application/json")
			for _, kv := range tc.hdrs {
				req.Header.Add(kv[0], kv[1])
			}
			rec := httptest.NewRecorder()
			handler.ServeHTTP(rec, req)
			assert.Equal(t, http.StatusBadRequest, rec.Code, "Connect %s case=%s body=%s", path, tc.name, rec.Body.String())
		}

		ndReq := httptest.NewRequest(http.MethodPost, rpcclient.SpecExecStream.Procedure, strings.NewReader(`{"args":["capabilities","encoders"]}`))
		ndReq.Header.Set("Authorization", "Bearer tok-sec-guard")
		ndReq.Header.Set("Content-Type", "application/json")
		ndReq.Header.Set("Accept", "application/x-ndjson")
		for _, kv := range tc.hdrs {
			ndReq.Header.Add(kv[0], kv[1])
		}
		ndRec := httptest.NewRecorder()
		handler.ServeHTTP(ndRec, ndReq)
		assert.Equal(t, http.StatusBadRequest, ndRec.Code, "raw NDJSON case=%s body=%s", tc.name, ndRec.Body.String())
		assert.Contains(t, ndRec.Body.String(), `"invalid_argument"`)

		// HTTP Connect server-stream (`application/connect+json`) rejects bad headers before SendHeaders.
		csFrame := append([]byte{0, 0, 0, 0, 2}, []byte("{}")...)
		csReq := httptest.NewRequest(http.MethodPost, rpcclient.SpecPreflightStream.Procedure, strings.NewReader(string(csFrame)))
		csReq.Header.Set("Authorization", "Bearer tok-sec-guard")
		csReq.Header.Set("Content-Type", "application/connect+json")
		csReq.Header.Set("Connect-Protocol-Version", "1")
		for _, kv := range tc.hdrs {
			csReq.Header.Add(kv[0], kv[1])
		}
		csRec := httptest.NewRecorder()
		handler.ServeHTTP(csRec, csReq)
		assert.Contains(t, csRec.Body.String(), `"invalid_argument"`, "HTTP Connect stream case=%s status=%d body=%s", tc.name, csRec.Code, csRec.Body.String())
	}

	// 5. Control characters injected directly into Connect CallInfo (connectinprocess) are rejected with CodeInvalidArgument.
	inproc := connectinprocess.New(srv.ConnectServer(), connectinprocess.WithCopyFunc(rpcclient.JSONCopy))
	inprocEp, err := rpcclient.ParseEndpoint("http://127.0.0.1:0", "")
	require.NoError(t, err)
	inprocCli, err := rpcclient.New(rpcclient.Config{Endpoint: inprocEp, ConnectTransport: inproc})
	require.NoError(t, err)

	for _, ctrlVal := range []string{"/opt/ff\r\n", "/opt/ff\x00", " \n "} {
		cCtx, callInfo := connect.NewClientContext(t.Context())
		callInfo.RequestHeader().Set(rpcclient.HeaderDefaultDir, ctrlVal)
		_, cerr := inprocCli.Ping(cCtx)
		require.Error(t, cerr, "expected control-char rejection for %q", ctrlVal)
		var wireErr *rpcclient.WireError
		require.ErrorAs(t, cerr, &wireErr)
		require.Equal(t, connect.CodeInvalidArgument, wireErr.Code)

		// Also check server-stream entry validation before SendHeaders.
		sCtx, sInfo := connect.NewClientContext(t.Context())
		sInfo.RequestHeader().Set(rpcclient.HeaderDefaultFFmpeg, "--generate-shell-completion")
		var streamErr error
		for _, serr := range inprocCli.PreflightStream(sCtx, rpcclient.PreflightParams{}) {
			streamErr = serr
		}
		require.Error(t, streamErr)
		require.ErrorAs(t, streamErr, &wireErr)
		require.Equal(t, connect.CodeInvalidArgument, wireErr.Code)
	}

	// 6. Exec CLI smuggling with --generate-shell-completion as flag value AND >4096-byte check-args command are rejected.
	cl, err := rpc.NewClient(rpc.ClientConfig{
		Endpoint:  info.Endpoint,
		AuthToken: "tok-sec-guard",
	})
	require.NoError(t, err)
	defer cl.Close()

	_, err = cl.Exec(t.Context(), rpcclient.ExecParams{
		Args: []string{"detect", "--dir", "--generate-shell-completion"},
	})
	require.Error(t, err)

	tooLongCmd := "ffmpeg -i a.mp4 -vf " + strings.Repeat("null,", 850) + "null out.mp4"
	require.Greater(t, len(tooLongCmd), 4096)
	_, err = cl.CapabilitiesCheckArgs(t.Context(), rpcclient.CapabilitiesCheckArgsParams{
		Commands:   []string{tooLongCmd},
		StaticOnly: true,
	})
	require.Error(t, err)
}
