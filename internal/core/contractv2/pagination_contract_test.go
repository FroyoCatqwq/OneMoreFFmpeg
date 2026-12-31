package contractv2_test

import (
	"encoding/json/v2"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/core/contractv2"
	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/core/model"
	appcaps "github.com/FroyoCatqwq/OneMoreFFmpeg/internal/feature/capabilities"
)

func sampleCapabilityList() model.CapabilityListData {
	return model.CapabilityListData{
		Schema:         model.CapabilityListSchema,
		InstallationID: "inst-test",
		Fingerprint:    "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa",
		Kind:           "encoders",
		TotalEntries:   5,
		Entries: []model.CapabilityEntry{
			{Name: "libx264", Flags: "Video, Supports direct rendering method 1", Description: "H.264 CPU"},
			{Name: "h264_nvenc", Flags: "Video, Supports direct rendering method 1", Description: "H.264 NVENC"},
			{Name: "hevc_nvenc", Flags: "Video, Supports direct rendering method 1", Description: "HEVC NVENC"},
			{Name: "libx265", Flags: "Video, Supports direct rendering method 1", Description: "HEVC CPU"},
			{Name: "aac", Flags: "Audio, Supports direct rendering method 1", Description: "AAC audio"},
		},
	}
}

func TestCapabilityListPaginationConservationAndZeroTotal(t *testing.T) {
	t.Parallel()

	// 1. --flags filter narrows 5 -> 4 video encoders; paginate with limit=2 and assert sum == total <= total_unfiltered.
	videoOnly := appcaps.FilterList(sampleCapabilityList(), "", "V")
	require.Equal(t, 4, videoOnly.TotalEntries)
	require.Equal(t, 5, videoOnly.UnfilteredTotal)

	var collected []string
	cursor := ""
	for {
		env, err := contractv2.RenderSingleEnvelope(contractv2.RenderOptions{
			Command:   "capabilities encoders",
			Data:      videoOnly,
			Format:    contractv2.FormatJSON,
			Detail:    "standard",
			DetailSet: true,
			Limit:     2,
			Cursor:    cursor,
		})
		require.NoError(t, err)
		lv, ok := env.Data.(contractv2.CapabilityListView)
		require.True(t, ok)
		require.Equal(t, 4, lv.Total)
		require.Equal(t, 5, lv.TotalUnfiltered)
		require.Equal(t, len(lv.Items), lv.Count)
		require.Equal(t, env.Cursor, lv.NextCursor)
		for _, item := range lv.Items {
			collected = append(collected, item.Name)
		}
		if env.Cursor == "" {
			break
		}
		cursor = env.Cursor
	}
	require.Equal(t, []string{"libx264", "h264_nvenc", "hevc_nvenc", "libx265"}, collected)

	// 2. Combined --flags + --where + --limit/--cursor conservation.
	var hwCollected []string
	cursor = ""
	for {
		env, err := contractv2.RenderSingleEnvelope(contractv2.RenderOptions{
			Command:   "capabilities encoders",
			Data:      videoOnly,
			Format:    contractv2.FormatJSON,
			Detail:    "standard",
			DetailSet: true,
			Where:     "hardware == 'hardware'",
			Limit:     1,
			Cursor:    cursor,
		})
		require.NoError(t, err)
		lv, ok := env.Data.(contractv2.CapabilityListView)
		require.True(t, ok)
		require.Equal(t, 2, lv.Total)
		require.Equal(t, 5, lv.TotalUnfiltered)
		require.Equal(t, 1, lv.Count)
		require.Equal(t, env.Cursor, lv.NextCursor)
		hwCollected = append(hwCollected, lv.Items[0].Name)
		if env.Cursor == "" {
			break
		}
		cursor = env.Cursor
	}
	require.Equal(t, []string{"h264_nvenc", "hevc_nvenc"}, hwCollected)

	// 3. Zero-match query MUST explicitly serialize "total": 0 (not omitted) alongside total_unfiltered.
	zeroMatch := appcaps.FilterList(sampleCapabilityList(), "no-such-codec", "")
	envZero, err := contractv2.RenderSingleEnvelope(contractv2.RenderOptions{
		Command:   "capabilities encoders",
		Data:      zeroMatch,
		Format:    contractv2.FormatJSON,
		Detail:    "standard",
		DetailSet: true,
	})
	require.NoError(t, err)
	rawBytes, err := json.Marshal(envZero)
	require.NoError(t, err)
	var wire map[string]any
	require.NoError(t, json.Unmarshal(rawBytes, &wire))
	dataObj, ok := wire["data"].(map[string]any)
	require.True(t, ok)
	totalVal, hasTotal := dataObj["total"]
	require.True(t, hasTotal, "total must be explicitly serialized even when 0")
	require.Equal(t, float64(0), totalVal)
	require.Equal(t, float64(5), dataObj["total_unfiltered"])

	// 4. --where zero-match also serializes "total": 0.
	envWhereZero, err := contractv2.RenderSingleEnvelope(contractv2.RenderOptions{
		Command:   "capabilities encoders",
		Data:      sampleCapabilityList(),
		Format:    contractv2.FormatJSON,
		Detail:    "standard",
		DetailSet: true,
		Where:     "name == 'does_not_exist'",
	})
	require.NoError(t, err)
	lvZero, ok := envWhereZero.Data.(contractv2.CapabilityListView)
	require.True(t, ok)
	require.Equal(t, 0, lvZero.Total)
	require.Equal(t, 5, lvZero.TotalUnfiltered)
}

