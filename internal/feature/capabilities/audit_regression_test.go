package capabilities

import (
	"slices"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/core/model"
)

func TestParseListMultiVersionFFmpegOutputs(t *testing.T) {
	cases := []struct {
		name      string
		kind      string
		raw       string
		wantNames []string
	}{
		{
			name:      "ffmpeg_6_encoders",
			kind:      "encoders",
			raw:       "Encoders:\n V..... = Video\n A..... = Audio\n ------\n V....D libx264              libx264 H.264 / AVC / MPEG-4 AVC / MPEG-4 part 10 (codec h264)\n A....D aac                  AAC (Advanced Audio Coding)\n",
			wantNames: []string{"aac", "libx264"},
		},
		{
			name:      "ffmpeg_7_filters_with_timeline_slice_command",
			kind:      "filters",
			raw:       "Filters:\n  T.. = Timeline support\n  .S. = Slice threading\n  ..C = Command support\n --\n TSC scale            V->V       Scale the input video size and/or convert the image format.\n ... null             V->V       Pass the source unchanged to the output.\n ..C volume           A->A       Change input volume.\n",
			wantNames: []string{"null", "scale", "volume"},
		},
		{
			name:      "ffmpeg_8_formats_with_device_flag",
			kind:      "formats",
			raw:       "File formats:\n D. = Demuxing supported\n .E = Muxing supported\n --\n  E matroska        Matroska\n D  matroska,webm   Matroska / WebM\n DE mp4             MP4 (MPEG-4 Part 14)\n",
			wantNames: []string{"matroska", "matroska,webm", "mp4"},
		},
		{
			name:      "ffmpeg_8_pix_fmts_with_bit_depths",
			kind:      "pixel_formats",
			raw:       "Pixel formats:\nI.... = Supported Input  format for conversion\n.O... = Supported Output format for conversion\n..H.. = Hardware accelerated format\nFLAGS NAME            NB_COMPONENTS BITS_PER_PIXEL BIT_DEPTHS\n-----\nIO... yuv420p                3             12      8-8-8\nIO... p010le                 3             15      10-10-10\n..H.. vulkan                 0              0      0\n",
			wantNames: []string{"p010le", "vulkan", "yuv420p"},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			entries, unknown := parseList(tc.kind, tc.raw)
			require.Zero(t, unknown)
			got := make([]string, 0, len(entries))
			for _, e := range entries {
				got = append(got, e.Name)
			}
			slices.Sort(got)
			assert.Equal(t, tc.wantNames, got)
		})
	}
}

func TestFlagsFilterDuplicateAndUnknownTokens(t *testing.T) {
	list := model.CapabilityListData{
		Schema: model.CapabilityListSchema,
		Kind:   "filters",
		Entries: []model.CapabilityEntry{
			{Name: "scale", Flags: "Timeline support, Slice threading, Command support", Description: "(Video -> Video) Scale"},
			{Name: "volume", Flags: "Command support", Description: "(Audio -> Audio) Volume"},
		},
	}

	// Duplicate valid tokens still behave as idempotent AND.
	dup := FilterList(list, "", "Video,Video,Timeline")
	require.Len(t, dup.Entries, 1)
	assert.Equal(t, "scale", dup.Entries[0].Name)

	// Unknown token filters out non-matching entries without panicking.
	unknown := FilterList(list, "", "NonExistentFlagTrait")
	assert.Empty(t, unknown.Entries)
}

func TestAuditP1_FlagsFilterRejectsEmptyTokens(t *testing.T) {
	invalidExprs := []string{"Video,,Timeline", ",Video", "Video,", ",", "Video, ,Timeline", "   "}
	for _, expr := range invalidExprs {
		err := ValidateFlagsFilter("filters", expr)
		require.Error(t, err, "expected OMF-E7001 for malformed --flags %q", expr)
		assert.Contains(t, err.Error(), "OMF-E7001")
	}
	// Valid comma-separated expressions remain accepted.
	require.NoError(t, ValidateFlagsFilter("filters", "Video,Timeline"))
	require.NoError(t, ValidateFlagsFilter("filters", ""))
}

func TestAuditP1_FormatAliasSeparatesContainersMuxersDemuxersAndElementaryStreams(t *testing.T) {
	mpg, _, ok := lookupFormatAlias("mpg")
	require.True(t, ok)
	assert.Equal(t, formatAliasContainer, mpg.Category)
	assert.Equal(t, "medium", mpg.Confidence)
	assert.NotContains(t, mpg.matchTargets("formats"), "mpeg1video", ".mpg container alias must not conflate raw mpeg1video elementary stream")
	assert.NotContains(t, mpg.matchTargets("formats"), "mpeg2video", ".mpg container alias must not conflate raw mpeg2video elementary stream")

	m1v, _, ok := lookupFormatAlias("m1v")
	require.True(t, ok)
	assert.Equal(t, formatAliasElementaryStream, m1v.Category)
	assert.Contains(t, m1v.matchTargets("formats"), "mpeg1video")

	mkv, _, ok := lookupFormatAlias("mkv")
	require.True(t, ok)
	assert.Equal(t, formatAliasContainer, mkv.Category)
	assert.Equal(t, []string{"matroska"}, mkv.matchTargets("muxers"))
	assert.Equal(t, []string{"matroska,webm"}, mkv.matchTargets("demuxers"))
}
