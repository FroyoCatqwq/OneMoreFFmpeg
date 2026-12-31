package env

import (
	"os"
	"path/filepath"
	"runtime"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestBuildEnvPlanSystemScope(t *testing.T) {
	opts := ApplyOptions{DataRoot: t.TempDir(), System: true}
	plan, err := buildEnvPlan(opts, true)
	require.NoError(t, err)
	require.Equal(t, "system", plan.details["scope"])

	if runtime.GOOS != "windows" {
		require.Equal(t, "/usr/local/bin", plan.details["shim_dir"])
		require.Equal(t, "/etc/profile.d/onemoreffmpeg.sh", plan.details["shell_rc_path"])
	}
}

func TestBuildEnvPlanUserScope(t *testing.T) {
	opts := ApplyOptions{DataRoot: t.TempDir()}
	plan, err := buildEnvPlan(opts, true)
	require.NoError(t, err)
	require.Equal(t, "user", plan.details["scope"])

	if runtime.GOOS != "windows" {
		require.NotEqual(t, "/usr/local/bin", plan.details["shim_dir"])
		require.NotEqual(t, "/etc/profile.d/onemoreffmpeg.sh", plan.details["shell_rc_path"])
		require.NotEmpty(t, plan.details["shell_rc_path"])
	}
}

func TestEnsureManagedDirScopeModes(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("POSIX directory mode bits apply only on Unix")
	}
	base := t.TempDir()
	sysDir := filepath.Join(base, "sys-etc-fish", "conf.d")
	require.NoError(t, ensureManagedDir(sysDir, true))
	info, err := os.Stat(sysDir)
	require.NoError(t, err)
	require.NotEqual(t, os.FileMode(0), info.Mode().Perm()&0o005, "system dir must be world-readable/traversable, got %04o", info.Mode().Perm())

	userDir := filepath.Join(base, "user-config", "fish", "conf.d")
	require.NoError(t, ensureManagedDir(userDir, false))
	uInfo, err := os.Stat(userDir)
	require.NoError(t, err)
	require.Equal(t, os.FileMode(0), uInfo.Mode().Perm()&0o007, "user dir must stay group/owner only, got %04o", uInfo.Mode().Perm())
}

func TestReadShellRCAllowsUnreadableSystemDryRun(t *testing.T) {
	if runtime.GOOS == "windows" || os.Geteuid() == 0 {
		t.Skip("non-root POSIX permission test")
	}
	locked := filepath.Join(t.TempDir(), "locked")
	require.NoError(t, os.MkdirAll(locked, 0o700))
	target := filepath.Join(locked, "onemoreffmpeg.fish")
	require.NoError(t, os.Chmod(locked, 0o000))
	t.Cleanup(func() { _ = os.Chmod(locked, 0o700) })

	_, _, _, _, strictErr := readShellRC(target, false)
	require.Error(t, strictErr)

	hasBlock, body, existed, mode, dryRunErr := readShellRC(target, true)
	require.NoError(t, dryRunErr)
	require.False(t, hasBlock)
	require.Empty(t, body)
	require.False(t, existed)
	require.Equal(t, os.FileMode(0o644), mode)
}
