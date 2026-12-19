package cli_test

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"

	appcli "github.com/FroyoCatqwq/OneMoreFFmpeg/internal/cli"
	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/core/contracts"
	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/core/model"
	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/testutil"
)

func setInspectBatchCapabilityEnv(t *testing.T, fake *testutil.FakeFFmpeg) {
	t.Helper()
	setCapabilityEnv(t, fake)
	t.Setenv("OMF_FAKE_STDOUT_HELP_FILTER_YADIF", "Filter yadif\n  Deinterlace the input image.\nyadif AVOptions:\n  mode              <int>        ..FV..... set the interlacing mode (from 0 to 3) (default send_frame)\n     send_frame      0            ..FV..... send one frame for each frame\n")
	t.Setenv("OMF_FAKE_STDOUT_HELP_FILTER_CROP", "Filter crop\n  Crop the input video.\ncrop AVOptions:\n  out_w             <string>     ..FV..... set the width crop area expression (default \"iw\")\n  w                 <string>     ..FV..... set the width crop area expression (default \"iw\")\n  out_h             <string>     ..FV..... set the height crop area expression (default \"ih\")\n  h                 <string>     ..FV..... set the height crop area expression (default \"ih\")\n  x                 <string>     ..FV..... set the x crop area expression\n  y                 <string>     ..FV..... set the y crop area expression\n  exact             <boolean>    ..FV..... do exact cropping (default false)\n")
	t.Setenv("OMF_FAKE_STDOUT_HELP_FILTER_FPS", "Filter fps\n  Force constant framerate.\nfps AVOptions:\n  fps               <string>     ..FV..... A string describing desired output framerate (default \"25\")\n  round             <int>        ..FV..... set rounding method for timestamps (from 0 to 5) (default near)\n     zero            0            ..FV..... round towards 0\n     down            2            ..FV..... round towards -infty\n     near            5            ..FV..... round to nearest\n")
	t.Setenv("OMF_FAKE_STDOUT_HELP_FILTER_ROUND", "Unknown filter 'round'.\n")
	t.Setenv("OMF_FAKE_STDOUT_HELP_DECODER_WMV3", "Decoder wmv3 [Windows Media Video 9]:\n    General capabilities: dr1 delay\n")
	t.Setenv("OMF_FAKE_STDOUT_HELP_BSF_H264_MP4TOANNEXB", "Bit stream filter h264_mp4toannexb\n")
	t.Setenv("OMF_FAKE_STDOUT_HELP_MUXER_MP4", "Muxer mp4 [MP4 (MPEG-4 Part 14)]:\n    Common extensions: mp4.\n")
	t.Setenv("OMF_FAKE_STDOUT_HELP_DEMUXER_MP4", "Demuxer mov,mp4,m4a,3gp,3g2,mj2 [QuickTime / MOV]:\n    Common extensions: mov,mp4.\n")
	t.Setenv("OMF_FAKE_STDOUT_HELP_FULL", "Global options:\n-y  overwrite output files\nVideo options:\n-vf filter_graph  alias for -filter:v\n-b bitrate  video bitrate\n-pix_fmt format  set pixel format\nPer-file options:\n-f fmt  force container format\n-c[:stream_specifier] codec  select encoder/decoder\n-bsf[:stream_specifier] bitstream_filters  bitstream filters\n-hwaccel[:stream_specifier] hwaccel  hardware decoding\nAVCodecContext AVOptions:\n  -bufsize <int> E..VA...... set ratecontrol buffer size\nlibx264 AVOptions:\n  -crf <float> E..V....... constant rate factor\n")
}

