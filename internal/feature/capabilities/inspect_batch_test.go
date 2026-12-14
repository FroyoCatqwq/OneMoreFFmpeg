package capabilities_test

import (
	"slices"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/core/contracts"
	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/core/model"
	appcaps "github.com/FroyoCatqwq/OneMoreFFmpeg/internal/feature/capabilities"
	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/testutil"
)

func inspectBatchFakeEnv(fake *testutil.FakeFFmpeg) []string {
	return append(fake.CapabilityEnv(),
		"OMF_FAKE_ASSERT_HIDE_BANNER=1",
		"OMF_FAKE_STDOUT_HELP_FILTER_YADIF=Filter yadif\n  Deinterlace the input image.\n    Inputs:\n       #0: default (video)\n    Outputs:\n       #0: default (video)\nyadif AVOptions:\n  mode              <int>        ..FV..... set the interlacing mode (from 0 to 3) (default send_frame)\n     send_frame      0            ..FV..... send one frame for each frame\n     send_field      1            ..FV..... send one frame for each field\n  parity            <int>        ..FV..... set the assumed picture field parity (from -1 to 1) (default auto)\n     tff             0            ..FV..... assume top field first\n     bff             1            ..FV..... assume bottom field first\n     auto            -1           ..FV..... auto detect parity\n",
		"OMF_FAKE_STDOUT_HELP_FILTER_CROP=Filter crop\n  Crop the input video.\ncrop AVOptions:\n  out_w             <string>     ..FV.....T set the width crop area expression (default \"iw\")\n  w                 <string>     ..FV.....T set the width crop area expression (default \"iw\")\n  out_h             <string>     ..FV.....T set the height crop area expression (default \"ih\")\n  h                 <string>     ..FV.....T set the height crop area expression (default \"ih\")\n  x                 <string>     ..FV.....T set the x crop area expression (default \"(in_w-out_w)/2\")\n  y                 <string>     ..FV.....T set the y crop area expression (default \"(in_h-out_h)/2\")\n  exact             <boolean>    ..FV...... do exact cropping (default false)\n",
		"OMF_FAKE_STDOUT_HELP_FILTER_FPS=Filter fps\n  Force constant framerate.\nfps AVOptions:\n  fps               <string>     ..FV...... A string describing desired output framerate (default \"25\")\n  start_time        <double>     ..FV...... Assume the first PTS should be this value.\n  round             <int>        ..FV...... set rounding method for timestamps (from 0 to 5) (default near)\n     zero            0            ..FV...... round towards 0\n     inf             1            ..FV...... round away from 0\n     down            2            ..FV...... round towards -infty\n     up              3            ..FV...... round towards +infty\n     near            5            ..FV...... round to nearest\n",
		"OMF_FAKE_STDOUT_HELP_FILTER_ROUND=Unknown filter 'round'.\n",
		"OMF_FAKE_STDOUT_HELP_DECODER_WMV3=Decoder wmv3 [Windows Media Video 9]:\n    General capabilities: dr1 delay\n",
		"OMF_FAKE_STDOUT_HELP_ENCODER_WMV3=Codec 'wmv3' is not recognized by FFmpeg.\n",
		"OMF_FAKE_STDOUT_HELP_ENCODER_NO_SUCH_CODEC=Codec 'no_such_codec' is not recognized by FFmpeg.\n",
		"OMF_FAKE_STDOUT_HELP_DECODER_NO_SUCH_CODEC=Codec 'no_such_codec' is not recognized by FFmpeg.\n",
		"OMF_FAKE_STDOUT_HELP_BSF_H264_MP4TOANNEXB=Bit stream filter h264_mp4toannexb\n",
		"OMF_FAKE_STDOUT_HELP_MUXER_MP4=Muxer mp4 [MP4 (MPEG-4 Part 14)]:\n    Common extensions: mp4.\nmp4 muxer AVOptions:\n  -movflags          <flags>      E.......... MOV muxer flags (default 0)\n",
		"OMF_FAKE_STDOUT_HELP_DEMUXER_MP4=Demuxer mov,mp4,m4a,3gp,3g2,mj2 [QuickTime / MOV]:\n    Common extensions: mov,mp4.\nmov,mp4,m4a,3gp,3g2,mj2 demuxer AVOptions:\n  -use_absolute_path <boolean>    .D......... allow using absolute path (default false)\n",
		"OMF_FAKE_STDOUT_HELP_FULL=Global options (affect whole program):\n-y                  overwrite output files\nVideo options:\n-vf filter_graph    alias for -filter:v (create the filtergraph specified by filter_graph and use it to filter the stream)\n-b bitrate          video bitrate (please use -b:v)\n-pix_fmt format     set pixel format\nPer-file options:\n-f fmt              force container format (auto-detected otherwise)\n-c[:stream_specifier] codec  select encoder/decoder ('copy' to copy stream without reencoding)\n-bsf[:stream_specifier] bitstream_filters  A comma-separated list of bitstream filters\n-hwaccel[:stream_specifier] hwaccel name  use HW accelerated decoding\nAVFormatContext AVOptions:\n  -probesize         <int64>      .D......... set probing size (from 32 to I64_MAX) (default 5000000)\nAVCodecContext AVOptions:\n  -b                 <int64>      E..VA...... set bitrate (in bits/s)\n  -bufsize           <int>        E..VA...... set ratecontrol buffer size (in bits)\nlibx264 AVOptions:\n  -crf               <float>      E..V....... Select the quality for constant quality mode\n",
	)
}

