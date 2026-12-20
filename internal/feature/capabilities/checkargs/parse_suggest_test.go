package checkargs_test

import (
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/feature/capabilities/checkargs"
)

func TestTokenizeAndParseWindowsPathsAndModes(t *testing.T) {
	t.Parallel()

	raw := `ffmpeg -i "I:\音乐库\01. Hacking to the Gate.flac" -c:a aac out.m4a`
	tokens, err := checkargs.TokenizeCommand(raw)
	require.NoError(t, err)
	stripped, hadBin := checkargs.StripLeadingFFmpegBinary(tokens)
	require.True(t, hadBin)
	require.Equal(t, []string{"-i", `I:\音乐库\01. Hacking to the Gate.flac`, "-c:a", "aac", "out.m4a"}, stripped)

	parsed := checkargs.ParseCommand(raw, hadBin, stripped)
	require.Equal(t, "full", parsed.Mode())

	partialTokens, err := checkargs.TokenizeCommand(`-vf yadif,crop=640:480`)
	require.NoError(t, err)
	partialParsed := checkargs.ParseCommand(`-vf yadif,crop=640:480`, false, partialTokens)
	require.Equal(t, "partial", partialParsed.Mode())
}

func TestClosestMatchesAndFlagTokenDetection(t *testing.T) {
	t.Parallel()

	cands := checkargs.ClosestMatches("libx26444", []string{"libx264", "libx265", "aac", "vp9"}, 3)
	require.Contains(t, cands, "libx264")

	require.True(t, checkargs.IsFFmpegFlagToken("-c:v"))
	require.False(t, checkargs.IsFFmpegFlagToken("-1"))
	require.False(t, checkargs.IsFFmpegFlagToken("-99.5"))
	require.False(t, checkargs.IsFFmpegFlagToken("out.mp4"))
}
