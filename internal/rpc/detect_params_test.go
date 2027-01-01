package rpc_test

import (
	"context"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"

	"connectrpc.com/connect/v2"
	"github.com/stretchr/testify/require"

	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/core/model"
	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/engine"
	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/engine/enginetest"
	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/rpc"
	"github.com/FroyoCatqwq/OneMoreFFmpeg/pkg/rpcclient"
)

func TestRPCDetectParamsTypedRawNDJSONAndLocalPathGuard(t *testing.T) {
	skipServeOnDarwin(t)
	t.Parallel()

	var (
		gotDir           atomic.Value
		gotNoManaged     atomic.Bool
		gotIsolated      atomic.Bool
		gotNoCommon      atomic.Bool
		gotProbeSubtitle atomic.Value
	)
	baseStub := enginetest.NewStub()
	stub := enginetest.NewStub()
	stub.OnDetect = func(ctx context.Context, req engine.DetectRequest) (model.DetectData, error) {
		gotDir.Store(req.Options.Dir)
		gotNoManaged.Store(req.Options.NoManaged)
		gotIsolated.Store(req.Options.Isolated)
		gotNoCommon.Store(req.Options.NoCommon)
		return baseStub.Detect(ctx, req)
	}
	stub.OnCapabilitiesCheckArgs = func(ctx context.Context, req engine.CapabilitiesCheckArgsRequest) (model.CapabilityCheckArgsData, error) {
		gotProbeSubtitle.Store(req.Options.ProbeSubtitle)
		return baseStub.CapabilitiesCheckArgs(ctx, req)
	}

	readyPath := filepath.Join(t.TempDir(), "ready.json")
	srv, err := rpc.NewServer(rpc.ServerConfig{
		Listen:        "http://127.0.0.1:0",
		InsecureHTTP:  true,
		ReadyFile:     readyPath,
		Engine:        stub,
		MaxConcurrent: 4,
	})
	require.NoError(t, err)

	ctx, cancel := context.WithCancel(t.Context())
	done := make(chan error, 1)
	go func() { done <- srv.Serve(ctx) }()
	t.Cleanup(func() {
		cancel()
		require.NoError(t, <-done)
	})

	info := waitReadyFile(t, readyPath)
	ep, err := rpcclient.ParseEndpoint(info.Endpoint, "")
	require.NoError(t, err)
	cl, err := rpcclient.New(rpcclient.Config{Endpoint: ep})
	require.NoError(t, err)
	defer cl.Close()

	// 1. Strongly-typed Detect forwards Dir/NoManaged/Isolated/NoCommon.
	res, err := cl.Detect(t.Context(), rpcclient.DetectParams{
		Dir:       "/opt/custom-ffmpeg",
		NoManaged: true,
		Isolated:  true,
		NoCommon:  true,
		Detail:    "standard",
	})
	require.NoError(t, err)
	require.Equal(t, 0, res.ExitCode)
	require.Equal(t, "/opt/custom-ffmpeg", gotDir.Load())
	require.True(t, gotNoManaged.Load())
	require.True(t, gotIsolated.Load())
	require.True(t, gotNoCommon.Load())

	// 2. CallRaw("Detect", ...) and StreamRawNDJSON("Detect", ...) decode DetectParams cleanly.
	raw, err := cl.CallRaw(t.Context(), "Detect", map[string]any{
		"dir":        "/opt/raw-ffmpeg",
		"isolated":   true,
		"no_managed": true,
	})
	require.NoError(t, err)
	require.NotEmpty(t, raw)
	require.Equal(t, "/opt/raw-ffmpeg", gotDir.Load())

	frameCount := 0
	for line, rerr := range cl.StreamRawNDJSON(t.Context(), "Detect", rpcclient.DetectParams{
		Dir:      "/opt/ndjson-ffmpeg",
		Isolated: true,
	}) {
		require.NoError(t, rerr)
		require.NotEmpty(t, line)
		frameCount++
	}
	require.GreaterOrEqual(t, frameCount, 2)
	require.Equal(t, "/opt/ndjson-ffmpeg", gotDir.Load())

	// 3. CapabilitiesCheckArgs forwards probe_subtitle cleanly.
	chkRes, err := cl.CapabilitiesCheckArgs(t.Context(), rpcclient.CapabilitiesCheckArgsParams{
		Commands:      []string{"ffmpeg -i a.mkv out.mkv"},
		ProbeSubtitle: "bitmap",
	})
	require.NoError(t, err)
	require.Equal(t, 0, chkRes.ExitCode)
	require.Equal(t, "bitmap", gotProbeSubtitle.Load())

	// 4. UNC/SMB (including mixed-slash /\ and \/), control chars, excessive whitespace, and invalid probe_subtitle are rejected.
	for _, call := range []struct {
		name string
		fn   func() error
	}{
		{"Detect UNC", func() error { _, e := cl.Detect(t.Context(), rpcclient.DetectParams{Dir: `\\evil\share`}); return e }},
		{"Detect mixed-slash UNC /\\", func() error { _, e := cl.Detect(t.Context(), rpcclient.DetectParams{Dir: `/\evil\share`}); return e }},
		{"Detect mixed-slash UNC \\/", func() error { _, e := cl.Detect(t.Context(), rpcclient.DetectParams{Dir: `\/evil\share`}); return e }},
		{"Detect leading newline control char", func() error {
			_, e := cl.Detect(t.Context(), rpcclient.DetectParams{Dir: "\n/opt/ffmpeg\r\n"})
			return e
		}},
		{"Detect CRLF only", func() error { _, e := cl.Detect(t.Context(), rpcclient.DetectParams{Dir: "\r\n"}); return e }},
		{"Detect oversized whitespace padding", func() error {
			_, e := cl.Detect(t.Context(), rpcclient.DetectParams{Dir: strings.Repeat(" ", 5000) + "/opt/ffmpeg"})
			return e
		}},
		{"Detect smb scheme", func() error {
			_, e := cl.Detect(t.Context(), rpcclient.DetectParams{Dir: `smb://evil/share`})
			return e
		}},
		{"Validate UNC", func() error {
			_, e := cl.Validate(t.Context(), rpcclient.ValidateParams{Dir: `\\evil\share`})
			return e
		}},
		{"Validate mixed-slash UNC", func() error {
			_, e := cl.Validate(t.Context(), rpcclient.ValidateParams{Dir: `/\evil\share`})
			return e
		}},
		{"CapabilitiesList FFmpeg UNC", func() error {
			_, e := cl.CapabilitiesList(t.Context(), rpcclient.CapabilitiesListParams{Kind: "encoders", FFmpeg: `//evil/share/ffmpeg.exe`})
			return e
		}},
		{"CapabilitiesList Dir trailing newline", func() error {
			_, e := cl.CapabilitiesList(t.Context(), rpcclient.CapabilitiesListParams{Kind: "encoders", Dir: "/opt/ffmpeg\n"})
			return e
		}},
		{"Preflight Dir scheme", func() error {
			_, e := cl.Preflight(t.Context(), rpcclient.PreflightParams{Dir: `http://evil/ffmpeg`})
			return e
		}},
		{"Exec --dir mixed-slash UNC", func() error {
			_, e := cl.Exec(t.Context(), rpcclient.ExecParams{Args: []string{"detect", "--dir", `/\evil\share`}})
			return e
		}},
		{"Exec --dir -- smuggling UNC", func() error {
			_, e := cl.Exec(t.Context(), rpcclient.ExecParams{Args: []string{"detect", "--dir", "--", "--dir", `\\evil\share`}})
			return e
		}},
		{"Exec --match -- smuggling UNC", func() error {
			_, e := cl.Exec(t.Context(), rpcclient.ExecParams{Args: []string{"capabilities", "encoders", "--match", "--", "--dir", `\\evil\share`}})
			return e
		}},
		{"Exec --match -- smuggling --output-file", func() error {
			_, e := cl.Exec(t.Context(), rpcclient.ExecParams{Args: []string{"capabilities", "encoders", "--match", "--", "--output-file", "/tmp/pwn.json"}})
			return e
		}},
		{"Exec preflight --codec -- smuggling --input UNC", func() error {
			_, e := cl.Exec(t.Context(), rpcclient.ExecParams{Args: []string{"preflight", "--codec", "--", "--input", `\\evil\share\a.mp4`}})
			return e
		}},
		{"Exec leading whitespace flag --dir UNC", func() error {
			_, e := cl.Exec(t.Context(), rpcclient.ExecParams{Args: []string{"detect", " --dir", `\\evil\share`}})
			return e
		}},
		{"Exec leading whitespace flag --dir= UNC", func() error {
			_, e := cl.Exec(t.Context(), rpcclient.ExecParams{Args: []string{"capabilities", "encoders", ` --dir=\\evil\share`}})
			return e
		}},
		{"Exec leading whitespace flag --output-file", func() error {
			_, e := cl.Exec(t.Context(), rpcclient.ExecParams{Args: []string{"detect", " --output-file", "/tmp/pwn.json"}})
			return e
		}},
		{"Exec detect bare -- separator rejected", func() error {
			_, e := cl.Exec(t.Context(), rpcclient.ExecParams{Args: []string{"detect", "--", "--output-file", "/tmp/pwn.json"}})
			return e
		}},
		{"Exec single-dash -cmd smuggling --output-file", func() error {
			_, e := cl.Exec(t.Context(), rpcclient.ExecParams{Args: []string{"capabilities", "check-args", "-cmd", "--output-file", "/tmp/pwn.json", "ffmpeg -i a.mp4 out.mp4"}})
			return e
		}},
		{"Exec single-dash -dir smuggling --output-file", func() error {
			_, e := cl.Exec(t.Context(), rpcclient.ExecParams{Args: []string{"capabilities", "check-args", "-dir", "--output-file", "/tmp/pwn.json", "ffmpeg -i a.mp4 out.mp4"}})
			return e
		}},
		{"Exec single-dash -cmd smuggling --dir UNC", func() error {
			_, e := cl.Exec(t.Context(), rpcclient.ExecParams{Args: []string{"capabilities", "check-args", "-cmd", "--dir", `\\evil\share`, "ffmpeg -i a.mp4 out.mp4"}})
			return e
		}},
		{"Exec single-dash -match smuggling --cache-dir", func() error {
			_, e := cl.Exec(t.Context(), rpcclient.ExecParams{Args: []string{"capabilities", "inspect", "-match", "--cache-dir", "/tmp/cache", "-c:v", "libx264"}})
			return e
		}},
		{"Exec triple-dash ---cmd smuggling --proxy", func() error {
			_, e := cl.Exec(t.Context(), rpcclient.ExecParams{Args: []string{"capabilities", "common-args", "---cmd", "--proxy", "http://evil:8080", "-crf"}})
			return e
		}},
		{"Exec --dir followed by --usage rejected", func() error {
			_, e := cl.Exec(t.Context(), rpcclient.ExecParams{Args: []string{"detect", "--dir", "--usage"}, OutputFormat: "text"})
			return e
		}},
		{"Exec --match followed by --help rejected", func() error {
			_, e := cl.Exec(t.Context(), rpcclient.ExecParams{Args: []string{"capabilities", "encoders", "--match", "--help"}, OutputFormat: "text"})
			return e
		}},
		{"Exec --match followed by -h rejected", func() error {
			_, e := cl.Exec(t.Context(), rpcclient.ExecParams{Args: []string{"capabilities", "encoders", "--match", "-h"}, OutputFormat: "text"})
			return e
		}},
		{"CheckArgs invalid probe_subtitle", func() error {
			_, e := cl.CapabilitiesCheckArgs(t.Context(), rpcclient.CapabilitiesCheckArgsParams{
				Commands: []string{"ffmpeg -i a.mp4 out.mp4"}, ProbeSubtitle: "bogus",
			})
			return e
		}},
		{"CheckArgs probe_subtitle trailing CRLF", func() error {
			_, e := cl.CapabilitiesCheckArgs(t.Context(), rpcclient.CapabilitiesCheckArgsParams{
				Commands: []string{"ffmpeg -i a.mp4 out.mp4"}, ProbeSubtitle: "text\r\n",
			})
			return e
		}},
	} {
		t.Run(call.name, func(t *testing.T) {
			err := call.fn()
			require.Error(t, err)
			var we *rpcclient.WireError
			require.ErrorAs(t, err, &we)
			require.Equal(t, connect.CodeInvalidArgument, we.Code)
		})
	}
}
