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

	// Unsupported shells (including cmd and sh) must be rejected cleanly with E7005.
	for _, tc := range []struct {
		args []string
		want string
	}{
		{[]string{"completion", "cmd"}, "cmd is not supported"},
		{[]string{"completion", "sh"}, "sh is not supported"},
		{[]string{"completion", "nushell"}, "cmd and sh are not supported"},
		{[]string{"completion", "elvish"}, "cmd and sh are not supported"},
		{[]string{"completion", "install", "--shell", "cmd"}, "cmd is not supported"},
		{[]string{"completion", "install", "cmd"}, "cmd is not supported"},
		{[]string{"completion", "install", "--shell", "sh"}, "sh is not supported"},
		{[]string{"completion", "install", "sh"}, "sh is not supported"},
	} {
		opts, stdout, stderr := testOptions(tc.args...)
		code := appcli.Run(t.Context(), opts)
		require.Equal(t, 2, code, "args=%v stdout=%s", tc.args, stdout.String())
		require.Contains(t, stderr.String(), "OMF-E7005", tc.args)
		require.Contains(t, stderr.String(), tc.want, tc.args)
	}

	// --json is refused on completion commands to keep stdout JSON-only.
	for _, badJSON := range [][]string{
		{"completion", "--output-format", "json"},
		{"completion", "bash", "--output-format", "json"},
		{"completion", "install", "--shell", "bash", "--output-format", "json"},
		{"completion", "detect", "--output-format", "json"},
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

	// Expanded completions across all major commands, subcommands, flags, and flag values.
	cases := []struct {
		name     string
		args     []string
		contains []string
	}{
		{"root subcommands", []string{"", "--generate-shell-completion"}, []string{"capabilities:", "update:", "upgrade:", "provider:", "env:", "journal:", "doctor:", "completion:"}},
		{"root global flags", []string{"--", "--generate-shell-completion"}, []string{"--output-format:", "--log-level:", "--github-mirror:", "--proxy:", "--raw:"}},
		{"root log-level values", []string{"--log-level", "", "--generate-shell-completion"}, []string{"error:", "info:", "debug:", "trace:"}},
		{"update leaf flags", []string{"update", "", "--generate-shell-completion"}, []string{"--apply:", "--check:", "--channel:", "--prerelease:", "--recover:"}},
		{"update --channel values", []string{"update", "--channel", "", "--generate-shell-completion"}, []string{"stable:", "prerelease:"}},
		{"update --channel=pr inline", []string{"update", "--channel=pr", "--generate-shell-completion"}, []string{"--channel=prerelease:"}},
		{"resolve --variant values", []string{"resolve", "--variant", "", "--generate-shell-completion"}, []string{"gpl:", "lgpl:", "nonfree:"}},
		{"resolve --linkage values", []string{"resolve", "--linkage", "st", "--generate-shell-completion"}, []string{"static:"}},
		{"resolve --target values", []string{"resolve", "--target", "", "--generate-shell-completion"}, []string{"win64:", "linux64:"}},
		{"resolve --provider values", []string{"resolve", "--provider", "", "--generate-shell-completion"}, []string{"official:"}},
		{"provider subcommands", []string{"provider", "", "--generate-shell-completion"}, []string{"list:", "add:"}},
		{"provider add --mode values", []string{"provider", "add", "--mode", "", "--generate-shell-completion"}, []string{"direct:", "directory:"}},
		{"env subcommands", []string{"env", "", "--generate-shell-completion"}, []string{"status:", "set:", "unset:", "rollback:"}},
		{"env set --scope values", []string{"env", "set", "--scope", "", "--generate-shell-completion"}, []string{"user:", "system:"}},
		{"env set --shell values", []string{"env", "set", "--shell", "", "--generate-shell-completion"}, []string{"bash:", "zsh:", "fish:", "pwsh:", "powershell:"}},
		{"journal subcommands", []string{"journal", "", "--generate-shell-completion"}, []string{"list:", "rollback:"}},
		{"doctor leaf flags", []string{"doctor", "", "--generate-shell-completion"}, []string{"--strict:", "--output-format:"}},
		{"capabilities --only values", []string{"capabilities", "--only", "en", "--generate-shell-completion"}, []string{"encoders:"}},
		{"capabilities --help-topic values", []string{"capabilities", "--help-topic", "f", "--generate-shell-completion"}, []string{"full:", "formats:", "format=:", "filter=:"}},
		{"capabilities batch --list values", []string{"capabilities", "batch", "--list", "", "--generate-shell-completion"}, []string{"encoders:", "formats:", "encoders,decoders:"}},
		{"capabilities batch --options values", []string{"capabilities", "batch", "--options", "", "--generate-shell-completion"}, []string{"basic:", "long:", "full:"}},
		{"capabilities batch --inspect values", []string{"capabilities", "batch", "--inspect", "", "--generate-shell-completion"}, []string{"-vf yadif,crop=640\\:480:"}},
		{"one-key-install --github-mirror", []string{"one-key-install-ffmpeg", "--github-mirror", "", "--generate-shell-completion"}, []string{"auto:", "fast:", "off:"}},
		{"one-key-install new v1.4 flags", []string{"one-key-install-ffmpeg", "--", "--generate-shell-completion"}, []string{"--speed-test:", "--overwrite-system-ffmpeg:", "--authorize-system:"}},
		{"mcp subcommands", []string{"mcp", "", "--generate-shell-completion"}, []string{"serve:"}},
		{"mcp serve --request-timeout values", []string{"mcp", "serve", "--request-timeout", "", "--generate-shell-completion"}, []string{"30s:", "60s:", "2m:", "5m:"}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			opts, out, errOut := testOptions(tc.args...)
			require.Equal(t, 0, appcli.Run(t.Context(), opts), "stderr=%s", errOut.String())
			for _, want := range tc.contains {
				require.Contains(t, out.String(), want, "output=%s", out.String())
			}
		})
	}
}
