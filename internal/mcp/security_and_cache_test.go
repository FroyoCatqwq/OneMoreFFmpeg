package mcp_test

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"io"
	"strings"
	"sync"
	"testing"

	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/core/buildinfo"
	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/engine"
	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/engine/enginetest"
	appmcp "github.com/FroyoCatqwq/OneMoreFFmpeg/internal/mcp"
	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/testutil"
	sdkmcp "github.com/modelcontextprotocol/go-sdk/mcp"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestSecurityBlocksDangerousInputsAndSchemes(t *testing.T) {
	stub := enginetest.NewStub()
	session := connectTestSession(t, stub)

	blockedInputs := []string{
		"http://169.254.169.254/latest/meta-data",
		"https://example.com/stream.m3u8",
		"rtsp://127.0.0.1:554/live",
		"smb://10.0.0.1/share/test.mp4",
		"file:///etc/passwd",
		"pipe:0",
		"concat:a.mp4|b.mp4",
		`\\10.0.0.1\share\video.mp4`,
		"//server/share/video.mp4",
		"local.mp4\ninjected",
	}
	for _, inp := range blockedInputs {
		res, err := session.CallTool(t.Context(), &sdkmcp.CallToolParams{
			Name:      "ffmpeg_preflight",
			Arguments: map[string]any{"codec": "libx264", "input": inp},
		})
		require.NoError(t, err)
		assert.True(t, res.IsError, "input %q must be rejected", inp)
		env := decodeToolEnvelope(t, res)
		assert.Equal(t, "OMF-E1001", env["error"].(map[string]any)["code"])
	}

	// Empty commands, control chars, and >16 commands must be rejected.
	badCheckArgs := []map[string]any{
		{"commands": []string{}},
		{"commands": []string{"   "}},
		{"commands": []string{"ffmpeg -i a.mp4\nrm -rf /"}},
		{"commands": []string{"ffmpeg -i a.mp4"}, "concurrency": -1},
		{"commands": make([]string, 17)},
	}
	for i, args := range badCheckArgs {
		if i == 4 {
			cmds := make([]string, 17)
			for j := range cmds {
				cmds[j] = "ffmpeg -i in.mp4 out.mp4"
			}
			args["commands"] = cmds
		}
		res, err := session.CallTool(t.Context(), &sdkmcp.CallToolParams{
			Name:      "ffmpeg_capabilities_check_args",
			Arguments: args,
		})
		require.NoError(t, err)
		assert.True(t, res.IsError, "case %d must fail", i)
		env := decodeToolEnvelope(t, res)
		assert.Equal(t, "OMF-E1001", env["error"].(map[string]any)["code"])
	}

	// Control characters in target/kind/topic must be rejected.
	res, err := session.CallTool(t.Context(), &sdkmcp.CallToolParams{
		Name:      "ffmpeg_capabilities_list",
		Arguments: map[string]any{"kind": "encoders\r\n"},
	})
	require.NoError(t, err)
	assert.True(t, res.IsError)
	assert.Equal(t, "OMF-E1001", decodeToolEnvelope(t, res)["error"].(map[string]any)["code"])

	// Empty/malformed inputs for new tools (common_args, inspect, batch, validate) must fail before hitting engine.
	newToolBadCases := []struct {
		name string
		args map[string]any
	}{
		{"ffmpeg_capabilities_common_args", map[string]any{"arg": "   "}},
		{"ffmpeg_capabilities_common_args", map[string]any{"arg": "-crf\n"}},
		{"ffmpeg_capabilities_inspect", map[string]any{"args": []string{}}},
		{"ffmpeg_capabilities_inspect", map[string]any{"args": []string{"-c:v", "libx264\r"}}},
		{"ffmpeg_capabilities_batch", map[string]any{}},
		{"ffmpeg_capabilities_batch", map[string]any{"lists": []string{"invalid_kind_xyz"}}},
		{"ffmpeg_validate", map[string]any{"dir": "/bad\npath"}},
	}
	for _, tc := range newToolBadCases {
		badRes, berr := session.CallTool(t.Context(), &sdkmcp.CallToolParams{
			Name:      tc.name,
			Arguments: tc.args,
		})
		require.NoError(t, berr, tc.name)
		assert.True(t, badRes.IsError, "tool %s args=%v must fail", tc.name, tc.args)
	}

	// Engine should never have been invoked for any blocked input.
	assert.Zero(t, stub.Calls.Load(), "blocked inputs must fail before calling engine")
}