func TestParseInspectTokensAndFiltergraph(t *testing.T) {
	tokens, err := appcaps.ParseInspectTokens([]string{`-vf "yadif,crop=640:480" -c:v libx264`})
	require.NoError(t, err)
	require.Equal(t, []string{"-vf", "yadif,crop=640:480", "-c:v", "libx264"}, tokens)

	// Security check: shellwords must never expand env vars or execute backticks.
	t.Setenv("OMF_TEST_SECRET", "SHOULD_NOT_EXPAND")
	safeTokens, err := appcaps.ParseInspectTokens([]string{"-vf '$OMF_TEST_SECRET' -c:v `echo pwned`"})
	require.NoError(t, err)
	require.Equal(t, []string{"-vf", "$OMF_TEST_SECRET", "-c:v", "`echo pwned`"}, safeTokens)

	_, err = appcaps.ParseInspectTokens(nil)
	require.Error(t, err)

	_, err = appcaps.ParseInspectTokens([]string{`-vf "unterminated`})
	require.Error(t, err)

	nodes, err := appcaps.SplitFiltergraph(`[0:v]yadif=mode=send_frame,crop@main=640:480:exact=1[v1];[v1]fps=15:round=down[out]`)
	require.NoError(t, err)
	require.Len(t, nodes, 3)

	require.Equal(t, 0, nodes[0].ChainIndex)
	require.Equal(t, []string{"0:v"}, nodes[0].Inputs)
	require.Equal(t, "yadif", nodes[0].Name)
	require.Len(t, nodes[0].Params, 1)
	require.Equal(t, "mode", nodes[0].Params[0].Key)
	require.Equal(t, "send_frame", nodes[0].Params[0].Value)

	require.Equal(t, "crop", nodes[1].Name)
	require.Equal(t, []string{"v1"}, nodes[1].Outputs)
	require.Len(t, nodes[1].Params, 3)
	require.Equal(t, 1, nodes[1].Params[0].Position)
	require.Equal(t, "640", nodes[1].Params[0].Value)
	require.Equal(t, 2, nodes[1].Params[1].Position)
	require.Equal(t, "480", nodes[1].Params[1].Value)
	require.Equal(t, "exact", nodes[1].Params[2].Key)

	require.Equal(t, 1, nodes[2].ChainIndex)
	require.Equal(t, []string{"v1"}, nodes[2].Inputs)
	require.Equal(t, []string{"out"}, nodes[2].Outputs)
	require.Equal(t, "fps", nodes[2].Name)
}

