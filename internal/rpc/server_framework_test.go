package rpc_test

import (
	"context"
	"errors"
	"io"
	"net/http"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/core/model"
	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/engine"
	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/engine/enginetest"
	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/rpc"
	"github.com/FroyoCatqwq/OneMoreFFmpeg/pkg/rpcclient"
	"github.com/stretchr/testify/require"
)

// TestRPCFrameworkDownstreamSimulation simulates a full external consumer (such as
// CodecPilot's omfbridge): WaitReadyFile, Bearer token auth, X-Request-Id propagation,
// all 17 Connect-RPC v2 procedures across json/cbor/ndjson, DecodeData[T],
// StreamRawNDJSON, and HTTP/1.1 OnDeprecation notification.
func TestRPCFrameworkDownstreamSimulation(t *testing.T) {
	if runtime.GOOS == "darwin" {
		t.Skip("one-more-ffmpeg serve is intentionally disabled on macOS (client-only)")
	}
	stub := enginetest.NewStub()
	baseStub := enginetest.NewStub()

	var (
		gotStrict      atomic.Bool
		gotVirtualGPU  atomic.Bool
		gotNoValidate  atomic.Bool
		gotCapMatch    atomic.Value
		gotVerifyDec   atomic.Bool
		gotSkipHW      atomic.Bool
		gotTopic       atomic.Value
		gotCommonArg   atomic.Value
		gotInspectCnt  atomic.Int32
		gotBatchSpecs  atomic.Int32
		gotValidateCnt atomic.Int32
	)

	stub.OnDoctor = func(ctx context.Context, req engine.DoctorRequest) (model.DoctorData, error) {
		if req.Strict {
			gotStrict.Store(true)
		}
		return baseStub.Doctor(ctx, req)
	}
	stub.OnHardware = func(ctx context.Context, req engine.HardwareRequest) (model.HardwareData, error) {
		if req.IncludeVirtual && req.SkipRuntimeProbe {
			gotVirtualGPU.Store(true)
		}
		return baseStub.Hardware(ctx, req)
	}
	stub.OnDetect = func(ctx context.Context, req engine.DetectRequest) (model.DetectData, error) {
		if req.Options.NoValidate {
			gotNoValidate.Store(true)
		}
		return baseStub.Detect(ctx, req)
	}
	stub.OnValidate = func(ctx context.Context, req engine.ValidateRequest) (engine.ValidateResult, error) {
		gotValidateCnt.Add(1)
		return baseStub.Validate(ctx, req)
	}
	stub.OnCapabilitiesList = func(ctx context.Context, req engine.CapabilitiesListRequest) (model.CapabilityListData, error) {
		gotCapMatch.Store(req.Match + "|" + req.FlagsFilter)
		return baseStub.CapabilitiesList(ctx, req)
	}
	stub.OnCapabilitiesHelp = func(ctx context.Context, req engine.CapabilitiesHelpRequest) (model.CapabilityHelpData, error) {
		gotTopic.Store(req.Topic + "|" + req.Match)
		return baseStub.CapabilitiesHelp(ctx, req)
	}
	stub.OnCapabilitiesCommonArg = func(ctx context.Context, req engine.CapabilitiesCommonArgRequest) (model.CapabilityHelpData, error) {
		gotCommonArg.Store(req.RawArg + "|" + req.ScopeTopic)
		return baseStub.CapabilitiesCommonArg(ctx, req)
	}
	stub.OnCapabilitiesInspect = func(ctx context.Context, req engine.CapabilitiesInspectRequest) (model.CapabilityInspectData, error) {
		gotInspectCnt.Store(int32(len(req.Args)))
		return baseStub.CapabilitiesInspect(ctx, req)
	}
	stub.OnCapabilitiesBatch = func(ctx context.Context, req engine.CapabilitiesBatchRequest) (model.CapabilityBatchData, error) {
		gotBatchSpecs.Store(int32(len(req.Specs)))
		return baseStub.CapabilitiesBatch(ctx, req)
	}
	stub.OnCapabilitiesCheckArgs = func(ctx context.Context, req engine.CapabilitiesCheckArgsRequest) (model.CapabilityCheckArgsData, error) {
		if req.Options.VerifyDecode {
			gotVerifyDec.Store(true)
		}
		return baseStub.CapabilitiesCheckArgs(ctx, req)
	}
	stub.OnPreflight = func(ctx context.Context, req engine.PreflightRequest) (model.PreflightData, error) {
		if req.SkipHardware && req.VerifyPlay {
			gotSkipHW.Store(true)
		}
		return baseStub.Preflight(ctx, req)
	}

	dir := t.TempDir()
	readyPath := filepath.Join(dir, "downstream-ready.json")
	caPath := filepath.Join(dir, "downstream-ca.pem")
	const secretToken = "omf-downstream-test-secret-2026"

	srv, err := rpc.NewServer(rpc.ServerConfig{
		Listen:        "https://127.0.0.1:0",
		TLSSelfSigned: true,
		TLSCAOut:      caPath,
		AuthToken:     secretToken,
		MaxConcurrent: 32,
		ReadyFile:     readyPath,
		Version:       stub.BuildInfo(),
		Engine:        stub,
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

	// 1. Downstream WaitReadyFile discovers endpoint and confirms auth_required=true.
	waitCtx, waitCancel := context.WithTimeout(t.Context(), 8*time.Second)
	defer waitCancel()
	info, err := rpcclient.WaitReadyFile(waitCtx, readyPath)
	require.NoError(t, err)
	require.True(t, info.AuthRequired)
	require.Contains(t, info.Codecs, rpcclient.CodecNDJSON)

	ep, err := rpcclient.ParseEndpoint(info.Endpoint, "")
	require.NoError(t, err)

	// 2. Unauthenticated & wrong-token clients are rejected on RPC & raw NDJSON, while /healthz works.
	hc, fb, err := rpcclient.NewHTTPClientWithOptions(ep, rpcclient.TransportOptions{CAFile: caPath, DisableHTTP3: true})
	require.NoError(t, err)
	defer fb.Close()
	hzReq, err := http.NewRequestWithContext(t.Context(), http.MethodGet, ep.BaseURL+"/healthz", nil)
	require.NoError(t, err)
	hzReq.Header.Set("X-Request-Id", "cp-downstream-trace-42")
	hzResp, err := hc.Do(hzReq)
	require.NoError(t, err)
	_ = hzResp.Body.Close()
	require.Equal(t, http.StatusOK, hzResp.StatusCode)
	require.Equal(t, "cp-downstream-trace-42", hzResp.Header.Get("X-Request-Id"))

	noAuthCl, err := rpcclient.New(rpcclient.Config{Endpoint: ep, CAFile: caPath, Codec: rpcclient.CodecCBOR})
	require.NoError(t, err)
	defer noAuthCl.Close()
	_, err = noAuthCl.Ping(t.Context())
	require.Error(t, err, "missing bearer token must fail")
	for _, sErr := range noAuthCl.StreamRawNDJSON(t.Context(), "Validate", rpcclient.ValidateParams{}) {
		require.Error(t, sErr, "raw NDJSON without bearer token must fail with 401")
		break
	}

	wrongAuthCl, err := rpcclient.New(rpcclient.Config{Endpoint: ep, CAFile: caPath, AuthToken: "wrong-token"})
	require.NoError(t, err)
	defer wrongAuthCl.Close()
	_, err = wrongAuthCl.Validate(t.Context(), rpcclient.ValidateParams{})
	require.Error(t, err, "invalid bearer token must fail")

	// 3. Authenticated downstream client exercises all 17 procedures across json/cbor/ndjson.
	for _, codec := range []string{rpcclient.CodecJSON, rpcclient.CodecCBOR, rpcclient.CodecNDJSON} {
		cl, cerr := rpcclient.New(rpcclient.Config{
			Endpoint:  ep,
			CAFile:    caPath,
			Codec:     codec,
			AuthToken: secretToken,
			Headers:   map[string]string{"X-Request-Id": "cp-req-" + codec},
		})
		require.NoError(t, cerr, codec)

		ping, perr := cl.Ping(t.Context())
		require.NoError(t, perr, codec)
		require.True(t, ping.OK && ping.AuthRequired, codec)
		require.Contains(t, []string{"h3", "h2", "h2c", "http/1.1"}, ping.HTTPProtocol, codec)

		methods, merr := cl.Methods(t.Context())
		require.NoError(t, merr, codec)
		require.Len(t, methods, 19, codec)

		verRes, verr := cl.Version(t.Context(), rpcclient.SimpleQueryParams{Detail: "full"})
		require.NoError(t, verr, codec)
		verData, derr := rpcclient.DecodeData[map[string]any](verRes)
		require.NoError(t, derr, codec)
		require.Equal(t, "OneMoreFFmpeg", verData["name"], codec)

		_, err = cl.Hardware(t.Context(), rpcclient.SimpleQueryParams{IncludeVirtual: true, SkipRuntimeProbe: true})
		require.NoError(t, err, codec)
		_, err = cl.Detect(t.Context(), rpcclient.SimpleQueryParams{NoValidate: true})
		require.NoError(t, err, codec)
		_, err = cl.Doctor(t.Context(), rpcclient.SimpleQueryParams{Strict: true})
		require.NoError(t, err, codec)

		valRes, err := cl.Validate(t.Context(), rpcclient.ValidateParams{Detail: "standard"})
		require.NoError(t, err, codec)
		require.Equal(t, 0, valRes.ExitCode, codec)

		capListRes, err := cl.CapabilitiesList(t.Context(), rpcclient.CapabilitiesListParams{
			Kind: "encoders", Match: "h264", Flags: "Video", Refresh: true, Detail: "standard",
		})
		require.NoError(t, err, codec)
		require.Equal(t, 0, capListRes.ExitCode, codec)

		optRes, err := cl.CapabilitiesOptions(t.Context(), rpcclient.CapabilitiesOptionsParams{
			Scope: "long", Detail: "standard",
		})
		require.NoError(t, err, codec)
		require.Equal(t, 0, optRes.ExitCode, codec)

		profRes, err := cl.CapabilitiesProfile(t.Context(), rpcclient.CapabilitiesProfileParams{
			Detail: "full",
		})
		require.NoError(t, err, codec)
		require.Equal(t, 0, profRes.ExitCode, codec)

		topicRes, err := cl.CapabilitiesTopic(t.Context(), rpcclient.CapabilitiesTopicParams{
			Topic: "encoder=libx264", Match: "crf", Detail: "full",
		})
		require.NoError(t, err, codec)
		require.Equal(t, 0, topicRes.ExitCode, codec)

		commonRes, err := cl.CapabilitiesCommonArgs(t.Context(), rpcclient.CapabilitiesCommonArgsParams{
			Arg: "-crf", ScopeTopic: "encoder=libx264", Detail: "full",
		})
		require.NoError(t, err, codec)
		require.Equal(t, 0, commonRes.ExitCode, codec)

		inspectRes, err := cl.CapabilitiesInspect(t.Context(), rpcclient.CapabilitiesInspectParams{
			Args: []string{"-c:v", "libx264", "-vf", "scale=1280:-2"}, Detail: "standard",
		})
		require.NoError(t, err, codec)
		require.Equal(t, 0, inspectRes.ExitCode, codec)

		batchRes, err := cl.CapabilitiesBatch(t.Context(), rpcclient.CapabilitiesBatchParams{
			Lists: []string{"encoders"}, Topics: []string{"encoder=libx264"}, CommonArgs: []string{"-crf"}, Detail: "standard",
		})
		require.NoError(t, err, codec)
		require.Equal(t, 0, batchRes.ExitCode, codec)

		checkRes, err := cl.CapabilitiesCheckArgs(t.Context(), rpcclient.CapabilitiesCheckArgsParams{
			Commands: []string{"ffmpeg -i in.mp4 -c:v libx264 out.mp4"}, VerifyDecode: true, Concurrency: 4, Detail: "full",
		})
		require.NoError(t, err, codec)
		require.Equal(t, 0, checkRes.ExitCode, codec)

		pfRes, err := cl.Preflight(t.Context(), rpcclient.PreflightParams{
			Scope: "auto", MediaTypes: []string{"video"}, VerifyPlay: true, SkipHardware: true, Detail: "standard",
		})
		require.NoError(t, err, codec)
		require.Equal(t, 0, pfRes.ExitCode, codec)

		// Raw Accept: application/x-ndjson streaming on new typed procedure via SDK helper
		var rawFrames []rpcclient.StreamFrame
		for line, rerr := range cl.StreamRawNDJSON(t.Context(), "CapabilitiesCheckArgs", rpcclient.CapabilitiesCheckArgsParams{
			Commands: []string{"ffmpeg -i in.mp4 -c:v libx264 out.mp4"}, StaticOnly: true,
		}) {
			require.NoError(t, rerr, codec)
			f, ferr := rpcclient.DecodeStreamFrame(line)
			require.NoError(t, ferr, codec)
			rawFrames = append(rawFrames, f)
		}
		require.GreaterOrEqual(t, len(rawFrames), 2, codec)
		require.Equal(t, "meta", rawFrames[0].Type, codec)
		require.Equal(t, "end", rawFrames[len(rawFrames)-1].Type, codec)

		cl.Close()
	}

	require.True(t, gotStrict.Load(), "Doctor Strict flag must forward")
	require.True(t, gotVirtualGPU.Load(), "Hardware IncludeVirtual+SkipRuntimeProbe must forward")
	require.True(t, gotNoValidate.Load(), "Detect NoValidate must forward")
	require.Equal(t, "h264|Video", gotCapMatch.Load())
	require.Equal(t, "encoder=libx264|crf", gotTopic.Load())
	require.Equal(t, "-crf|encoder=libx264", gotCommonArg.Load())
	require.Equal(t, int32(4), gotInspectCnt.Load())
	require.Equal(t, int32(3), gotBatchSpecs.Load())
	require.True(t, gotVerifyDec.Load(), "CapabilitiesCheckArgs VerifyDecode must forward")
	require.True(t, gotSkipHW.Load(), "Preflight SkipHardware+VerifyPlay must forward")
	require.GreaterOrEqual(t, gotValidateCnt.Load(), int32(3))

	// 4. Verify OnDeprecation callback & LastDeprecationWarning over forced HTTP/1.1.
	var depSeen atomic.Bool
	h1Cl, err := rpcclient.New(rpcclient.Config{
		Endpoint:     ep,
		CAFile:       caPath,
		AuthToken:    secretToken,
		DisableHTTP3: true,
		DisableHTTP2: true,
		OnDeprecation: func(proto, warning string) {
			if proto == "http/1.1" && strings.Contains(warning, "OMF-W1009") {
				depSeen.Store(true)
			}
		},
	})
	require.NoError(t, err)
	defer h1Cl.Close()
	_, err = h1Cl.Ping(t.Context())
	require.NoError(t, err)
	require.True(t, depSeen.Load(), "expected OnDeprecation callback on HTTP/1.1")
	require.Contains(t, h1Cl.LastDeprecationWarning(), "OMF-W1009")

	// 5. Concurrent stress regression (32 workers, mixed auth + 401 + new typed RPCs + raw NDJSON + mid-stream cancel).
	stressCl, err := rpcclient.New(rpcclient.Config{
		Endpoint:  ep,
		CAFile:    caPath,
		Codec:     rpcclient.CodecNDJSON,
		AuthToken: secretToken,
	})
	require.NoError(t, err)
	defer stressCl.Close()

	const workers = 32
	const totalJobs = 192
	jobs := make(chan int, totalJobs)
	for i := range totalJobs {
		jobs <- i
	}
	close(jobs)

	var errCount atomic.Int64
	var wg sync.WaitGroup
	for range workers {
		wg.Go(func() {
			for id := range jobs {
				switch id % 8 {
				case 0:
					if _, e := stressCl.Validate(t.Context(), rpcclient.ValidateParams{}); e != nil {
						errCount.Add(1)
					}
				case 1:
					if _, e := stressCl.CapabilitiesTopic(t.Context(), rpcclient.CapabilitiesTopicParams{Topic: "encoder=libx264"}); e != nil {
						errCount.Add(1)
					}
				case 2:
					if _, e := stressCl.CapabilitiesCommonArgs(t.Context(), rpcclient.CapabilitiesCommonArgsParams{Arg: "-crf"}); e != nil {
						errCount.Add(1)
					}
				case 3:
					if _, e := stressCl.CapabilitiesInspect(t.Context(), rpcclient.CapabilitiesInspectParams{Args: []string{"-c:v", "libx264"}}); e != nil {
						errCount.Add(1)
					}
				case 4:
					if _, e := stressCl.CapabilitiesBatch(t.Context(), rpcclient.CapabilitiesBatchParams{Lists: []string{"encoders"}}); e != nil {
						errCount.Add(1)
					}
				case 5:
					if _, e := stressCl.CapabilitiesCheckArgs(t.Context(), rpcclient.CapabilitiesCheckArgsParams{Commands: []string{"ffmpeg -i in.mp4 out.mp4"}, StaticOnly: true}); e != nil {
						errCount.Add(1)
					}
				case 6:
					cctx, ccancel := context.WithCancel(t.Context())
					for _, se := range stressCl.StreamRawNDJSON(cctx, "PreflightStream", rpcclient.PreflightParams{Scope: "auto"}) {
						if se != nil && !errors.Is(cctx.Err(), context.Canceled) {
							errCount.Add(1)
						}
						ccancel()
						break
					}
					ccancel()
				case 7:
					// Unauthorized probe must fail cleanly without leaking concurrency slots.
					if _, e := noAuthCl.Validate(t.Context(), rpcclient.ValidateParams{}); e == nil {
						errCount.Add(1)
					}
				}
			}
		})
	}
	wg.Wait()
	require.Zero(t, errCount.Load(), "stress regression had unexpected errors")

	postPing, err := stressCl.Ping(t.Context())
	require.NoError(t, err)
	require.True(t, postPing.OK)
}