func applyFakeEnv(t *testing.T, pairs []string) {
	t.Helper()
	for _, entry := range pairs {
		if k, v, ok := strings.Cut(entry, "="); ok {
			t.Setenv(k, v)
		}
	}
}

func TestCheckArgsBlocksDangerousFFmpegProbeOptionsViaRealEngine(t *testing.T) {
	t.Setenv("ONE_MORE_FFMPEG_HOME", t.TempDir())
	fake := testutil.NewFakeFFmpeg(t)
	applyFakeEnv(t, fake.CapabilityEnv())
	eng := engine.Default(buildinfo.New("v1.4.0-test", "abc1234", "2026-12-20T00:00:00Z"))
	session := connectTestSession(t, eng)

	res, err := session.CallTool(t.Context(), &sdkmcp.CallToolParams{
		Name: "ffmpeg_capabilities_check_args",
		Arguments: map[string]any{
			"ffmpeg": fake.FFmpegPath,
			"detail": "full",
			"commands": []string{
				"ffmpeg -report -i in.mp4 -c:v libx264 out.mp4",
				"ffmpeg -i http://169.254.169.254/a.mp4 -c:v libx264 out.mp4",
				"ffmpeg -i in.mp4 -vf movie=/etc/passwd out.mp4",
			},
		},
	})
	require.NoError(t, err)
	assert.False(t, res.IsError)

	env := decodeToolEnvelope(t, res)
	data := env["data"].(map[string]any)
	results := data["results"].([]any)
	require.Len(t, results, 3)

	for idx, rawItem := range results {
		item := rawItem.(map[string]any)
		assert.Equal(t, false, item["valid"], "dangerous cmd %d must be invalid", idx)
		assert.Equal(t, "failed", item["probe_status"], "dangerous cmd %d must fail probe sandbox", idx)
		diags := item["diagnostics"].([]any)
		foundUnsafe := false
		for _, d := range diags {
			if d.(map[string]any)["code"] == "unsafe_probe_option" {
				foundUnsafe = true
			}
		}
		assert.True(t, foundUnsafe, "dangerous cmd %d must report unsafe_probe_option", idx)
	}
}

func TestConcurrentCallsReuseSharedEngineL1Cache(t *testing.T) {
	t.Setenv("ONE_MORE_FFMPEG_HOME", t.TempDir())
	fake := testutil.NewFakeFFmpeg(t)
	applyFakeEnv(t, fake.CapabilityEnv())
	eng := engine.Default(buildinfo.New("v1.4.0-test", "abc1234", "2026-12-20T00:00:00Z"))
	session := connectTestSession(t, eng)

	// Warm both list and topic caches.
	warmList, err := session.CallTool(t.Context(), &sdkmcp.CallToolParams{
		Name: "ffmpeg_capabilities_list",
		Arguments: map[string]any{
			"ffmpeg": fake.FFmpegPath,
			"kind":   "encoders",
			"detail": "full",
		},
	})
	require.NoError(t, err)
	require.False(t, warmList.IsError)
	assert.Equal(t, false, decodeToolEnvelope(t, warmList)["data"].(map[string]any)["cache_hit"])

	warmTopic, err := session.CallTool(t.Context(), &sdkmcp.CallToolParams{
		Name: "ffmpeg_capabilities_topic",
		Arguments: map[string]any{
			"ffmpeg": fake.FFmpegPath,
			"topic":  "encoder=libx264",
			"detail": "full",
		},
	})
	require.NoError(t, err)
	require.False(t, warmTopic.IsError)

	// Concurrent reads across the same MCP session must all hit L1 cache with zero races.
	const workers = 8
	var wg sync.WaitGroup
	for range workers {
		wg.Go(func() {
			listRes, lerr := session.CallTool(t.Context(), &sdkmcp.CallToolParams{
				Name: "ffmpeg_capabilities_list",
				Arguments: map[string]any{
					"ffmpeg": fake.FFmpegPath,
					"kind":   "encoders",
					"detail": "full",
				},
			})
			assert.NoError(t, lerr)
			if lerr == nil {
				assert.False(t, listRes.IsError)
				env := decodeToolEnvelope(t, listRes)
				assert.Equal(t, true, env["data"].(map[string]any)["cache_hit"])
			}

			topicRes, terr := session.CallTool(t.Context(), &sdkmcp.CallToolParams{
				Name: "ffmpeg_capabilities_topic",
				Arguments: map[string]any{
					"ffmpeg": fake.FFmpegPath,
					"topic":  "encoder=libx264",
					"detail": "full",
				},
			})
			assert.NoError(t, terr)
			if terr == nil {
				assert.False(t, topicRes.IsError)
			}
		})
	}
	wg.Wait()
}

