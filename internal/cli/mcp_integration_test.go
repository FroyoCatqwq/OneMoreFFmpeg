package cli_test

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"path/filepath"
	"testing"

	appcli "github.com/FroyoCatqwq/OneMoreFFmpeg/internal/cli"
	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/engine/enginetest"
	sdkmcp "github.com/modelcontextprotocol/go-sdk/mcp"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestCLIMCPHelpUsageAndFlagGuards(t *testing.T) {
	for _, args := range [][]string{
		{"mcp", "--help"},
		{"mcp", "serve", "--help"},
		{"mcp", "--usage"},
		{"mcp", "serve", "--usage"},
	} {
		opts, stdout, stderr := testOptions(args...)
		code := appcli.Run(t.Context(), opts)
		assert.Equal(t, 0, code, "args=%v stderr=%s", args, stderr.String())
		assert.Contains(t, stdout.String(), "mcp")
	}

	// Incompatible local/structured output flags must be refused with OMF-E7001.
	badCases := [][]string{
		{"--output-format", "json", "mcp", "serve"},
		{"--where", "ok == true", "mcp", "serve"},
		{"--output-file", filepath.Join(t.TempDir(), "out.json"), "mcp", "serve"},
		{"mcp", "serve", "extra-positional"},
	}
	for _, args := range badCases {
		opts, _, stderr := testOptions(args...)
		code := appcli.Run(t.Context(), opts)
		assert.NotEqual(t, 0, code, "expected failure for args=%v", args)
		if args[0] != "--output-format" {
			assert.Contains(t, stderr.String(), "OMF-E7001", "args=%v", args)
		}
	}

	// Shell completion for `mcp serve` must hide --where, --output-file, and --output-format.
	var compOut, compErr bytes.Buffer
	code := appcli.Run(t.Context(), appcli.RunOptions{
		Args:   []string{"one-more-ffmpeg", "mcp", "serve", "--", "--generate-shell-completion"},
		Stdout: &compOut,
		Stderr: &compErr,
	})
	assert.Equal(t, 0, code, compErr.String())
	assert.Contains(t, compOut.String(), "--request-timeout")
	assert.NotContains(t, compOut.String(), "--where")
	assert.NotContains(t, compOut.String(), "--output-file")
	assert.NotContains(t, compOut.String(), "--output-format")
}

func TestCLIMCPServeStdioRoundTrip(t *testing.T) {
	stub := enginetest.NewStub()

	c2sR, c2sW := io.Pipe()
	s2cR, s2cW := io.Pipe()
	var stderr bytes.Buffer

	runCtx, cancel := context.WithCancel(t.Context())
	defer cancel()

	exitCh := make(chan int, 1)
	go func() {
		exitCh <- appcli.Run(runCtx, appcli.RunOptions{
			Args:   []string{"one-more-ffmpeg", "mcp", "serve", "--request-timeout", "15s"},
			Stdin:  c2sR,
			Stdout: s2cW,
			Stderr: &stderr,
			Engine: stub,
		})
		_ = s2cW.Close()
	}()

	client := sdkmcp.NewClient(&sdkmcp.Implementation{
		Name:    "cli-mcp-test-client",
		Version: "1.0.0",
	}, nil)
	session, err := client.Connect(t.Context(), &sdkmcp.IOTransport{
		Reader: s2cR,
		Writer: c2sW,
	}, nil)
	require.NoError(t, err)

	tools, err := session.ListTools(t.Context(), nil)
	require.NoError(t, err)
	require.Len(t, tools.Tools, 12)

	res, err := session.CallTool(t.Context(), &sdkmcp.CallToolParams{
		Name:      "ffmpeg_detect",
		Arguments: map[string]any{},
	})
	require.NoError(t, err)
	require.False(t, res.IsError)
	require.NotEmpty(t, res.Content)

	tc, ok := res.Content[0].(*sdkmcp.TextContent)
	require.True(t, ok)
	var env map[string]any
	require.NoError(t, json.Unmarshal([]byte(tc.Text), &env))
	assert.Equal(t, "omf.detect/v2", env["schema"])
	assert.Equal(t, true, env["ok"])
	assert.Equal(t, "compact", env["detail"])

	verRes, err := session.CallTool(t.Context(), &sdkmcp.CallToolParams{
		Name:      "ffmpeg_version",
		Arguments: map[string]any{},
	})
	require.NoError(t, err)
	require.False(t, verRes.IsError)
	verTC, ok := verRes.Content[0].(*sdkmcp.TextContent)
	require.True(t, ok)
	var verEnv map[string]any
	require.NoError(t, json.Unmarshal([]byte(verTC.Text), &verEnv))
	assert.Equal(t, "omf.version/v2", verEnv["schema"])
	assert.Equal(t, true, verEnv["ok"])

	require.NoError(t, session.Close())
	exitCode := <-exitCh
	assert.Equal(t, 0, exitCode, "stderr=%s", stderr.String())
	assert.Empty(t, stderr.String(), "default mcp serve must keep stderr silent")
}