func TestCapabilitiesInspectCLIHumanJSONAndDiagnostics(t *testing.T) {
	fake := testutil.NewFakeFFmpeg(t)
	setInspectBatchCapabilityEnv(t, fake)
	cacheDir := t.TempDir()

	// 1. Graduated: command-specific help text (excluding global flags like experimental --where)
	// must not label inspect/batch as [experimental].
	helpOpts, helpOut, _ := testOptions("capabilities", "inspect", "--help")
	require.Equal(t, 0, appcli.Run(t.Context(), helpOpts))
	inspectCmdHelp, _, _ := strings.Cut(helpOut.String(), "GLOBAL OPTIONS:")
	require.NotContains(t, strings.ToLower(inspectCmdHelp), "experimental")

	batchHelpOpts, batchHelpOut, _ := testOptions("capabilities", "batch", "--help")
	require.Equal(t, 0, appcli.Run(t.Context(), batchHelpOpts))
	batchCmdHelp, _, _ := strings.Cut(batchHelpOut.String(), "GLOBAL OPTIONS:")
	require.NotContains(t, strings.ToLower(batchCmdHelp), "experimental")

	// 2. Wrong filter option `crop=640:480:round=down` -> found=false, OMF-W1002,
	//    dynamic fps.round=down enum hint, no `experimental` field.
	optsWrong, outWrong, _ := testOptions("capabilities", "inspect", "-vf", "yadif,crop=640:480:round=down",
		"--dir", fake.Dir, "--cache-dir", cacheDir, "--output-format", "json", "--detail", "full")
	require.Equal(t, 0, appcli.Run(t.Context(), optsWrong))

	var wrongEnv map[string]any
	require.NoError(t, json.Unmarshal(outWrong.Bytes(), &wrongEnv))
	require.Equal(t, "capabilities", wrongEnv["command"])
	wrongData := wrongEnv["data"].(map[string]any)
	require.Equal(t, model.CapabilityInspectSchema, wrongData["schema"])
	require.NotContains(t, wrongData, "experimental")
	require.Equal(t, false, wrongData["found"])
	require.NotEmpty(t, wrongData["warnings"])
	require.NoError(t, contracts.ValidateCommandData("capabilities", wrongData))
	require.NoError(t, contracts.ValidateDataFields(wrongData))

	// Human output for wrong option shows `(invalid parameters)` and `fps=15:round=down` hint.
	optsWrongHuman, outWrongHuman, _ := testOptions("capabilities", "inspect", "-vf", "yadif,crop=640:480:round=down",
		"--dir", fake.Dir, "--cache-dir", cacheDir)
	require.Equal(t, 0, appcli.Run(t.Context(), optsWrongHuman))
	require.NotContains(t, strings.ToLower(outWrongHuman.String()), "experimental")
	require.Contains(t, outWrongHuman.String(), "(found=false")
	require.Contains(t, outWrongHuman.String(), "(invalid parameters)")
	require.Contains(t, outWrongHuman.String(), "enum: down = 2")
	require.Contains(t, outWrongHuman.String(), "crop=640:480,fps=15:round=down")

	// 3. Valid chain `-vf yadif,crop=640:480,fps=15:round=down` -> found=true, enum resolved, raw stripped unless --raw.
	optsValid, outValid, _ := testOptions("capabilities", "inspect", "-vf", "yadif,crop=640:480,fps=15:round=down",
		"--dir", fake.Dir, "--cache-dir", cacheDir, "--output-format", "json", "--detail", "full")
	require.Equal(t, 0, appcli.Run(t.Context(), optsValid))
	var validEnv map[string]any
	require.NoError(t, json.Unmarshal(outValid.Bytes(), &validEnv))
	validData := validEnv["data"].(map[string]any)
	require.Equal(t, true, validData["found"])
	firstItem := validData["items"].([]any)[0].(map[string]any)
	require.NotContains(t, firstItem["flag_help"].(map[string]any), "raw")
	for _, f := range firstItem["filters"].([]any) {
		require.NotContains(t, f.(map[string]any)["help"].(map[string]any), "raw")
	}
	require.NoError(t, contracts.ValidateDataFields(validData))

	// With --raw, nested help objects preserve FFmpeg raw output.
	optsRaw, outRaw, _ := testOptions("capabilities", "inspect", "-vf", "yadif",
		"--dir", fake.Dir, "--cache-dir", cacheDir, "--raw", "--output-format", "json", "--detail", "full")
	require.Equal(t, 0, appcli.Run(t.Context(), optsRaw))
	var rawEnv map[string]any
	require.NoError(t, json.Unmarshal(outRaw.Bytes(), &rawEnv))
	rawFilterHelp := rawEnv["data"].(map[string]any)["items"].([]any)[0].(map[string]any)["filters"].([]any)[0].(map[string]any)["help"].(map[string]any)
	require.NotEmpty(t, rawFilterHelp["raw"])

	// 4. Comma-separated `,round=down` via alias `expr` surfaces fps.round=down hint.
	optsHuman, outHuman, _ := testOptions("capabilities", "expr", "-vf", "yadif,crop=640:480,round=down",
		"--dir", fake.Dir, "--cache-dir", cacheDir)
	require.Equal(t, 0, appcli.Run(t.Context(), optsHuman))
	require.Contains(t, outHuman.String(), "inspect: -vf yadif,crop=640:480,round=down (found=false")
	require.Contains(t, outHuman.String(), "yadif [found]")
	require.Contains(t, outHuman.String(), "crop [found]")
	require.Contains(t, outHuman.String(), "round [not found]")
	require.Contains(t, outHuman.String(), "enum: down = 2")

	// 5. Empty expression returns E7001
	optsEmpty, outEmpty, _ := testOptions("capabilities", "inspect", "--dir", fake.Dir, "--output-format", "json", "--detail", "full")
	require.Equal(t, 2, appcli.Run(t.Context(), optsEmpty))
	require.Contains(t, outEmpty.String(), "OMF-E7001")
}

