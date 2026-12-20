package input_test

import (
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/feature/preflight/input"
)

func TestParseAndEvaluateDarwinSMBShares(t *testing.T) {
	t.Parallel()
	sample := `==================================================================================================
SHARE                         ATTRIBUTE TYPE                VALUE
==================================================================================================
MediaShare
                              SERVER_NAME                   nas.local
                              USER_NAME                     alice
                              SMB_VERSION                   SMB_3.1.1
                              MOUNT_POINT                   /Volumes/MediaShare

--------------------------------------------------------------------------------------------------
LegacyShare
                              SERVER_NAME                   oldnas.local
                              USER_NAME                     alice
                              SMB_VERSION                   SMB_1
                              MOUNT_POINT                   /Volumes/LegacyShare

--------------------------------------------------------------------------------------------------
GuestShare
                              SERVER_NAME                   nas.local
                              USER_NAME                     guest
                              SMB_VERSION                   SMB_3.0.2
                              MOUNT_POINT                   /Volumes/GuestShare
`
	shares := input.ParseDarwinSmbUtilStatshares(sample)
	require.Len(t, shares, 3)

	dialect, auth, reason := input.EvaluateDarwinSMBShare(shares[0])
	require.Empty(t, reason)
	require.True(t, auth)
	require.Equal(t, "3.1.1", dialect)

	dialect1, auth1, reason1 := input.EvaluateDarwinSMBShare(shares[1])
	require.Contains(t, reason1, "SMB1")
	require.False(t, auth1)
	require.Equal(t, "1", dialect1)

	dialectG, authG, reasonG := input.EvaluateDarwinSMBShare(shares[2])
	require.Empty(t, reasonG)
	require.False(t, authG)
	require.Equal(t, "3.0.2", dialectG)
}
