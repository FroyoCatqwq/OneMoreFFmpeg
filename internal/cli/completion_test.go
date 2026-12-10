package cli_test

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"

	appcli "github.com/FroyoCatqwq/OneMoreFFmpeg/internal/cli"
)

func TestCompletionScriptsAndUnsupportedShellRejection(t *testing.T) {
	for _, shell := range []string{"bash", "zsh", "fish", "pwsh", "powershell"} {
		opts, stdout, stderr := testOptions("completion", shell)
		code := appcli.Run(t.Context(), opts)
		require.Equal(t, 0, code, "shell=%s stderr=%s", shell, stderr.String())
		require.Contains(t, stdout.String(), "--generate-shell-completion", shell)
		require.Contains(t, stdout.String(), "one-more-ffmpeg", shell)
	}

	// Unsupported shells (including cmd) must be rejected cleanly with E7005.
	for _, bad := range [][]string{
		{"completion", "cmd"},
		{"completion", "nushell"},
		{"completion", "elvish"},
		{"completion", "install", "--shell", "cmd"},
		{"completion", "install", "cmd"},
	} {
		opts, stdout, stderr := testOptions(bad...)
		code := appcli.Run(t.Context(), opts)
		require.Equal(t, 2, code, "args=%v stdout=%s", bad, stdout.String())
		require.Contains(t, stderr.String(), "OMF-E7005", bad)
		require.Contains(t, stderr.String(), "cmd is not supported", bad)
	}

	// --json is refused on completion commands to keep stdout JSON-only.
	for _, badJSON := range [][]string{
		{"completion", "--json"},
		{"completion", "bash", "--json"},
		{"completion", "install", "--shell", "bash", "--json"},
		{"completion", "detect", "--json"},
	} {
		opts, stdout, _ := testOptions(badJSON...)
		code := appcli.Run(t.Context(), opts)
		require.Equal(t, 1, code, "args=%v", badJSON)
		require.Contains(t, stdout.String(), "OMF-E1001", badJSON)
	}
}

func TestCompletionInstallDryRunApplyAndUninstall(t *testing.T) {
	profilePath := filepath.Join(t.TempDir(), "profile.ps1")

	optsDry, outDry, errDry := testOptions("completion", "install", "--shell", "pwsh", "--path", profilePath, "--dry-run")
	require.Equal(t, 0, appcli.Run(t.Context(), optsDry), errDry.String())
	require.Contains(t, outDry.String(), "dry_run=true")
	_, err := os.Stat(profilePath)
	require.True(t, os.IsNotExist(err))

	optsApply, outApply, errApply := testOptions("completion", "install", "--shell", "pwsh", "--path", profilePath)
	require.Equal(t, 0, appcli.Run(t.Context(), optsApply), errApply.String())
	require.Contains(t, outApply.String(), "applied=true")
	raw, err := os.ReadFile(profilePath)
	require.NoError(t, err)
	require.Contains(t, string(raw), "one-more-ffmpeg completion pwsh")

	optsUn, outUn, errUn := testOptions("completion", "uninstall", "--shell", "pwsh", "--path", profilePath)
	require.Equal(t, 0, appcli.Run(t.Context(), optsUn), errUn.String())
	require.Contains(t, outUn.String(), "applied=true")
	rawAfter, err := os.ReadFile(profilePath)
	require.NoError(t, err)
	require.NotContains(t, string(rawAfter), "one-more-ffmpeg completion pwsh")
}

func TestDynamicShellCompletionGeneration(t *testing.T) {
	// Root completion via --generate-shell-completion with os.Args set like shell invocation.
	origArgs := os.Args
	defer func() { os.Args = origArgs }()

	os.Args = []string{"one-more-ffmpeg", "completion", "--generate-shell-completion"}
	optsComp, outComp, errComp := testOptions(os.Args[1:]...)
	require.Equal(t, 0, appcli.Run(t.Context(), optsComp), errComp.String())
	require.Contains(t, outComp.String(), "bash:")
	require.Contains(t, outComp.String(), "pwsh:")
	require.Contains(t, outComp.String(), "powershell:")
	require.Contains(t, outComp.String(), "install:")

	// capabilities common-args -b<Tab> completes both -bufsize and colon-escaped -b\:v/-b\:a.
	os.Args = []string{"one-more-ffmpeg", "capabilities", "common-args", "-b", "--generate-shell-completion"}
	optsCommon, outCommon, errCommon := testOptions(os.Args[1:]...)
	require.Equal(t, 0, appcli.Run(t.Context(), optsCommon), errCommon.String())
	require.Contains(t, outCommon.String(), "-bufsize:")
	require.Contains(t, outCommon.String(), `-b\:v:`)

	// capabilities common-args --he<Tab> completes --help-topic flag dynamically.
	os.Args = []string{"one-more-ffmpeg", "capabilities", "common-args", "--he", "--generate-shell-completion"}
	optsFlag, outFlag, errFlag := testOptions(os.Args[1:]...)
	require.Equal(t, 0, appcli.Run(t.Context(), optsFlag), errFlag.String())
	require.Contains(t, outFlag.String(), "--help-topic:")
}
