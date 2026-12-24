package compcatalog_test

import (
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/cli/compcatalog"
)

func TestStaticFlagCatalogIntegrity(t *testing.T) {
	t.Parallel()

	require.NotEmpty(t, compcatalog.StaticFlagValues)
	require.NotEmpty(t, compcatalog.CodecItems)
	require.NotEmpty(t, compcatalog.HelpTopicItems)

	// --rpc-codec must strictly expose wire codecs (json, cbor, ndjson), never FFmpeg encoders.
	rpcCodecs := compcatalog.StaticFlagValues["--rpc-codec"]
	require.Len(t, rpcCodecs, 3)
	require.Equal(t, "json", rpcCodecs[0][0])
	require.Equal(t, "cbor", rpcCodecs[1][0])
	require.Equal(t, "ndjson", rpcCodecs[2][0])

	for flag, items := range compcatalog.StaticFlagValues {
		require.NotEmpty(t, items, "flag %s has empty completion items", flag)
		for _, item := range items {
			require.NotEmpty(t, item[0], "flag %s has empty candidate value", flag)
			require.NotEmpty(t, item[1], "flag %s candidate %q has empty description", flag, item[0])
		}
	}

	for _, cmd := range []string{"filters", "pix-fmts", "encoders", "codecs", "formats", "protocols", "sample-fmts", "layouts", "other"} {
		require.NotEmpty(t, compcatalog.FlagsForCommand(cmd), "cmd %s returned empty --flags items", cmd)
	}
}
