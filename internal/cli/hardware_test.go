package cli_test

import (
	"bytes"
	"encoding/json"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/cli"
	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/core/buildinfo"
	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/core/model"
)

func TestHardwareCommandHumanAndJSON(t *testing.T) {
	var stdout, stderr bytes.Buffer
	code := cli.Run(t.Context(), cli.RunOptions{
		Args:    []string{"one-more-ffmpeg", "hardware", "--json"},
		Stdout:  &stdout,
		Stderr:  &stderr,
		Version: buildinfo.Info{Version: "1.3.0-pre1"},
	})
	require.Equal(t, 0, code, stderr.String())

	var env struct {
		Schema  string             `json:"schema"`
		OK      bool               `json:"ok"`
		Command string             `json:"command"`
		Data    model.HardwareData `json:"data"`
	}
	require.NoError(t, json.Unmarshal(stdout.Bytes(), &env))
	require.Equal(t, model.ResultSchema, env.Schema)
	require.True(t, env.OK)
	require.Equal(t, "hardware", env.Command)
	require.Equal(t, model.HardwareSchema, env.Data.Schema)
	require.False(t, env.Data.Experimental)
	require.Greater(t, env.Data.CPU.LogicalCores, 0)
	require.Greater(t, env.Data.Memory.TotalMB, uint64(0))

	// Human output mode with --no-runtime-probe.
	stdout.Reset()
	stderr.Reset()
	code = cli.Run(t.Context(), cli.RunOptions{
		Args:    []string{"one-more-ffmpeg", "hardware", "--no-runtime-probe"},
		Stdout:  &stdout,
		Stderr:  &stderr,
		Version: buildinfo.Info{Version: "1.3.0-pre1"},
	})
	require.Equal(t, 0, code, stderr.String())
	require.NotContains(t, stdout.String(), "[experimental]")
	require.Contains(t, stdout.String(), "hardware profile")
	require.Contains(t, stdout.String(), "cpu:")
	require.Contains(t, stdout.String(), "backends:")
}
