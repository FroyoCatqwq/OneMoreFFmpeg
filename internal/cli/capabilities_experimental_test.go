package cli_test

import (
	"encoding/json"
	"testing"

	"github.com/stretchr/testify/require"

	appcli "github.com/FroyoCatqwq/OneMoreFFmpeg/internal/cli"
	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/core/contracts"
	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/core/model"
	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/testutil"
)

func setExperimentalCapabilityEnv(t *testing.T, fake *testutil.FakeFFmpeg) {
	t.Helper()
	setCapabilityEnv(t, fake)
	t.Setenv("OMF_FAKE_STDOUT_HELP_FILTER_YADIF", "Filter yadif\n  Deinterlace the input image.\nyadif AVOptions:\n  mode              <int>        ..FV..... set the interlacing mode\n")
	t.Setenv("OMF_FAKE_STDOUT_HELP_FILTER_CROP", "Filter crop\n  Crop the input video.\ncrop AVOptions:\n  out_w             <string>     ..FV..... set the width crop area expression\n  w                 <string>     ..FV..... set the width crop area expression\n  out_h             <string>     ..FV..... set the height crop area expression\n  h                 <string>     ..FV..... set the height crop area expression\n")
	t.Setenv("OMF_FAKE_STDOUT_HELP_FILTER_ROUND", "Unknown filter 'round'.\n")
	t.Setenv("OMF_FAKE_STDOUT_HELP_DECODER_WMV3", "Decoder wmv3 [Windows Media Video 9]:\n    General capabilities: dr1 delay\n")
	t.Setenv("OMF_FAKE_STDOUT_HELP_FULL", "Global options:\n-y  overwrite output files\nVideo options:\n-vf filter_graph  alias for -filter:v\n-b bitrate  video bitrate\nPer-file options:\n-c[:stream_specifier] codec  select encoder/decoder\nAVCodecContext AVOptions:\n  -bufsize <int> E..VA...... set ratecontrol buffer size\nlibx264 AVOptions:\n  -crf <float> E..V....... constant rate factor\n")
}

func TestCapabilitiesInspectCLIHumanAndJSON(t *testing.T) {
	fake := testutil.NewFakeFFmpeg(t)
	setExperimentalCapabilityEnv(t, fake)
	cacheDir := t.TempDir()

	// Unquoted -vf passthrough + --json
	opts, stdout, _ := testOptions("capabilities", "inspect", "-vf", "yadif,crop=640:480,round=down",
		"--dir", fake.Dir, "--cache-dir", cacheDir, "--json")
	require.Equal(t, 0, appcli.Run(t.Context(), opts))

	var env map[string]any
	require.NoError(t, json.Unmarshal(stdout.Bytes(), &env))
	require.Equal(t, "capabilities", env["command"])
	data := env["data"].(map[string]any)
	require.Equal(t, model.CapabilityInspectSchema, data["schema"])
	require.Equal(t, true, data["experimental"])
	require.Equal(t, false, data["found"])
	items := data["items"].([]any)
	firstItem := items[0].(map[string]any)
	require.NotContains(t, firstItem["flag_help"].(map[string]any), "raw")
	for _, f := range firstItem["filters"].([]any) {
		require.NotContains(t, f.(map[string]any)["help"].(map[string]any), "raw")
	}
	require.NoError(t, contracts.ValidateCommandData("capabilities", data))
	require.NoError(t, contracts.ValidateDataFields(data))

	// Human output via alias `expr`
	optsHuman, outHuman, _ := testOptions("capabilities", "expr", "-vf", "yadif,crop=640:480,round=down",
		"--dir", fake.Dir, "--cache-dir", cacheDir)
	require.Equal(t, 0, appcli.Run(t.Context(), optsHuman))
	require.Contains(t, outHuman.String(), "[experimental] inspect:")
	require.Contains(t, outHuman.String(), "yadif [found]")
	require.Contains(t, outHuman.String(), "crop [found]")
	require.Contains(t, outHuman.String(), "round [not found]")
	require.Contains(t, outHuman.String(), "hint:")

	// Empty expression returns E7001
	optsEmpty, outEmpty, _ := testOptions("capabilities", "inspect", "--dir", fake.Dir, "--json")
	require.Equal(t, 2, appcli.Run(t.Context(), optsEmpty))
	require.Contains(t, outEmpty.String(), "OMF-E7001")
}

func TestCapabilitiesBatchCLIHumanJSONAndCompletion(t *testing.T) {
	fake := testutil.NewFakeFFmpeg(t)
	setExperimentalCapabilityEnv(t, fake)
	cacheDir := t.TempDir()

	// Shorthand multi-list + multi-topic + common-args + flag-based --inspect
	opts, stdout, _ := testOptions(
		"capabilities", "batch",
		"encoders,decoders",
		"encoder=libx264,decoder=wmv3",
		"-crf",
		"--inspect", "-vf yadif,crop=640:480",
		"--dir", fake.Dir, "--cache-dir", cacheDir, "--json",
	)
	require.Equal(t, 0, appcli.Run(t.Context(), opts))

	var env map[string]any
	require.NoError(t, json.Unmarshal(stdout.Bytes(), &env))
	require.Equal(t, "capabilities", env["command"])
	data := env["data"].(map[string]any)
	require.Equal(t, model.CapabilityBatchSchema, data["schema"])
	require.Equal(t, true, data["experimental"])
	require.Equal(t, float64(6), data["total"])
	require.Equal(t, float64(6), data["succeeded"])
	require.Equal(t, float64(0), data["failed"])
	// Verify FFmpeg raw output is stripped from every nested help/list payload unless --raw is set.
	for _, rawItem := range data["items"].([]any) {
		item := rawItem.(map[string]any)
		if helpObj, ok := item["help"].(map[string]any); ok {
			require.NotContains(t, helpObj, "raw")
		}
		if inspObj, ok := item["inspect"].(map[string]any); ok {
			for _, sub := range inspObj["items"].([]any) {
				for _, f := range sub.(map[string]any)["filters"].([]any) {
					require.NotContains(t, f.(map[string]any)["help"].(map[string]any), "raw")
				}
			}
		}
	}
	require.NoError(t, contracts.ValidateCommandData("capabilities", data))
	require.NoError(t, contracts.ValidateDataFields(data))

	// Human output
	optsHuman, outHuman, _ := testOptions(
		"capabilities", "batch",
		"--list", "encoders,decoders",
		"--topic", "encoder=libx264,decoder=wmv3",
		"--dir", fake.Dir, "--cache-dir", cacheDir,
	)
	require.Equal(t, 0, appcli.Run(t.Context(), optsHuman))
	require.Contains(t, outHuman.String(), "[experimental] batch: 4 queries")
	require.Contains(t, outHuman.String(), "=== [1/4] list:encoders")
	require.Contains(t, outHuman.String(), "=== [4/4] topic:decoder=wmv3")

	// Dynamic shell completion for inspect and batch
	compInspect, compInspectOut, _ := testOptions("capabilities", "inspect", "--generate-shell-completion")
	require.Equal(t, 0, appcli.Run(t.Context(), compInspect))
	require.Contains(t, compInspectOut.String(), "-vf")

	compBatch, compBatchOut, _ := testOptions("capabilities", "batch", "--generate-shell-completion")
	require.Equal(t, 0, appcli.Run(t.Context(), compBatch))
	require.Contains(t, compBatchOut.String(), "encoders,decoders")
	require.Contains(t, compBatchOut.String(), "inspect:")
}
