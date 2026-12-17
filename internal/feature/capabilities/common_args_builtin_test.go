package capabilities_test

import (
	"testing"

	"github.com/stretchr/testify/require"

	appcaps "github.com/FroyoCatqwq/OneMoreFFmpeg/internal/feature/capabilities"
	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/testutil"
)

func TestCommonArgsBuiltinFallbackForOmittedFlags(t *testing.T) {
	t.Parallel()
	// Simulate FFmpeg 8/9 `-h long` and `-h full` where `-s`, `-i`, `-aq`,
	// `-vq`, `-vsync`, and `-nostats` are omitted from upstream help output.
	longOut := `Hyper fast Audio and Video encoder
usage: ffmpeg [options] [[infile options] -i infile]... {[outfile options] outfile}...

Getting help:
    -h      -- print basic options
-? <topic>          show help

Global options:
-y                  overwrite output files
-stats              print progress report during encoding

Video options:
-r[:<stream_spec>] <rate>  override input framerate
-b <bitrate>        video bitrate (please use -b:v)
-vcodec <codec>     alias for -c:v
`
	fullOut := longOut + `
AVCodecContext AVOptions:
  -bufsize           <int>        E..VA...... set ratecontrol buffer size (in bits) (from INT_MIN to INT_MAX) (default 0)
  -b                 <int64>      E..VA...... set bitrate (in bits/s) (from 0 to I64_MAX) (default 200000)
`
	fakeEnc := `Encoder libxvid [libxvidcore MPEG-4 part 2]:
    General capabilities: dr1
    Supported pixel formats: yuv420p
`
	fake := testutil.NewFakeFFmpeg(t)
	c := newCollector(fake)
	c.Runner.Env = append(fake.CapabilityEnv(),
		"OMF_FAKE_STDOUT_HELP_LONG="+longOut,
		"OMF_FAKE_STDOUT_HELP_FULL="+fullOut,
		"OMF_FAKE_STDOUT_HELP_ENCODER_LIBXVID="+fakeEnc,
	)
	opts := appcaps.Options{Installation: testInstallation(fake), NoCache: true}

	t.Run("single -s and -s:v via common-args", func(t *testing.T) {
		for _, arg := range []string{"-s", "-s:v"} {
			data, err := c.CollectCommonArg(t.Context(), opts, arg, "")
			require.NoError(t, err)
			require.True(t, data.Found, "expected %s to be found", arg)
			require.NotEmpty(t, data.Options)
			require.Contains(t, data.Options[0].Name, "-s")
			require.Contains(t, data.DocsURL, "Video-Options")
		}
	})

	t.Run("topic -s normalizes to common-args=-s", func(t *testing.T) {
		require.Equal(t, "common-args=-s", appcaps.NormalizeHelpTopic("-s"))
		require.NoError(t, appcaps.ValidateHelpTopic("-s"))
		data, err := c.CollectHelp(t.Context(), opts, "-s")
		require.NoError(t, err)
		require.True(t, data.Found)
		require.Equal(t, "common-args=-s", data.Topic)
	})

	t.Run("omitted flags -i -aq -vq -vsync -nostats -? and dynamic -noy", func(t *testing.T) {
		data, err := c.CollectCommonArg(t.Context(), opts, "[-s|-i|-aq|-vq|-vsync|-nostats|-?|-noy]", "")
		require.NoError(t, err)
		require.True(t, data.Found)
		require.Contains(t, data.Summary, "8/8 matched")
	})

	t.Run("inspect compound expression with -s 640x360 and named hd720", func(t *testing.T) {
		res, err := c.InspectExpression(t.Context(), opts, []string{"-c:v libxvid -b:v 512k -bufsize 1024k -s 640x360"})
		require.NoError(t, err)
		require.True(t, res.Found)
		require.Len(t, res.Items, 4)
		require.True(t, res.Items[3].Found)
		require.Equal(t, "-s", res.Items[3].BaseFlag)
		require.Contains(t, res.Items[3].Summary, "640x360")

		resNamed, err := c.InspectExpression(t.Context(), opts, []string{"-s", "hd720"})
		require.NoError(t, err)
		require.True(t, resNamed.Found)
		require.Contains(t, resNamed.Items[0].Summary, "1280x720")

		resBad, err := c.InspectExpression(t.Context(), opts, []string{"-s", "not_a_size"})
		require.NoError(t, err)
		require.False(t, resBad.Found)
		require.Contains(t, resBad.Items[0].Summary, "invalid video size")
	})

	t.Run("batch supports -s, topic:-s, and inspect with -s", func(t *testing.T) {
		specs, err := appcaps.ParseBatchSpecs([]string{"-s", "topic:-s", "-c:v libxvid -b:v 512k -bufsize 1024k -s 640x360"})
		require.NoError(t, err)
		res, err := c.CollectBatch(t.Context(), opts, specs, appcaps.BatchOptions{})
		require.NoError(t, err)
		require.Equal(t, 3, res.Total)
		require.Equal(t, 3, res.Succeeded)
		require.True(t, res.Items[0].Help.Found)
		require.True(t, res.Items[1].Help.Found)
		require.True(t, res.Items[2].Inspect.Found)
	})
}
