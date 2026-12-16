package capabilities_test

import (
	"context"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/core/contracts"
	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/core/model"
	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/feature/capabilities"
	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/testutil"
)

func TestCheckArgsConcurrentMultiCommand(t *testing.T) {
	fake := testutil.NewFakeFFmpeg(t)
	inst := model.Installation{
		ID:     "inst-checkargs",
		FFmpeg: fake.FFmpegPath,
		Status: "usable",
	}

	collector := capabilities.New()
	collector.Runner.Env = append(inspectBatchFakeEnv(fake),
		"OMF_FAKE_STDOUT_ENCODERS=Encoders:\n V..... = Video\n A..... = Audio\n ------\n V....D libx264 H.264 encoder\n V....D h264_nvenc NVIDIA NVENC H.264 encoder\n A....D aac AAC encoder\n",
	)
	opts := capabilities.Options{
		Installation: inst,
		NoCache:      true,
	}

	cmds := []string{
		`ffmpeg -i in.mp4 -c:v libx264 -c:a aac out.mp4`,
		`-vf yadif,crop=640:480,round=down`,
		`ffmpeg -i in.mp4 -hwaccel cuda -c:v libx264 out.mp4`,
		`ffmpeg -i in.mp4 -c:v libx26444 -f mp4 out.mp4`,
		`ffmpeg -i "I:\音乐库\01. Hacking to the Gate.flac" -c:a aac out.m4a`,
		`ffmpeg -i in.mp4 -c:v h264_nvenc -crf 23 out.mp4`,
	}

	data, err := collector.CheckArgs(context.Background(), opts, cmds, capabilities.CheckArgsOptions{
		StaticOnly:  true,
		Concurrency: 3,
	})
	require.NoError(t, err)
	require.Equal(t, model.CapabilityCheckArgsSchema, data.Schema)
	require.NoError(t, contracts.ValidateResult("capabilities", data))
	require.Equal(t, 6, data.Total)
	require.Equal(t, 3, data.Valid)

	// [5] warning for -crf on h264_nvenc
	require.True(t, data.Results[5].Valid)
	require.NotEmpty(t, data.Results[5].Diagnostics)
	require.Equal(t, "warning", data.Results[5].Diagnostics[0].Severity)
	require.Equal(t, "invalid_encoder_option", data.Results[5].Diagnostics[0].Code)
	require.Contains(t, data.Results[5].Diagnostics[0].Suggestion, "-cq")

	// [0] valid full command
	require.True(t, data.Results[0].Valid)
	require.Equal(t, "full", data.Results[0].Mode)
	require.Equal(t, "skipped", data.Results[0].ProbeStatus)

	// [1] invalid filtergraph (round=down separated with ',')
	require.False(t, data.Results[1].Valid)
	require.Equal(t, "partial", data.Results[1].Mode)
	require.Contains(t, data.Results[1].SuggestedCommand, "fps=15:round=down")

	// [2] misplaced -hwaccel after -i
	require.False(t, data.Results[2].Valid)
	require.NotEmpty(t, data.Results[2].Diagnostics)
	require.Equal(t, "flag_placement", data.Results[2].Diagnostics[0].Code)
	require.Contains(t, data.Results[2].SuggestedCommand, "-hwaccel cuda -i in.mp4")

	// [3] typo encoder libx26444 -> suggests libx264
	require.False(t, data.Results[3].Valid)
	require.Equal(t, "unknown_encoder", data.Results[3].Diagnostics[0].Code)
	require.Contains(t, data.Results[3].Diagnostics[0].Candidates, "libx264")
	require.Contains(t, data.Results[3].SuggestedCommand, "libx264")

	// [4] Windows path with backslashes preserved cleanly
	require.True(t, data.Results[4].Valid)
}

func TestCheckArgsLiveProbeDefault(t *testing.T) {
	fake := testutil.NewFakeFFmpeg(t)
	inst := model.Installation{
		ID:     "inst-checkargs-live",
		FFmpeg: fake.FFmpegPath,
		Status: "usable",
	}

	collector := capabilities.New()
	collector.Runner.Env = append(inspectBatchFakeEnv(fake),
		"OMF_FAKE_STDOUT_ENCODERS=Encoders:\n V..... = Video\n A..... = Audio\n ------\n V....D libx264 H.264 encoder\n A....D aac AAC encoder\n",
	)
	data, err := collector.CheckArgs(context.Background(), capabilities.Options{
		Installation: inst,
		NoCache:      true,
	}, []string{
		`ffmpeg -i in.mp4 -c:v libx264 -c:a aac out.mp4`,
	}, capabilities.CheckArgsOptions{
		StaticOnly: false,
	})
	require.NoError(t, err)
	require.NoError(t, contracts.ValidateResult("capabilities", data))
	require.Equal(t, 1, data.Total)
	require.True(t, data.Results[0].Valid)
	require.Equal(t, "passed", data.Results[0].ProbeStatus)
	require.NotEmpty(t, data.Results[0].ProbeCommand)
}
