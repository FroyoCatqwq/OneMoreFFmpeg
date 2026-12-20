package preflight

import (
	"bytes"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/core/model"
)

func TestAVS2TenBitDecoderClassification(t *testing.T) {
	davs2Stderr := `[davs2 info]: Manager 19e78bd4aa0: Sequence Resolution: 3840x2160.
[davs2 error]: Dec[ 0] 19e78bd5620: Un-supported bit-depth 10 in this version.`

	reason, hint := ClassifyFailure("decoder", "libdavs2", "cpu", davs2Stderr, nil, nil)
	require.Equal(t, ReasonDecoderBitdepthUnsupported, reason)
	require.Contains(t, hint, "10-bit")
}

func TestPreflightStatusAndTagFiltering(t *testing.T) {
	sf, err := NormalizeStatusFilters([]string{"verified", "failed", "unavailable", "skipped"})
	require.NoError(t, err)
	require.Equal(t, []string{
		FilterStatusVerified,
		FilterStatusDeclaredButFailed,
		FilterStatusNotDeclared,
		FilterStatusSkipped,
	}, sf)

	tf, err := NormalizeTagFilters([]string{"[hwaccel]", "video", "audio", "sub"})
	require.NoError(t, err)
	require.Equal(t, []string{"hwaccel", "video", "audio", "subtitle"}, tf)

	_, err = NormalizeStatusFilters([]string{"bogus"})
	require.Error(t, err)
	_, err = NormalizeTagFilters([]string{"bogus"})
	require.Error(t, err)

	base := model.PreflightData{
		Schema:         model.PreflightSchema,
		InstallationID: "inst-test",
		Fingerprint:    strings.Repeat("a", 64),
		Scope:          "hardware",
		CollectedAt:    "2026-12-16T00:00:00Z",
		Checks: []model.PreflightCheck{
			{Kind: "hwaccel", Name: "cuda", Declared: true, Status: model.PreflightStatusSupported, Verified: true},
			{Kind: "hwaccel", Name: "qsv", Declared: true, Status: model.PreflightStatusDeclaredButFailed},
			{Kind: "encoder", Name: "h264_nvenc", MediaType: "video", Declared: true, Status: model.PreflightStatusSupported, Verified: true},
			{Kind: "encoder", Name: "aac_mf", MediaType: "audio", Declared: true, Status: model.PreflightStatusSupported, Verified: false},
			{Kind: "encoder", Name: "missing_enc", MediaType: "video", Declared: false, Status: model.PreflightStatusNotDeclared},
			{Kind: "encoder", Name: "dsd_enc", MediaType: "audio", Declared: true, Status: model.PreflightStatusSkipped},
		},
	}
	base.Summary = buildPreflightSummary(base.Checks, base.FormatProbes)
	require.Equal(t, 6, base.Summary.Total)
	require.Equal(t, 3, base.Summary.Supported)
	require.Equal(t, 2, base.Summary.Verified)

	onlyVerified := ApplyOutputFilters(base, []string{FilterStatusVerified}, nil)
	require.Equal(t, 2, onlyVerified.Summary.Total)
	require.Equal(t, 2, onlyVerified.Summary.Verified)
	require.Equal(t, 6, onlyVerified.UnfilteredTotal)
	require.Len(t, onlyVerified.Checks, 2)

	hwOnly := ApplyOutputFilters(base, []string{FilterStatusSupported}, []string{"hwaccel"})
	require.Equal(t, 1, hwOnly.Summary.Total)
	require.Equal(t, "cuda", hwOnly.Checks[0].Name)
}

func TestProgressTrackerEmitsNoticeAfterDelaySynctest(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		var buf bytes.Buffer
		tracker := newProbeProgressTracker(&buf, "checks", 2, time.Now)
		tracker.Start("h264_nvenc")
		time.Sleep(defaultProgressInitialDelay + 100*time.Millisecond)
		synctest.Wait()
		tracker.Done("h264_nvenc")
		tracker.Close()

		out := buf.String()
		require.Contains(t, out, "still probing, please wait")
		require.Contains(t, out, "finished checks (1/2")
	})
}