func TestCapabilityCheckArgsFilteredPaginationInvariant(t *testing.T) {
	t.Parallel()

	src := model.CapabilityCheckArgsData{
		Schema:         model.CapabilityCheckArgsSchema,
		InstallationID: "inst-test",
		Total:          4,
		Valid:          2,
		Invalid:        2,
		Results: []model.CheckArgsCommandResult{
			{Index: 0, Command: "cmd0", Mode: "full", Valid: true, StaticValid: true, ProbeStatus: "passed"},
			{Index: 1, Command: "cmd1", Mode: "full", Valid: false, StaticValid: true, ProbeStatus: "failed"},
			{Index: 2, Command: "cmd2", Mode: "full", Valid: true, StaticValid: true, ProbeStatus: "passed"},
			{Index: 3, Command: "cmd3", Mode: "partial", Valid: false, StaticValid: false, ProbeStatus: "skipped"},
		},
	}

	// Filtered across multiple pages: 3 results match probe_status != 'skipped' (2 valid, 1 invalid).
	var seen []int
	cursor := ""
	for {
		env, err := contractv2.RenderSingleEnvelope(contractv2.RenderOptions{
			Command:   "capabilities check-args",
			Data:      src,
			Format:    contractv2.FormatJSON,
			Detail:    "standard",
			DetailSet: true,
			Where:     "probe_status != 'skipped'",
			Limit:     1,
			Cursor:    cursor,
		})
		require.NoError(t, err)
		view, ok := env.Data.(contractv2.CapabilityCheckArgsView)
		require.True(t, ok)
		require.Equal(t, 3, view.Total)
		require.Equal(t, 2, view.Valid)
		require.Equal(t, 1, view.Invalid)
		require.Equal(t, view.Total, view.Valid+view.Invalid)
		require.Len(t, view.Results, 1)
		require.Equal(t, env.Cursor, view.NextCursor)
		seen = append(seen, view.Results[0].Index)
		if env.Cursor == "" {
			break
		}
		cursor = env.Cursor
	}
	require.Equal(t, []int{0, 1, 2}, seen)

	// Paginated without --where preserves full totals and populates NextCursor.
	envPaged, err := contractv2.RenderSingleEnvelope(contractv2.RenderOptions{
		Command:   "capabilities check-args",
		Data:      src,
		Format:    contractv2.FormatJSON,
		Detail:    "compact",
		DetailSet: true,
		Limit:     2,
	})
	require.NoError(t, err)
	pagedView, ok := envPaged.Data.(contractv2.CapabilityCheckArgsView)
	require.True(t, ok)
	require.Equal(t, 4, pagedView.Total)
	require.Equal(t, 2, pagedView.Valid)
	require.Equal(t, 2, pagedView.Invalid)
	require.Equal(t, "2", pagedView.NextCursor)
	require.Equal(t, "2", envPaged.Cursor)
	require.Len(t, pagedView.Results, 2)
}
