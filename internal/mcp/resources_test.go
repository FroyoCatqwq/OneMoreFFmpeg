package mcp_test

import (
	"encoding/json"
	"testing"

	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/engine/enginetest"
	sdkmcp "github.com/modelcontextprotocol/go-sdk/mcp"
	"github.com/stretchr/testify/require"
)

func TestReadOnlyMCPResources(t *testing.T) {
	stub := enginetest.NewStub()
	session := connectTestSession(t, stub)

	listRes, err := session.ListResources(t.Context(), nil)
	require.NoError(t, err)
	require.Len(t, listRes.Resources, 3)

	uris := map[string]bool{}
	for _, r := range listRes.Resources {
		uris[r.URI] = true
		require.Equal(t, "application/json", r.MIMEType)
	}
	require.True(t, uris["omf://server/info"])
	require.True(t, uris["omf://hardware/profile"])
	require.True(t, uris["omf://doctor/status"])

	infoRes, err := session.ReadResource(t.Context(), &sdkmcp.ReadResourceParams{URI: "omf://server/info"})
	require.NoError(t, err)
	require.Len(t, infoRes.Contents, 1)
	var infoDoc map[string]any
	require.NoError(t, json.Unmarshal([]byte(infoRes.Contents[0].Text), &infoDoc))
	require.Equal(t, true, infoDoc["read_only"])
	require.Equal(t, float64(14), infoDoc["tool_count"])
	require.Equal(t, float64(3), infoDoc["resource_count"])
	require.Equal(t, []any{
		"X-OMF-Default-FFmpeg",
		"X-OMF-Default-Dir",
		"X-OMF-Default-Installation-Id",
	}, infoDoc["header_target_headers"])
	require.NotEmpty(t, infoDoc["simd_baseline"])

	hwRes, err := session.ReadResource(t.Context(), &sdkmcp.ReadResourceParams{URI: "omf://hardware/profile"})
	require.NoError(t, err)
	require.Len(t, hwRes.Contents, 1)
	var hwDoc map[string]any
	require.NoError(t, json.Unmarshal([]byte(hwRes.Contents[0].Text), &hwDoc))
	require.Equal(t, true, hwDoc["ok"])
	require.Equal(t, "omf.hardware/v2", hwDoc["schema"])

	docRes, err := session.ReadResource(t.Context(), &sdkmcp.ReadResourceParams{URI: "omf://doctor/status"})
	require.NoError(t, err)
	require.Len(t, docRes.Contents, 1)
	var drDoc map[string]any
	require.NoError(t, json.Unmarshal([]byte(docRes.Contents[0].Text), &drDoc))
	require.Equal(t, true, drDoc["ok"])
	require.Equal(t, "omf.doctor/v2", drDoc["schema"])
}
