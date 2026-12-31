package render_test

import (
	"bytes"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/cli/render"
	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/core/contractv2"
	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/core/model"
)

func TestWriteHumanLimitCursorDetailAndRejectWhere(t *testing.T) {
	t.Parallel()

	sample := model.CapabilityListData{
		Schema:         model.CapabilityListSchema,
		InstallationID: "inst-test",
		Kind:           "encoders",
		CacheHit:       true,
		TotalEntries:   4,
		Entries: []model.CapabilityEntry{
			{Name: "a64multi", Flags: "Video, Supports direct rendering method 1", Description: "C64 video", Raw: " V....D a64multi C64 video"},
			{Name: "aac", Flags: "Audio, Supports direct rendering method 1", Description: "AAC audio", Raw: " A....D aac AAC audio"},
			{Name: "ac3", Flags: "Audio, Supports direct rendering method 1", Description: "AC-3 audio", Raw: " A....D ac3 AC-3 audio"},
			{Name: "libopus", Flags: "Audio, Frame-level multithreading", Description: "Opus audio", Raw: " AF...D libopus Opus audio"},
		},
	}

	var rejectBuf bytes.Buffer
	err := render.WriteHuman(&rejectBuf, "capabilities", sample, "fallback", render.HumanOptions{
		Detail: "full", DetailSet: true, Where: "media_type == 'audio'", Limit: 2,
	})
	require.Error(t, err)
	require.Contains(t, err.Error(), "OMF-E1001")
	require.Contains(t, err.Error(), "--output-format")

	var buf bytes.Buffer
	require.NoError(t, render.WriteHuman(&buf, "capabilities", sample, "fallback", render.HumanOptions{
		Detail: "full", DetailSet: true, Limit: 2,
	}))
	out := buf.String()
	require.Contains(t, out, "a64multi")
	require.Contains(t, out, "aac")
	require.NotContains(t, out, "ac3")
	require.NotContains(t, out, "libopus")
	require.Contains(t, out, "cursor: 2")

	var compactBuf bytes.Buffer
	require.NoError(t, render.WriteHuman(&compactBuf, "capabilities", sample, "fallback", render.HumanOptions{
		Detail: "compact", DetailSet: true, Limit: 2, Cursor: "2",
	}))
	compactOut := compactBuf.String()
	require.Contains(t, compactOut, "ac3")
	require.Contains(t, compactOut, "libopus")
	require.NotContains(t, compactOut, "a64multi")
}

func TestWriteHumanPreflightFormatProbesAndUsageResolution(t *testing.T) {
	t.Parallel()

	sample := model.PreflightData{
		Schema:         model.PreflightSchema,
		InstallationID: "inst-test",
		Scope:          "format",
		Summary:        model.PreflightSummary{Total: 2, Supported: 1, Verified: 1, DeclaredButFailed: 1},
		Checks:         []model.PreflightCheck{},
		FormatProbes: []model.PreflightFormatProbe{
			{Format: "avi", Encoders: []string{"h263p", "libmp3lame"}, MediaTypes: []string{"video", "audio"}, CodecKey: "h263p+libmp3lame", Declared: true, Verified: true, Status: model.PreflightStatusSupported},
			{Format: "mp4", Encoders: []string{"h263p"}, MediaTypes: []string{"video"}, CodecKey: "h263p", Declared: true, Verified: false, Status: model.PreflightStatusDeclaredButFailed, FailureReason: "muxer_rejected"},
		},
	}

	var humanBuf bytes.Buffer
	require.NoError(t, render.WriteHuman(&humanBuf, "preflight", sample, "fallback", render.HumanOptions{
		Detail: "compact", DetailSet: true, Limit: 1,
	}))
	require.Contains(t, humanBuf.String(), "format/avi [h263p+libmp3lame]")
	require.Contains(t, humanBuf.String(), "1/2 format probes")

	require.True(t, render.IsKnownSubcommand("capabilities", "check-args"))
	require.True(t, render.IsKnownSubcommand("client", "call"))
	require.False(t, render.IsKnownSubcommand("client", "nonexistent"))

	canonical, sec, ok := render.ResolveUsageCommand("one-install")
	require.True(t, ok)
	require.Equal(t, "one-key-install-ffmpeg", canonical)
	require.NotEmpty(t, strings.TrimSpace(sec))

	fullText, ok := render.FormatDetailedUsagePath(nil)
	require.True(t, ok)
	require.Contains(t, fullText, "OneMoreFFmpeg - detailed usage")

	subText, ok := render.FormatDetailedUsagePath([]string{"capabilities", "check-args"})
	require.True(t, ok)
	require.Contains(t, subText, "capabilities check-args")
}

