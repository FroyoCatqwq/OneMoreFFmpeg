package rpc_test

import (
	"context"
	"io"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"connectrpc.com/connect/v2"
	"connectrpc.com/connect/v2/connectinprocess"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/core/model"
	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/engine"
	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/engine/enginetest"
	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/rpc"
	"github.com/FroyoCatqwq/OneMoreFFmpeg/pkg/rpcclient"
)

func TestRPCHeaderDefaultTargetPrecedenceAndTransports(t *testing.T) {
	skipServeOnDarwin(t)

	var (
		mu             sync.Mutex
		capTargets     []engine.TargetSpec
		checkTargets   []engine.TargetSpec
		checkCmds      [][]string
		preflightTgts  []engine.TargetSpec
		execArgsRecord [][]string
	)
	recordTarget := func(dst *[]engine.TargetSpec, spec engine.TargetSpec) {
		mu.Lock()
		defer mu.Unlock()
		*dst = append(*dst, spec)
	}

	stub := enginetest.NewStub()
	stub.OnCapabilitiesList = func(_ context.Context, req engine.CapabilitiesListRequest) (model.CapabilityListData, error) {
		recordTarget(&capTargets, req.Base.Target)
		return model.CapabilityListData{
			Schema:         model.CapabilityListSchema,
			InstallationID: "inst-hdr",
			Kind:           req.Kind,
			Entries:        []model.CapabilityEntry{{Name: "libx264", Flags: "Video"}},
		}, nil
	}
	stub.OnCapabilitiesCheckArgs = func(_ context.Context, req engine.CapabilitiesCheckArgsRequest) (model.CapabilityCheckArgsData, error) {
		mu.Lock()
		checkTargets = append(checkTargets, req.Base.Target)
		checkCmds = append(checkCmds, append([]string(nil), req.Commands...))
		mu.Unlock()
		return model.CapabilityCheckArgsData{
			Schema:  model.CapabilityCheckArgsSchema,
			Total:   len(req.Commands),
			Valid:   len(req.Commands),
			Results: []model.CheckArgsCommandResult{{Command: req.Commands[0], Valid: true, Mode: "full"}},
		}, nil
	}
	stub.OnPreflight = func(_ context.Context, req engine.PreflightRequest) (model.PreflightData, error) {
		recordTarget(&preflightTgts, req.Target)
		return model.PreflightData{
			Schema:         model.PreflightSchema,
			InstallationID: "inst-hdr",
			Scope:          "custom",
			Checks:         []model.PreflightCheck{{Kind: "encoder", Name: "libx264", Status: model.PreflightStatusSupported}},
			Summary:        model.PreflightSummary{Total: 1, Supported: 1},
		}.Normalize(), nil
	}

	readyPath := filepath.Join(t.TempDir(), "header-target-ready.json")
	srv, err := rpc.NewServer(rpc.ServerConfig{
		Listen:        "http://127.0.0.1:0",
		InsecureHTTP:  true,
		ReadyFile:     readyPath,
		AuthToken:     "tok-header-target",
		Version:       stub.BuildInfo(),
		Engine:        stub,
		DefaultTarget: engine.DefaultTarget{Dir: "/srv/tier3"},
		Executor: func(_ context.Context, args []string, stdout, _ io.Writer) int {
			mu.Lock()
			execArgsRecord = append(execArgsRecord, append([]string(nil), args...))
			mu.Unlock()
			_, _ = io.WriteString(stdout, `{"type":"done","seq":1,"schema":"omf.stream/v2","command":"capabilities"}`+"\n")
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

	// Verify internal/rpc Client TypedCaller parity (Healthz, DiscoverCapabilities, SupportsFeature/Method, DefaultTarget).
	clJSON, err := rpc.NewClient(rpc.ClientConfig{
		Endpoint:      info.Endpoint,
		AuthToken:     "tok-header-target",
		DefaultTarget: rpcclient.DefaultTarget{FFmpeg: "/hdr/tier2/ffmpeg"},
	})
	require.NoError(t, err)
	defer clJSON.Close()

	hz, err := clJSON.Healthz(t.Context())
	require.NoError(t, err)
	require.True(t, hz.OK)
	require.Contains(t, hz.Features, "rpc-header-target")

	hasFeat, err := clJSON.SupportsFeature(t.Context(), "rpc-header-target")
	require.NoError(t, err)
	require.True(t, hasFeat)
	hasMethod, err := clJSON.SupportsMethod(t.Context(), "CapabilitiesCheckArgs")
	require.NoError(t, err)
	require.True(t, hasMethod)
	_, err = clJSON.RefreshCapabilities(t.Context())
	require.NoError(t, err)

	// Valid X-OMF-Default-* headers on non-target RPCs (Ping / Detect) must succeed cleanly.
	_, err = clJSON.Ping(t.Context())
	require.NoError(t, err)
	_, err = clJSON.Detect(t.Context(), rpcclient.DetectParams{NoPath: true})
	require.NoError(t, err)

	// 1. Tier 2 (X-OMF-Default-FFmpeg) overrides Tier 3 (server --default-dir).
	_, err = clJSON.CapabilitiesList(t.Context(), rpcclient.CapabilitiesListParams{Kind: "encoders"})
	require.NoError(t, err)

	// 2. Tier 1 (explicit request param) overrides Tier 2 header and Tier 3 server default.
	_, err = clJSON.CapabilitiesList(t.Context(), rpcclient.CapabilitiesListParams{Kind: "encoders", InstallationID: "inst-tier1"})
	require.NoError(t, err)

	// 3. Clearing per-request header falls back to Tier 3 (server --default-dir).
	_, err = clJSON.CapabilitiesList(rpcclient.WithDefaultTarget(t.Context(), rpcclient.DefaultTarget{}), rpcclient.CapabilitiesListParams{Kind: "encoders"})
	require.NoError(t, err)

	// 4. Long (>1024 B, <=4096 B) CapabilitiesCheckArgs command succeeds over both JSON and CBOR with header target.
	longCmd := "ffmpeg -i input.mkv -vf " + strings.Repeat("scale=1920:1080,", 85) + "format=yuv420p -c:v libx264 out.mkv"
	require.Greater(t, len(longCmd), 1200)
	require.Less(t, len(longCmd), 4096)

	_, err = clJSON.CapabilitiesCheckArgs(t.Context(), rpcclient.CapabilitiesCheckArgsParams{
		Commands:   []string{longCmd},
		StaticOnly: true,
	})
	require.NoError(t, err)

	clCBOR, err := rpc.NewClient(rpc.ClientConfig{
		Endpoint:      info.Endpoint,
		Codec:         rpcclient.CodecCBOR,
		AuthToken:     "tok-header-target",
		DefaultTarget: rpcclient.DefaultTarget{Dir: "/hdr/cbor-dir"},
	})
	require.NoError(t, err)
	defer clCBOR.Close()

	_, err = clCBOR.CapabilitiesCheckArgs(t.Context(), rpcclient.CapabilitiesCheckArgsParams{
		Commands:   []string{longCmd},
		StaticOnly: true,
	})
	require.NoError(t, err)

	// 5. PreflightStream (Connect server-stream) and raw NDJSON stream honor X-OMF-Default-* headers.
	pfCount := 0
	for _, serr := range clJSON.PreflightStream(
		rpcclient.WithDefaultTarget(t.Context(), rpcclient.DefaultTarget{InstallationID: "inst-pf-stream"}),
		rpcclient.PreflightParams{Codecs: rpcclient.StringList{"libx264"}},
	) {
		require.NoError(t, serr)
		pfCount++
	}
	require.Greater(t, pfCount, 0)

	ndjsonCount := 0
	for _, serr := range clJSON.StreamRawNDJSON(
		rpcclient.WithDefaultTarget(t.Context(), rpcclient.DefaultTarget{Dir: "/hdr/raw-ndjson"}),
		rpcclient.SpecPreflightStream.Procedure,
		rpcclient.PreflightParams{Codecs: rpcclient.StringList{"libx264"}},
	) {
		require.NoError(t, serr)
		ndjsonCount++
	}
	require.Greater(t, ndjsonCount, 0)

	// 6. Exec and ExecStream inject single-token --flag=value from header target.
	_, err = clJSON.Exec(t.Context(), rpcclient.ExecParams{
		Args: []string{"capabilities", "inspect", "--", "-c:v", "libx264"},
	})
	require.NoError(t, err)
	streamFrames := 0
	for _, serr := range clJSON.StreamFrames(t.Context(), rpcclient.ExecParams{
		Args: []string{"capabilities", "encoders"},
	}) {
		require.NoError(t, serr)
		streamFrames++
	}
	require.Equal(t, 1, streamFrames)

	// 7. connectinprocess (zero-network) reads Connect CallInfo headers directly.
	inproc := connectinprocess.New(srv.ConnectServer(), connectinprocess.WithCopyFunc(rpcclient.JSONCopy))
	inprocEp, err := rpcclient.ParseEndpoint("http://127.0.0.1:0", "")
	require.NoError(t, err)
	inprocCli, err := rpcclient.New(rpcclient.Config{Endpoint: inprocEp, ConnectTransport: inproc})
	require.NoError(t, err)
	inprocCtx, callInfo := connect.NewClientContext(t.Context())
	callInfo.RequestHeader().Set(rpcclient.HeaderDefaultFFmpeg, "/inproc/bin/ffmpeg")
	_, err = inprocCli.CapabilitiesList(inprocCtx, rpcclient.CapabilitiesListParams{Kind: "encoders"})
	require.NoError(t, err)

	mu.Lock()
	defer mu.Unlock()
	require.Len(t, capTargets, 4)
	assert.Equal(t, "/hdr/tier2/ffmpeg", capTargets[0].FFmpegPath)
	assert.Empty(t, capTargets[0].Dir)
	assert.Equal(t, "inst-tier1", capTargets[1].InstallationID)
	assert.Empty(t, capTargets[1].FFmpegPath)
	assert.Equal(t, "/srv/tier3", capTargets[2].Dir)
	assert.Equal(t, "/inproc/bin/ffmpeg", capTargets[3].FFmpegPath)

	require.Len(t, checkTargets, 2)
	assert.Equal(t, "/hdr/tier2/ffmpeg", checkTargets[0].FFmpegPath)
	assert.Equal(t, "/hdr/cbor-dir", checkTargets[1].Dir)
	assert.Equal(t, longCmd, checkCmds[0][0])
	assert.Equal(t, longCmd, checkCmds[1][0])

	require.Len(t, preflightTgts, 2)
	assert.Equal(t, "inst-pf-stream", preflightTgts[0].InstallationID)
	assert.Equal(t, "/hdr/raw-ndjson", preflightTgts[1].Dir)

	require.Len(t, execArgsRecord, 2)
	assert.Contains(t, strings.Join(execArgsRecord[0], " "), "capabilities inspect --ffmpeg=/hdr/tier2/ffmpeg -- -c:v libx264")
	assert.Contains(t, strings.Join(execArgsRecord[1], " "), "capabilities encoders --ffmpeg=/hdr/tier2/ffmpeg")
}

func TestRPCHeaderDefaultTargetAppliesToExecWithoutServerDefault(t *testing.T) {
	skipServeOnDarwin(t)

	var (
		mu       sync.Mutex
		seenArgs [][]string
	)
	stub := enginetest.NewStub()
	readyPath := filepath.Join(t.TempDir(), "no-srv-default-ready.json")
	srv, err := rpc.NewServer(rpc.ServerConfig{
		Listen:       "http://127.0.0.1:0",
		InsecureHTTP: true,
		ReadyFile:    readyPath,
		Version:      stub.BuildInfo(),
		Engine:       stub,
		Executor: func(_ context.Context, args []string, stdout, _ io.Writer) int {
			mu.Lock()
			seenArgs = append(seenArgs, append([]string(nil), args...))
			mu.Unlock()
			_, _ = io.WriteString(stdout, `{"schema":"omf.capabilities/v2","ok":true,"command":"capabilities","data":{"ok":true}}`)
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
	cl, err := rpc.NewClient(rpc.ClientConfig{
		Endpoint:      info.Endpoint,
		DefaultTarget: rpcclient.DefaultTarget{Dir: "/hdr/only-dir"},
	})
	require.NoError(t, err)
	defer cl.Close()

	_, err = cl.Exec(t.Context(), rpcclient.ExecParams{
		Args: []string{"capabilities", "encoders"},
	})
	require.NoError(t, err)

	// Flag-aware scanning must not split value-flag operands like `--match --`
	// or misread `--match --dir` as an explicit target selector.
	_, err = cl.Exec(t.Context(), rpcclient.ExecParams{
		Args: []string{"capabilities", "topic", "--match", "--", "encoder=libx264"},
	})
	require.NoError(t, err)
	_, err = cl.Exec(t.Context(), rpcclient.ExecParams{
		Args: []string{"capabilities", "encoders", "--match", "--"},
	})
	require.NoError(t, err)
	_, err = cl.Exec(t.Context(), rpcclient.ExecParams{
		Args: []string{"capabilities", "encoders", "--match", "--dir"},
	})
	require.NoError(t, err)
	_, err = cl.Exec(t.Context(), rpcclient.ExecParams{
		Args: []string{"capabilities", "encoders", "--match", "--", "--dir", "/explicit"},
	})
	require.NoError(t, err)

	mu.Lock()
	defer mu.Unlock()
	require.Len(t, seenArgs, 5)
	assert.Contains(t, strings.Join(seenArgs[0], " "), "capabilities encoders --dir=/hdr/only-dir")
	assert.Contains(t, strings.Join(seenArgs[1], " "), "capabilities topic --match -- encoder=libx264 --dir=/hdr/only-dir")
	assert.Contains(t, strings.Join(seenArgs[2], " "), "capabilities encoders --match -- --dir=/hdr/only-dir")
	assert.Contains(t, strings.Join(seenArgs[3], " "), "capabilities encoders --match --dir --dir=/hdr/only-dir")
	assert.NotContains(t, strings.Join(seenArgs[4], " "), "--dir=/hdr/only-dir")
}

func TestRPCHeaderDefaultTargetConcurrentIsolation(t *testing.T) {
	skipServeOnDarwin(t)

	stub := enginetest.NewStub()
	stub.OnCapabilitiesList = func(_ context.Context, req engine.CapabilitiesListRequest) (model.CapabilityListData, error) {
		return model.CapabilityListData{
			Schema:         model.CapabilityListSchema,
			InstallationID: req.Base.Target.FFmpegPath,
			Kind:           req.Kind,
			Entries:        []model.CapabilityEntry{{Name: req.Base.Target.FFmpegPath, Flags: "Video"}},
		}, nil
	}
	stub.OnPreflight = func(_ context.Context, req engine.PreflightRequest) (model.PreflightData, error) {
		return model.PreflightData{
			Schema:         model.PreflightSchema,
			InstallationID: req.Target.FFmpegPath,
			Scope:          "custom",
			Checks:         []model.PreflightCheck{{Kind: "encoder", Name: req.Target.FFmpegPath, Status: model.PreflightStatusSupported}},
			Summary:        model.PreflightSummary{Total: 1, Supported: 1},
		}.Normalize(), nil
	}

	readyPath := filepath.Join(t.TempDir(), "concurrent-hdr-ready.json")
	srv, err := rpc.NewServer(rpc.ServerConfig{
		Listen:        "http://127.0.0.1:0",
		InsecureHTTP:  true,
		ReadyFile:     readyPath,
		Version:       stub.BuildInfo(),
		Engine:        stub,
		DefaultTarget: engine.DefaultTarget{FFmpegPath: "/srv/fallback"},
		Stderr:        io.Discard,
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

	const workers = 6
	var wg sync.WaitGroup
	errCh := make(chan error, workers*3)
	for w := range workers {
		wg.Add(1)
		go func(id int) {
			defer wg.Done()
			wantFF := "/worker/ffmpeg-" + string(rune('a'+id))
			wCtx := rpcclient.WithDefaultTarget(t.Context(), rpcclient.DefaultTarget{FFmpeg: wantFF})

			// 1. Connect unary
			res, uerr := cl.CapabilitiesList(wCtx, rpcclient.CapabilitiesListParams{Kind: "encoders"})
			if uerr != nil {
				errCh <- uerr
				return
			}
			if !strings.Contains(string(res.Payload), wantFF) {
				errCh <- assert.AnError
				return
			}
			// 2. Connect server-stream
			var pfHit bool
			for line, serr := range cl.PreflightStream(wCtx, rpcclient.PreflightParams{Codecs: rpcclient.StringList{"libx264"}}) {
				if serr != nil {
					errCh <- serr
					return
				}
				if strings.Contains(string(line), wantFF) {
					pfHit = true
				}
			}
			if !pfHit {
				errCh <- assert.AnError
				return
			}
			// 3. Raw NDJSON
			var ndHit bool
			for line, serr := range cl.StreamRawNDJSON(wCtx, rpcclient.SpecPreflightStream.Procedure, rpcclient.PreflightParams{Codecs: rpcclient.StringList{"libx264"}}) {
				if serr != nil {
					errCh <- serr
					return
				}
				if strings.Contains(string(line), wantFF) {
					ndHit = true
				}
			}
			if !ndHit {
				errCh <- assert.AnError
			}
		}(w)
	}
	wg.Wait()
	close(errCh)
	for werr := range errCh {
		require.NoError(t, werr)
	}
}