func TestCapabilitiesBatchCLIHumanJSONPartialFailureAndCompletion(t *testing.T) {
	fake := testutil.NewFakeFFmpeg(t)
	setInspectBatchCapabilityEnv(t, fake)
	cacheDir := t.TempDir()

	// 1. Shorthand multi-list + multi-topic + common-args + flag-based --inspect + --options + --all
	opts, stdout, _ := testOptions(
		"capabilities", "batch",
		"encoders,decoders",
		"encoder=libx264,decoder=wmv3",
		"-crf",
		"--options", "basic",
		"--inspect", "-vf yadif,crop=640:480,fps=15:round=down",
		"--all",
		"--dir", fake.Dir, "--cache-dir", cacheDir, "--output-format", "json", "--detail", "full",
	)
	require.Equal(t, 0, appcli.Run(t.Context(), opts))

	var env map[string]any
	require.NoError(t, json.Unmarshal(stdout.Bytes(), &env))
	require.Equal(t, "capabilities", env["command"])
	data := env["data"].(map[string]any)
	require.Equal(t, model.CapabilityBatchSchema, data["schema"])
	require.NotContains(t, data, "experimental")
	require.Equal(t, float64(8), data["total"])
	require.Equal(t, float64(8), data["succeeded"])
	require.Equal(t, float64(0), data["failed"])
	// Verify FFmpeg raw output is stripped from every nested help/list payload unless --raw is set.
	for _, rawItem := range data["items"].([]any) {
		item := rawItem.(map[string]any)
		if helpObj, ok := item["help"].(map[string]any); ok {
			require.NotContains(t, helpObj, "raw")
		}
		if inspObj, ok := item["inspect"].(map[string]any); ok {
			require.Equal(t, true, inspObj["found"])
			for _, sub := range inspObj["items"].([]any) {
				for _, f := range sub.(map[string]any)["filters"].([]any) {
					require.NotContains(t, f.(map[string]any)["help"].(map[string]any), "raw")
				}
			}
		}
	}
	require.NoError(t, contracts.ValidateCommandData("capabilities", data))
	require.NoError(t, contracts.ValidateDataFields(data))

	// 2. Human output (no [experimental] banner)
	optsHuman, outHuman, _ := testOptions(
		"capabilities", "batch",
		"--list", "encoders,decoders",
		"--topic", "encoder=libx264,decoder=wmv3",
		"--match", "h264",
		"--dir", fake.Dir, "--cache-dir", cacheDir,
	)
	require.Equal(t, 0, appcli.Run(t.Context(), optsHuman))
	require.NotContains(t, strings.ToLower(outHuman.String()), "experimental")
	require.Contains(t, outHuman.String(), "batch: 4 queries (succeeded=4, failed=0")
	require.Contains(t, outHuman.String(), "=== [1/4] list:encoders")
	require.Contains(t, outHuman.String(), "=== [4/4] topic:decoder=wmv3")

	// 3. Partial failure tolerance vs --fail-fast via CLI
	t.Setenv("OMF_FAKE_FAIL_ARGS", "-decoders")
	optsPartial, outPartial, _ := testOptions(
		"capabilities", "batch", "encoders,decoders",
		"--dir", fake.Dir, "--no-cache", "--output-format", "json", "--detail", "full",
	)
	require.Equal(t, 0, appcli.Run(t.Context(), optsPartial))
	var partialEnv map[string]any
	require.NoError(t, json.Unmarshal(outPartial.Bytes(), &partialEnv))
	partialData := partialEnv["data"].(map[string]any)
	require.Equal(t, float64(1), partialData["succeeded"])
	require.Equal(t, float64(1), partialData["failed"])

	optsFailFast, outFailFast, _ := testOptions(
		"capabilities", "batch", "encoders,decoders",
		"--fail-fast", "--dir", fake.Dir, "--no-cache", "--output-format", "json", "--detail", "full",
	)
	require.NotEqual(t, 0, appcli.Run(t.Context(), optsFailFast))
	require.Contains(t, outFailFast.String(), "OMF-E2001")

	// 4. Empty batch returns E7001
	optsEmpty, outEmpty, _ := testOptions("capabilities", "batch", "--dir", fake.Dir, "--output-format", "json", "--detail", "full")
	require.Equal(t, 2, appcli.Run(t.Context(), optsEmpty))
	require.Contains(t, outEmpty.String(), "OMF-E7001")

	// 5. Dynamic shell completion for inspect and batch
	compInspect, compInspectOut, _ := testOptions("capabilities", "inspect", "--generate-shell-completion")
	require.Equal(t, 0, appcli.Run(t.Context(), compInspect))
	require.Contains(t, compInspectOut.String(), "-vf")

	compBatch, compBatchOut, _ := testOptions("capabilities", "batch", "--generate-shell-completion")
	require.Equal(t, 0, appcli.Run(t.Context(), compBatch))
	require.Contains(t, compBatchOut.String(), "encoders,decoders")
	require.Contains(t, compBatchOut.String(), "inspect:")
}
