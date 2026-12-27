package rpcclient

import (
	"bufio"
	"bytes"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestBuildServerCapabilitiesHandlesNilPing(t *testing.T) {
	caps := buildServerCapabilities(nil, MethodCatalog())
	require.NotNil(t, caps)
	require.True(t, caps.HasMethod("Ping"))
	require.False(t, caps.HasFeature("http3"))
}

func TestReadBoundedNDJSONLineHandlesMultiChunkAndRejectsOversized(t *testing.T) {
	// 1. Multi-chunk line exceeding bufio buffer (4 KiB) but within maxBytes succeeds.
	payload := `{"ok":true,"data":"` + strings.Repeat("x", 10*1024) + `"}` + "\n"
	br := bufio.NewReaderSize(strings.NewReader(payload), 1024)
	line, err := readBoundedNDJSONLine(br, 32*1024)
	require.NoError(t, err)
	require.Equal(t, []byte(payload), line)

	// 2. Oversized line without newline is rejected immediately without unbounded allocation.
	huge := bytes.Repeat([]byte("a"), 64*1024)
	brHuge := bufio.NewReaderSize(bytes.NewReader(huge), 1024)
	_, err = readBoundedNDJSONLine(brHuge, 8*1024)
	require.Error(t, err)
	require.Contains(t, err.Error(), "exceeds maximum size")
}