func TestWriteHumanCapabilityFilteredPaginationCount(t *testing.T) {
	t.Parallel()

	sample := model.CapabilityListData{
		Schema:          model.CapabilityListSchema,
		InstallationID:  "inst-test",
		Kind:            "encoders",
		TotalEntries:    3,
		UnfilteredTotal: 5,
		FlagsFilter:     "A",
		Entries: []model.CapabilityEntry{
			{Name: "aac", Flags: "A....D", Description: "AAC audio"},
			{Name: "ac3", Flags: "A....D", Description: "AC-3 audio"},
			{Name: "libopus", Flags: "AF...D", Description: "Opus audio"},
		},
	}

	var buf bytes.Buffer
	require.NoError(t, render.WriteHuman(&buf, "capabilities", sample, "fallback", render.HumanOptions{
		Detail: "standard", DetailSet: true, Limit: 2,
	}))
	out := buf.String()
	require.Contains(t, out, "encoders: showing 2 of 3/5 entries")
	require.Contains(t, out, "cursor: 2")

	fullHuman := render.CapabilitiesList(sample, false)
	require.Contains(t, fullHuman, "encoders: 3/5 entries")
}

func TestWriteHumanCheckArgsFilteredPaginationAndInputMode(t *testing.T) {
	t.Parallel()

	sample := model.CapabilityCheckArgsData{
		Schema:         model.CapabilityCheckArgsSchema,
		InstallationID: "inst-test",
		Total:          3,
		Valid:          2,
		Invalid:        1,
		Results: []model.CheckArgsCommandResult{
			{Index: 0, Command: "ffmpeg -i a.mp4 out.mp4", Mode: "full", Valid: true, StaticValid: true, ProbeStatus: "passed", ProbeInputMode: "real_input", DecodeStatus: "passed"},
			{Index: 1, Command: "ffmpeg -i b.mp4 -c:v bogus out.mp4", Mode: "full", Valid: false, StaticValid: false, ProbeStatus: "skipped", ProbeInputMode: "none"},
			{Index: 2, Command: "-vf scale=160:120", Mode: "partial", Valid: true, StaticValid: true, ProbeStatus: "passed", ProbeInputMode: "synthetic"},
		},
	}

	// Compact unfiltered view renders input=<probe_input_mode> and decode=<status>.
	var compactBuf bytes.Buffer
	require.NoError(t, render.WriteHuman(&compactBuf, "capabilities", sample, "fallback", render.HumanOptions{
		Detail: "compact", DetailSet: true,
	}))
	compactOut := compactBuf.String()
	require.Contains(t, compactOut, "check-args: 3/3 results (valid=2, invalid=1)")
	require.Contains(t, compactOut, "input=real_input decode=passed")
	require.Contains(t, compactOut, "input=synthetic")

	// Unfiltered paginated WriteHuman exercises filter == nil path.
	var unfiltPage bytes.Buffer
	require.NoError(t, render.WriteHuman(&unfiltPage, "capabilities", sample, "fallback", render.HumanOptions{
		Detail: "standard", DetailSet: true, Limit: 2,
	}))
	unfiltOut := unfiltPage.String()
	require.Contains(t, unfiltOut, "check-args: 2/3 results (valid=2, invalid=1)")
	require.Contains(t, unfiltOut, "cursor: 2")

	// Filtered + paginated RenderHuman recomputes valid/invalid on full matched set and emits cursor.
	flt, err := contractv2.CompileFilter("valid == true")
	require.NoError(t, err)

	p1Out, err := render.RenderHuman("capabilities", sample, "fallback", contractv2.DetailStandard, flt, 1, "", true)
	require.NoError(t, err)
	require.Contains(t, p1Out, "check-args: 1/2 results (valid=2, invalid=0)")
	require.Contains(t, p1Out, "input=real_input decode=passed mode=full")
	require.Contains(t, p1Out, "cursor: 1")

	p2Out, err := render.RenderHuman("capabilities", sample, "fallback", contractv2.DetailStandard, flt, 1, "1", true)
	require.NoError(t, err)
	require.Contains(t, p2Out, "check-args: 1/2 results (valid=2, invalid=0)")
	require.Contains(t, p2Out, "input=synthetic mode=partial")
	require.NotContains(t, p2Out, "cursor:")

	allFiltered, err := render.RenderHuman("capabilities", sample, "fallback", contractv2.DetailStandard, flt, 0, "", true)
	require.NoError(t, err)
	require.Contains(t, allFiltered, "check-args: 2/2 results (valid=2, invalid=0)")
}