func TestInspectExpressionFilterChainsComponentsAndHints(t *testing.T) {
	fake := testutil.NewFakeFFmpeg(t)
	collector := newCollector(fake)
	collector.Runner.Env = inspectBatchFakeEnv(fake)
	opts := appcaps.Options{Installation: testInstallation(fake), CacheDir: t.TempDir()}

	// 1. Comma-misplaced option: `-vf yadif,crop=640:480,round=down`.
	res, err := collector.InspectExpression(t.Context(), opts, []string{"-vf", "yadif,crop=640:480,round=down"})
	require.NoError(t, err)
	require.Equal(t, model.CapabilityInspectSchema, res.Schema)
	require.False(t, res.Found)
	require.Len(t, res.Items, 1)
	require.Equal(t, "filtergraph", res.Items[0].Kind)
	require.Len(t, res.Items[0].Filters, 3)
	require.True(t, res.Items[0].Filters[0].Found)
	require.Equal(t, "yadif", res.Items[0].Filters[0].Name)
	require.True(t, res.Items[0].Filters[1].Found)
	require.Equal(t, "crop", res.Items[0].Filters[1].Name)
	// Positional collapsing maps #1 -> out_w (w), #2 -> out_h (h) instead of w alias!
	require.Len(t, res.Items[0].Filters[1].Params, 2)
	require.True(t, res.Items[0].Filters[1].Params[0].Matched)
	require.Equal(t, "out_w", res.Items[0].Filters[1].Params[0].Option.Name)
	require.True(t, res.Items[0].Filters[1].Params[1].Matched)
	require.Equal(t, "out_h", res.Items[0].Filters[1].Params[1].Option.Name)
	// Misplaced `round=down` dynamically looks up real `fps` option + enum value.
	require.False(t, res.Items[0].Filters[2].Found)
	require.Contains(t, res.Items[0].Filters[2].Hint, `belongs to filter "fps"`)
	require.Contains(t, res.Items[0].Filters[2].Hint, "enum: down = 2")
	require.Contains(t, res.Items[0].Filters[2].Hint, "':'")
	require.NoError(t, contracts.ValidateCommandData("capabilities", res.StripRaw()))
	require.NoError(t, contracts.ValidateDataFields(res.StripRaw()))

	// 1b. Wrong filter option attached with ':' (`crop=640:480:round=down`):
	// Real FFmpeg rejects `round` on `crop`, so top-level and item `found` MUST
	// be false, an OMF-W1002 warning must be emitted, and the diagnostic must
	// resolve `fps` -> `round` (enum: down = 2).
	wrongOpt, err := collector.InspectExpression(t.Context(), opts, []string{"-vf", "yadif,crop=640:480:round=down"})
	require.NoError(t, err)
	require.False(t, wrongOpt.Found)
	require.Len(t, wrongOpt.Items, 1)
	require.False(t, wrongOpt.Items[0].Found)
	require.Contains(t, wrongOpt.Items[0].Summary, "1 invalid parameter(s)")
	require.Len(t, wrongOpt.Items[0].Filters, 2)
	require.True(t, wrongOpt.Items[0].Filters[1].Found)
	require.Len(t, wrongOpt.Items[0].Filters[1].Params, 3)
	require.False(t, wrongOpt.Items[0].Filters[1].Params[2].Matched)
	require.Contains(t, wrongOpt.Items[0].Filters[1].Params[2].Note, `option "round" not found on filter "crop"`)
	require.Contains(t, wrongOpt.Items[0].Filters[1].Params[2].Note, `belongs to filter "fps"`)
	require.Contains(t, wrongOpt.Items[0].Filters[1].Params[2].Note, "enum: down = 2")
	require.Contains(t, wrongOpt.Items[0].Filters[1].Hint, "crop=640:480,fps=15:round=down")
	require.NotEmpty(t, wrongOpt.Warnings)
	require.Equal(t, "OMF-W1002", wrongOpt.Warnings[0].Code)
	require.NoError(t, contracts.ValidateCommandData("capabilities", wrongOpt.StripRaw()))
	require.NoError(t, contracts.ValidateDataFields(wrongOpt.StripRaw()))

	// 1c. Excessive positional parameters on a valid filter also marks found=false + warning.
	tooManyPos, err := collector.InspectExpression(t.Context(), opts, []string{"-vf", "crop=640:480:0:0:1:extra"})
	require.NoError(t, err)
	require.False(t, tooManyPos.Found)
	require.False(t, tooManyPos.Items[0].Filters[0].Params[5].Matched)
	require.Contains(t, tooManyPos.Items[0].Filters[0].Params[5].Note, "exceeds")

	// 2. Preceding-filter option detection: `-vf fps=15,round=down`.
	fpsComma, err := collector.InspectExpression(t.Context(), opts, []string{"-vf", "fps=15,round=down"})
	require.NoError(t, err)
	require.False(t, fpsComma.Found)
	require.Contains(t, fpsComma.Items[0].Filters[1].Hint, `option of filter "fps"`)
	require.Contains(t, fpsComma.Items[0].Filters[1].Hint, "enum: down = 2")

	// 2b. Correct multi-filter chain with fps=15:round=down succeeds cleanly.
	validChain, err := collector.InspectExpression(t.Context(), opts, []string{"-vf", "yadif,crop=640:480,fps=15:round=down"})
	require.NoError(t, err)
	require.True(t, validChain.Found)
	require.Empty(t, validChain.Warnings)
	require.Len(t, validChain.Items[0].Filters, 3)
	require.True(t, validChain.Items[0].Filters[2].Params[1].Matched)
	require.Contains(t, validChain.Items[0].Filters[2].Params[1].Note, "enum: down = 2")

	// 2c. Negative lookups (unknown codec, unknown pix_fmt, unknown format, value omitted).
	negRes, err := collector.InspectExpression(t.Context(), opts, []string{
		"-c:v", "no_such_codec",
		"-pix_fmt", "no_such_pixfmt",
		"-vf",
	})
	require.NoError(t, err)
	require.False(t, negRes.Found)
	require.Len(t, negRes.Items, 3)
	require.False(t, negRes.Items[0].Found)
	require.False(t, negRes.Items[1].Found)
	require.Contains(t, negRes.Items[2].Summary, "value omitted")
	require.NoError(t, contracts.ValidateDataFields(negRes.StripRaw()))

	// 3. Full compound pipeline: filtergraph + encoder + decoder fallback + copy + format + bsf + pix_fmt + hwaccel + generic flag.
	full, err := collector.InspectExpression(t.Context(), opts, []string{
		"-vf", "yadif=mode=send_frame,fps=15:round=down",
		"-c:v", "libx264",
		"-c:a", "copy",
		"-vcodec", "wmv3",
		"-f", "mp4",
		"-bsf:v", "h264_mp4toannexb",
		"-pix_fmt", "yuv420p",
		"-hwaccel", "cuda",
		"-b:v", "512k",
		"-y",
	})
	require.NoError(t, err)
	require.True(t, full.Found)
	require.Len(t, full.Items, 10)
	// Enum match on fps round=down
	fpsNode := full.Items[0].Filters[1]
	require.Equal(t, "fps", fpsNode.Name)
	require.Len(t, fpsNode.Params, 2)
	require.Contains(t, fpsNode.Params[1].Note, "enum: down = 2")
	// Encoder, copy, decoder fallback, format, bsf, pix_fmt, hwaccel, generic flags
	require.Equal(t, "encoder=libx264", full.Items[1].ComponentTopic)
	require.Contains(t, full.Items[2].Summary, "stream copy")
	require.Equal(t, "decoder=wmv3", full.Items[3].ComponentTopic)
	require.Equal(t, "format=mp4", full.Items[4].ComponentTopic)
	require.Equal(t, "bsf=h264_mp4toannexb", full.Items[5].ComponentTopic)
	require.Equal(t, "pixel_formats", full.Items[6].ListKind)
	require.Equal(t, "hwaccels", full.Items[7].ListKind)
	require.Equal(t, "flag", full.Items[8].Kind)
	require.Equal(t, "flag", full.Items[9].Kind)
	require.NoError(t, contracts.ValidateDataFields(full.StripRaw()))
}

