//go:build linux

package preflight

import (
	"testing"

	"github.com/stretchr/testify/require"
)

func TestEvaluateLinuxCifsMountOptions(t *testing.T) {
	// SMB 3.1.1 authenticated mount passes.
	dialect, auth, reason := evaluateLinuxCifsMountOptions("cifs", "rw,relatime,vers=3.1.1,sec=ntlmssp,username=fr0yo", "rw")
	require.Empty(t, reason)
	require.Equal(t, "3.1.1", dialect)
	require.True(t, auth)

	// SMB 2.1 authenticated mount passes.
	dialect, auth, reason = evaluateLinuxCifsMountOptions("cifs", "rw,vers=2.1,username=alice,domain=WORKGROUP", "rw")
	require.Empty(t, reason)
	require.Equal(t, "2.1", dialect)
	require.True(t, auth)

	// SMB 1.0 must be rejected.
	dialect, auth, reason = evaluateLinuxCifsMountOptions("cifs", "rw,vers=1.0,username=fr0yo", "rw")
	require.Contains(t, reason, "SMB1")
	require.False(t, auth)
	require.Equal(t, "1.0", dialect)

	// Guest / sec=none must be rejected as unauthenticated.
	_, auth, reason = evaluateLinuxCifsMountOptions("cifs", "rw,vers=3.1.1,guest", "rw")
	require.Empty(t, reason)
	require.False(t, auth)

	_, auth, reason = evaluateLinuxCifsMountOptions("cifs", "rw,vers=3.0,sec=none", "rw")
	require.Empty(t, reason)
	require.False(t, auth)
}
