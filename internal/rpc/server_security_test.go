package rpc_test

import (
	"context"
	"encoding/json"
	"io"
	"path/filepath"
	"strings"
	"testing"

	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/core/model"
	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/engine"
	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/engine/enginetest"
	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/rpc"
	"github.com/FroyoCatqwq/OneMoreFFmpeg/pkg/rpcclient"
	"github.com/stretchr/testify/require"
)

func TestRPCSecurityCommandInjectionAndDangerousArgsRejected(t *testing.T) {
	skipServeOnDarwin(t)
	stub := enginetest.NewStub()
	readyPath := filepath.Join(t.TempDir(), "sec-ready.json")

	var execCalled bool
	srv, err := rpc.NewServer(rpc.ServerConfig{
		Listen:       "http://127.0.0.1:0",
		InsecureHTTP: true,
		ReadyFile:    readyPath,
		Version:      stub.BuildInfo(),
		Engine:       stub,
		Executor: func(_ context.Context, _ []string, stdout, _ io.Writer) int {
			execCalled = true
			_, _ = io.WriteString(stdout, `{"schema":"omf.version/v2","ok":true,"command":"version","data":{}}`)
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
	cl, err := rpc.NewClient(rpc.ClientConfig{Endpoint: info.Endpoint})
	require.NoError(t, err)
	defer cl.Close()

	blockedArgs := [][]string{
		{"serve", "--listen", "http://0.0.0.0:9999", "--insecure-http"},
		{"client", "ping"},
		{"--quiet", "serve"},
		{"--no-cache", "client", "ping"},
		{"install", "--apply"},
		{"one-install"},
		{"one-key-install-ffmpeg"},
		{"uninstall", "--purge", "--apply"},
		{"upgrade"},
		{"update", "--apply"},
		{"download", "--url", "https://example.invalid/ffmpeg.zip"},
		{"env", "set", "--apply"},
		{"journal", "rollback", "--apply"},
		{"provider", "add", "--id", "evil"},
		{"completion", "install"},
		{"sh", "-c", "id"},
		{"cmd.exe", "/c", "whoami"},
		{"version", "--output-file", "evil.json"},
		{"version", "-output-file", "evil.json"},
		{"version", "--output-file=evil.json"},
		{"version", "--output", "evil.json"},
		{"version", "-output=evil.json"},
		{"version", "--cache-dir", "/tmp/evil"},
		{"version", "-cache-dir=/tmp/evil"},
		{"version", "--proxy", "http://127.0.0.1:8080"},
		{"version", "--github-mirror", "https://evil.example"},
		{"detect", "--scan", "--roots", "/"},
		{"detect", "--recursive", "--dir", "/"},
		{"detect", "--include-network"},
		{"version", "--help"},
		{"version", "-h"},
		{"version", "--usage"},
		{"version", "help"},
		{"version", "--generate-shell-completion"},
		{"version", "bad\x00nul"},
		{"version", "bad\nline"},
		{"preflight", "--input", "http://169.254.169.254/latest/meta-data/"},
		{"preflight", "--input=file:///etc/passwd"},
		{"preflight", "--input", "concat:/etc/passwd"},
		{"preflight", "--input", "pipe:0"},
	}
	for _, args := range blockedArgs {
		_, rerr := cl.Exec(t.Context(), rpc.ExecParams{Args: args})
		require.Error(t, rerr, "expected RPC Exec to reject args=%v", args)
	}
	require.False(t, execCalled, "blocked RPC Exec calls must never reach Executor")

	// Oversized args list & oversized where expression must be rejected.
	tooMany := make([]string, 80)
	tooMany[0] = "version"
	for i := 1; i < len(tooMany); i++ {
		tooMany[i] = "x"
	}
	_, err = cl.Exec(t.Context(), rpc.ExecParams{Args: tooMany})
	require.Error(t, err)

	_, err = cl.Exec(t.Context(), rpc.ExecParams{Args: []string{"version"}, Where: strings.Repeat("a", 2048)})
	require.Error(t, err)

	// SSRF / control-char injection in typed PreflightParams and CapabilitiesListParams.
	for _, badInput := range []string{
		"http://169.254.169.254/latest/meta-data/",
		"https://evil.invalid/video.mp4",
		"file:///etc/shadow",
		"rtsp://127.0.0.1/stream",
		"bad\x00file.mp4",
	} {
		_, err = rpcclient.CallTyped[rpcclient.ExecResult](t.Context(), cl, "omf.preflight", rpcclient.PreflightParams{
			Input: badInput,
		})
		require.Error(t, err, "expected Preflight to reject input=%q", badInput)
	}

	_, err = rpcclient.CallTyped[rpcclient.ExecResult](t.Context(), cl, "omf.capabilities.list", rpcclient.CapabilitiesListParams{
		Dir: "/tmp/bad\x00dir",
	})
	require.Error(t, err)
}

func TestRPCCBORCallRawNoBase64TypedNDJSONAndInstallationID(t *testing.T) {
	skipServeOnDarwin(t)
	stub := enginetest.NewStub()
	var seenCapsInstID, seenPreflightInstID string
	stub.OnCapabilitiesList = func(_ context.Context, req engine.CapabilitiesListRequest) (model.CapabilityListData, error) {
		seenCapsInstID = req.Base.Target.InstallationID
		return enginetest.NewStub().CapabilitiesList(context.Background(), req)
	}
	stub.OnPreflight = func(_ context.Context, req engine.PreflightRequest) (model.PreflightData, error) {
		seenPreflightInstID = req.Target.InstallationID
		return enginetest.NewStub().Preflight(context.Background(), req)
	}

	readyPath := filepath.Join(t.TempDir(), "cbor-ndjson-ready.json")
	srv, err := rpc.NewServer(rpc.ServerConfig{
		Listen:       "http://127.0.0.1:0",
		InsecureHTTP: true,
		ReadyFile:    readyPath,
		Version:      stub.BuildInfo(),
		Engine:       stub,
		Stderr:       io.Discard,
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

	for _, wireCodec := range []string{rpcclient.CodecJSON, rpcclient.CodecCBOR} {
		cl, cerr := rpc.NewClient(rpc.ClientConfig{Endpoint: info.Endpoint, Codec: wireCodec})
		require.NoError(t, cerr)
		defer cl.Close()

		// 1. CallRaw over both JSON and CBOR must decode payload as a JSON object (NEVER base64 string).
		rawDoctor, cerr := cl.CallRaw(t.Context(), "/omf.v2.Service/Doctor", json.RawMessage(`{"detail":"compact"}`))
		require.NoError(t, cerr)
		var doctorMap map[string]any
		require.NoError(t, json.Unmarshal(rawDoctor, &doctorMap))
		payloadObj, isMap := doctorMap["payload"].(map[string]any)
		require.True(t, isMap, "wireCodec=%s: payload must be JSON object, not base64 string: %s", wireCodec, string(rawDoctor))
		require.Equal(t, true, payloadObj["ok"])
		require.Equal(t, "omf.doctor/v2", payloadObj["schema"])

		// 2. Experimental NDJSON output_format on typed RPCs over both JSON and CBOR wire codecs.
		rawND, cerr := cl.CallRaw(t.Context(), "/omf.v2.Service/Doctor", json.RawMessage(`{"detail":"compact","output_format":"ndjson"}`))
		require.NoError(t, cerr)
		var ndMap map[string]any
		require.NoError(t, json.Unmarshal(rawND, &ndMap))
		require.Equal(t, "ndjson", ndMap["format"])
		frames, ok := ndMap["frames"].([]any)
		require.True(t, ok && len(frames) >= 2, "wireCodec=%s: frames must be JSON object array: %s", wireCodec, string(rawND))
		firstFrame, isObj := frames[0].(map[string]any)
		require.True(t, isObj, "wireCodec=%s: frame[0] must be JSON object, not base64: %s", wireCodec, string(rawND))
		require.Equal(t, "meta", firstFrame["type"])

		// 3. CallRaw with integer params (limit, timeout_ms) over JSON & CBOR wire codecs.
		rawCapsInt, cerr := cl.CallRaw(t.Context(), "/omf.v2.Service/CapabilitiesList",
			json.RawMessage(`{"kind":"encoders","installation_id":"inst-int-cbor","output_format":"ndjson","detail":"compact","limit":2}`))
		require.NoError(t, cerr, "wireCodec=%s: CallRaw with integer limit must succeed", wireCodec)
		var capsIntMap map[string]any
		require.NoError(t, json.Unmarshal(rawCapsInt, &capsIntMap))
		require.Equal(t, "ndjson", capsIntMap["format"])
		require.Equal(t, "inst-int-cbor", seenCapsInstID)

		// 4. InstallationID forwarding on CapabilitiesList and Preflight.
		capsRes, cerr := rpcclient.CallTyped[rpcclient.ExecResult](t.Context(), cl, "/omf.v2.Service/CapabilitiesList", rpcclient.CapabilitiesListParams{
			Kind:           "encoders",
			InstallationID: "inst-custom-caps",
			OutputFormat:   "ndjson",
			Detail:         "compact",
		})
		require.NoError(t, cerr)
		require.Equal(t, 0, capsRes.ExitCode)
		require.Equal(t, "ndjson", capsRes.Format)
		require.NotEmpty(t, capsRes.Frames)
		require.Equal(t, "inst-custom-caps", seenCapsInstID)

		pfRes, cerr := rpcclient.CallTyped[rpcclient.ExecResult](t.Context(), cl, "/omf.v2.Service/Preflight", rpcclient.PreflightParams{
			Codecs:         rpcclient.StringList{"libx264"},
			InstallationID: "inst-custom-pf",
			OutputFormat:   "ndjson",
		})
		require.NoError(t, cerr)
		require.Equal(t, 0, pfRes.ExitCode)
		require.Equal(t, "ndjson", pfRes.Format)
		require.NotEmpty(t, pfRes.Frames)
		require.Equal(t, "inst-custom-pf", seenPreflightInstID)

		// 5. Preflight rejects UNC/SMB/CIFS network paths to prevent SSRF / NTLM hash leaks.
		for _, blockedInput := range []string{
			`\\127.0.0.1\share\sample.mp4`,
			`//127.0.0.1/share/sample.mp4`,
			`smb://files.example/share/sample.mp4`,
			`cifs://files.example/share/sample.mp4`,
		} {
			_, blockErr := cl.Preflight(t.Context(), rpcclient.PreflightParams{
				Codecs: rpcclient.StringList{"libx264"},
				Input:  blockedInput,
			})
			require.Error(t, blockErr, "wireCodec=%s: expected blocked input %q", wireCodec, blockedInput)
		}
	}
}