func TestParseBatchSpecsAndCollectBatch(t *testing.T) {
	specs, err := appcaps.ParseBatchSpecs([]string{
		"encoders,decoders",
		"encoder=libx264,decoder=wmv3",
		"topic:formats,format=mp4",
		"options:basic",
		"[-bufsize|-crf]",
		"-vf yadif,crop=640:480",
	})
	require.NoError(t, err)
	require.Len(t, specs, 9)
	kinds := make([]string, 0, len(specs))
	for _, s := range specs {
		kinds = append(kinds, s.Kind+":"+s.Target)
	}
	require.Equal(t, []string{
		"list:encoders",
		"list:decoders",
		"topic:encoder=libx264",
		"topic:decoder=wmv3",
		"topic:formats",
		"topic:format=mp4",
		"options:basic",
		"common-args:[-bufsize|-crf]",
		"inspect:-vf yadif,crop=640:480",
	}, kinds)

	// Preserves commas inside demuxer names while splitting multiple topics.
	demuxSpecs, err := appcaps.ParseBatchTopicSpecs("demuxer=mov,mp4,encoder=libx264")
	require.NoError(t, err)
	require.Len(t, demuxSpecs, 2)
	require.Equal(t, "demuxer=mov,mp4", demuxSpecs[0].Target)
	require.Equal(t, "encoder=libx264", demuxSpecs[1].Target)

	// Execute mixed batch with duplicates (exercises singleflight coalescing & parallel execution).
	fake := testutil.NewFakeFFmpeg(t)
	collector := newCollector(fake)
	collector.Runner.Env = inspectBatchFakeEnv(fake)
	opts := appcaps.Options{Installation: testInstallation(fake), CacheDir: t.TempDir()}

	dupSpecs := slices.Concat(specs, []appcaps.BatchSpec{
		{Query: "list:encoders", Kind: "list", Target: "encoders"},
		{Query: "all", Kind: "all", Target: "all"},
	})
	batch, err := collector.CollectBatch(t.Context(), opts, dupSpecs, appcaps.BatchOptions{Match: "h264"})
	require.NoError(t, err)
	require.Equal(t, model.CapabilityBatchSchema, batch.Schema)
	require.Equal(t, len(dupSpecs), batch.Total)
	require.Equal(t, len(dupSpecs), batch.Succeeded)
	require.Equal(t, 0, batch.Failed)
	// Order preservation check
	for idx, item := range batch.Items {
		require.Equal(t, idx, item.Index)
		require.Equal(t, dupSpecs[idx].Kind, item.Kind)
		require.Equal(t, dupSpecs[idx].Target, item.Target)
	}
	require.NotNil(t, batch.Items[0].List)
	require.NotNil(t, batch.Items[2].Help)
	require.NotNil(t, batch.Items[8].Inspect)
	require.NotNil(t, batch.Items[10].All)
	require.NoError(t, contracts.ValidateCommandData("capabilities", batch.StripRaw()))
	require.NoError(t, contracts.ValidateDataFields(batch.StripRaw()))

	// Batch parser validation edge cases.
	_, err = appcaps.ParseBatchListSpecs("unknown_kind")
	require.Error(t, err)
	_, err = appcaps.ParseBatchOptionsSpecs("invalid_scope")
	require.Error(t, err)
	_, err = appcaps.ParseBatchCommonArgsSpec("no_dash")
	require.Error(t, err)
	_, err = appcaps.ParseBatchSpecs(nil)
	require.Error(t, err)

	// Partial failure tolerance vs --fail-fast.
	collector.Runner.Env = append(inspectBatchFakeEnv(fake), "OMF_FAKE_FAIL_ARGS=-decoders")
	failSpecs, err := appcaps.ParseBatchSpecs([]string{"encoders,decoders"})
	require.NoError(t, err)
	partial, err := collector.CollectBatch(t.Context(), appcaps.Options{Installation: testInstallation(fake), NoCache: true}, failSpecs, appcaps.BatchOptions{})
	require.NoError(t, err)
	require.Equal(t, 2, partial.Total)
	require.Equal(t, 1, partial.Succeeded)
	require.Equal(t, 1, partial.Failed)
	require.True(t, partial.Items[0].OK)
	require.False(t, partial.Items[1].OK)
	require.NotNil(t, partial.Items[1].Error)
	require.Equal(t, "OMF-E2001", partial.Items[1].Error.Code)
	require.NoError(t, contracts.ValidateDataFields(partial.StripRaw()))

	_, err = collector.CollectBatch(t.Context(), appcaps.Options{Installation: testInstallation(fake), NoCache: true}, failSpecs, appcaps.BatchOptions{FailFast: true})
	require.Error(t, err)
}
