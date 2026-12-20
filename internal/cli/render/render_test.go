package render_test

import (
	"bytes"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/cli/render"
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