func TestRunIOHandlesEOFAndStdoutPurity(t *testing.T) {
	stub := enginetest.NewStub()
	srv, err := appmcp.NewServer(appmcp.Config{
		Engine:  stub,
		Version: stub.BuildInfo(),
	})
	require.NoError(t, err)

	inR, inW := io.Pipe()
	outR, outW := io.Pipe()
	done := make(chan error, 1)
	go func() {
		err := srv.RunIO(context.Background(), inR, nopWriteCloser{outW})
		_ = outW.Close()
		done <- err
	}()

	var rawTranscript bytes.Buffer
	reader := bufio.NewReader(io.TeeReader(outR, &rawTranscript))
	readResp := func() map[string]any {
		line, rerr := reader.ReadBytes('\n')
		require.NoError(t, rerr)
		trimmed := bytes.TrimSpace(line)
		var msg map[string]any
		require.NoError(t, json.Unmarshal(trimmed, &msg), "non-JSON line leaked to stdout: %s", string(trimmed))
		assert.Equal(t, "2.0", msg["jsonrpc"])
		return msg
	}

	writeFrame := func(frame string) {
		_, werr := io.WriteString(inW, frame+"\n")
		require.NoError(t, werr)
	}

	writeFrame(`{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2025-06-18","capabilities":{},"clientInfo":{"name":"raw-test","version":"1.0"}}}`)
	initResp := readResp()
	assert.EqualValues(t, 1, initResp["id"])
	assert.Contains(t, initResp, "result")

	writeFrame(`{"jsonrpc":"2.0","method":"notifications/initialized","params":{}}`)
	writeFrame(`{"jsonrpc":"2.0","id":2,"method":"tools/list","params":{}}`)
	listResp := readResp()
	assert.EqualValues(t, 2, listResp["id"])

	writeFrame(`{"jsonrpc":"2.0","id":3,"method":"tools/call","params":{"name":"ffmpeg_detect","arguments":{}}}`)
	callResp := readResp()
	assert.EqualValues(t, 3, callResp["id"])
	assert.Contains(t, callResp, "result")

	require.NoError(t, inW.Close())
	_, _ = io.Copy(io.Discard, reader)
	require.NoError(t, <-done, "RunIO must exit cleanly on stdin EOF")

	// Verify every non-empty line ever written to stdout is valid JSON-RPC 2.0.
	sc := bufio.NewScanner(&rawTranscript)
	sc.Buffer(make([]byte, 0, 64*1024), 4*1024*1024)
	lineCount := 0
	for sc.Scan() {
		line := bytes.TrimSpace(sc.Bytes())
		if len(line) == 0 {
			continue
		}
		var msg map[string]any
		require.NoError(t, json.Unmarshal(line, &msg))
		assert.Equal(t, "2.0", msg["jsonrpc"])
		lineCount++
	}
	require.NoError(t, sc.Err())
	assert.Equal(t, 3, lineCount)
}

type nopWriteCloser struct {
	io.Writer
}

func (nopWriteCloser) Close() error { return nil }
