//go:build linux

package input_test

import (
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/feature/preflight/input"
)

func TestEvaluateLinuxCifsMountOptions(t *testing.T) {
	dialect, auth, reason := input.EvaluateLinuxCifsMountOptions("cifs", "rw,relatime,vers=3.1.1,sec=ntlmssp,username=fr0yo", "rw")
	require.Empty(t, reason)
	require.Equal(t, "3.1.1", dialect)
	require.True(t, auth)

	dialect, auth, reason = input.EvaluateLinuxCifsMountOptions("cifs", "rw,vers=2.1,username=alice,domain=WORKGROUP", "rw")
	require.Empty(t, reason)
	require.Equal(t, "2.1", dialect)
	require.True(t, auth)

	dialect, auth, reason = input.EvaluateLinuxCifsMountOptions("cifs", "rw,vers=1.0,username=fr0yo", "rw")
	require.Contains(t, reason, "SMB1")
	require.False(t, auth)
	require.Equal(t, "1.0", dialect)

	_, auth, reason = input.EvaluateLinuxCifsMountOptions("cifs", "rw,vers=3.1.1,guest", "rw")
	require.Empty(t, reason)
	require.False(t, auth)

	_, auth, reason = input.EvaluateLinuxCifsMountOptions("cifs", "rw,vers=3.0,sec=none", "rw")
	require.Empty(t, reason)
	require.False(t, auth)
}
