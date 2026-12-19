package main

import (
	"bytes"
	"encoding/json"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestRunVersionJSON(t *testing.T) {
	var stdout, stderr bytes.Buffer
	code := run([]string{"one-more-ffmpeg", "version", "--output-format", "json", "--detail", "full"}, &stdout, &stderr)
	require.Equal(t, 0, code)
	require.Empty(t, stderr.String())

	var payload map[string]any
	require.NoError(t, json.Unmarshal(stdout.Bytes(), &payload))
	require.Equal(t, true, payload["ok"])
	require.Equal(t, "version", payload["command"])
}

func TestRunUnknownCommandReturnsExit2(t *testing.T) {
	var stdout, stderr bytes.Buffer
	code := run([]string{"one-more-ffmpeg", "no-such-command", "--output-format", "json", "--detail", "full"}, &stdout, &stderr)
	require.Equal(t, 2, code)

	var payload map[string]any
	require.NoError(t, json.Unmarshal(stdout.Bytes(), &payload))
	require.Equal(t, false, payload["ok"])
}
