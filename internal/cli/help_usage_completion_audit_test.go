package cli

import (
	"bytes"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
	urfavecli "github.com/urfave/cli/v3"

	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/core/buildinfo"
)

// collectCommandPaths walks the entire CLI command tree and returns every
// canonical command path (e.g. [], ["detect"], ["capabilities", "check-args"]).
func collectCommandPaths(root *urfavecli.Command) [][]string {
	var paths [][]string
	var walk func(cmd *urfavecli.Command, prefix []string)
	walk = func(cmd *urfavecli.Command, prefix []string) {
		paths = append(paths, append([]string(nil), prefix...))
		for _, sub := range cmd.Commands {
			if sub == nil || sub.Hidden || sub.Name == "help" {
				continue
			}
			walk(sub, append(append([]string(nil), prefix...), sub.Name))
		}
	}
	walk(root, nil)
	return paths
}

// collectAllFlags walks the entire CLI command tree and collects every flag.
func collectAllFlags(cmd *urfavecli.Command) []urfavecli.Flag {
	var out []urfavecli.Flag
	out = append(out, cmd.Flags...)
	for _, sub := range cmd.Commands {
		if sub == nil || sub.Hidden || sub.Name == "help" {
			continue
		}
		out = append(out, collectAllFlags(sub)...)
	}
	return out
}

func runInternalCLI(t *testing.T, args ...string) (int, string, string) {
	t.Helper()
	var stdout, stderr bytes.Buffer
	code := Run(t.Context(), RunOptions{
		Args:   append([]string{"one-more-ffmpeg"}, args...),
		Stdout: &stdout,
		Stderr: &stderr,
		Version: buildinfo.Info{
			Version:   "1.4.0-test",
			Commit:    "testcommit",
			BuildTime: "2026-12-19T00:00:00Z",
			GoVersion: "go1.27.5",
			OS:        "linux",
			Arch:      "amd64",
		},
	})
	return code, stdout.String(), stderr.String()
}

func TestTakesValueCoversEveryNonBoolFlagInTree(t *testing.T) {
	root, err := New(RunOptions{})
	require.NoError(t, err)
	allFlags := collectAllFlags(root)
	require.NotEmpty(t, allFlags)

	for _, f := range allFlags {
		_, isBool := f.(*urfavecli.BoolFlag)
		for _, name := range f.Names() {
			if name == "" || name == "help" || name == "h" || name == "version" || name == "v" {
				continue
			}
			longOrShort := "-" + name
			if len(name) > 1 {
				longOrShort = "--" + name
			}
			if !isBool {
				require.True(t, takesValue[longOrShort],
					"non-bool flag %q must be registered in takesValue (root_args.go)", longOrShort)
			} else {
				require.False(t, takesValue[longOrShort],
					"bool flag %q must NOT be registered in takesValue (root_args.go)", longOrShort)
			}
		}
	}
}

func TestEveryCommandAndSubcommandHelpUsageAndCompletionAudit(t *testing.T) {
	root, err := New(RunOptions{})
	require.NoError(t, err)
	paths := collectCommandPaths(root)
	require.GreaterOrEqual(t, len(paths), 30, "expected full command + subcommand tree")

	forbidden := []string{
		"--json",
		"--lae-compat",
		"LAE_FFMPEG_DIR",
		"onemoreffmpeg.result/v1",
		"onemoreffmpeg.error/v1",
	}

	for _, p := range paths {
		label := strings.Join(p, " ")
		if label == "" {
			label = "<root>"
		}

		t.Run("help/"+label, func(t *testing.T) {
			args := append(append([]string(nil), p...), "--help")
			code, out, errOut := runInternalCLI(t, args...)
			require.Equal(t, 0, code, "stderr=%s", errOut)
			require.NotEmpty(t, strings.TrimSpace(out))
			for _, bad := range forbidden {
				require.NotContains(t, out, bad, "command %q --help leaked removed token %q", label, bad)
			}
		})

		t.Run("usage/"+label, func(t *testing.T) {
			for _, flag := range []string{"--usage", "--in-detail-usage"} {
				args := append(append([]string(nil), p...), flag)
				code, out, errOut := runInternalCLI(t, args...)
				require.Equal(t, 0, code, "flag=%s stderr=%s", flag, errOut)
				require.NotEmpty(t, strings.TrimSpace(out))
				for _, bad := range forbidden {
					require.NotContains(t, out, bad, "command %q %s leaked removed token %q", label, flag, bad)
				}
			}
		})

		t.Run("completion/"+label, func(t *testing.T) {
			args := append(append([]string(nil), p...), "--", "--generate-shell-completion")
			code, out, errOut := runInternalCLI(t, args...)
			require.Equal(t, 0, code, "stderr=%s", errOut)
			for _, bad := range forbidden {
				require.NotContains(t, out, bad, "command %q completion leaked removed token %q", label, bad)
			}
		})
	}
}

func TestCompletionValueFlagNeverFallsThroughAndSinglePositionalNoRepeat(t *testing.T) {
	// 1. Free-text value flags must NOT fall through to subcommands or unrelated flags.
	freeTextCases := [][]string{
		{"detect", "--dir", "", "--generate-shell-completion"},
		{"download", "--dir", "", "--generate-shell-completion"},
		{"completion", "install", "--path", "", "--generate-shell-completion"},
		{"--proxy", "", "--generate-shell-completion"},
		{"--output-file", "", "--generate-shell-completion"},
	}
	for _, args := range freeTextCases {
		code, out, errOut := runInternalCLI(t, args...)
		require.Equal(t, 0, code, "args=%v stderr=%s", args, errOut)
		require.Empty(t, strings.TrimSpace(out),
			"free-text value flag %v must not fall through to subcommands/flags, got:\n%s", args, out)
	}

	// 2. Completion command tree must NOT suggest forbidden structured/network flags.
	for _, args := range [][]string{
		{"completion", "--", "--generate-shell-completion"},
		{"completion", "install", "--", "--generate-shell-completion"},
		{"completion", "bash", "--", "--generate-shell-completion"},
	} {
		code, out, errOut := runInternalCLI(t, args...)
		require.Equal(t, 0, code, "args=%v stderr=%s", args, errOut)
		require.NotContains(t, out, "--output-format:", "args=%v", args)
		require.NotContains(t, out, "--where:", "args=%v", args)
		require.NotContains(t, out, "--proxy:", "args=%v", args)
		require.NotContains(t, out, "--github-mirror:", "args=%v", args)
	}

	// 3. Single positional argument commands must NOT re-suggest the positional argument once provided.
	noRepeatCases := []struct {
		args       []string
		notContain string
	}{
		{[]string{"completion", "bash", "", "--generate-shell-completion"}, "zsh:"},
		{[]string{"completion", "install", "--shell", "bash", "", "--generate-shell-completion"}, "fish:"},
		{[]string{"capabilities", "list", "encoders", "", "--generate-shell-completion"}, "decoders:"},
		{[]string{"capabilities", "topic", "encoder=libx264", "", "--generate-shell-completion"}, "format=:"},
		{[]string{"capabilities", "options", "basic", "", "--generate-shell-completion"}, "full:"},
	}
	for _, tc := range noRepeatCases {
		code, out, errOut := runInternalCLI(t, tc.args...)
		require.Equal(t, 0, code, "args=%v stderr=%s", tc.args, errOut)
		require.NotContains(t, out, tc.notContain, "args=%v output=%s", tc.args, out)
	}

	// 4. Capabilities common-args with leading-dash FFmpeg option + --help / --usage works cleanly.
	for _, flag := range []string{"--help", "--usage"} {
		code, out, errOut := runInternalCLI(t, "capabilities", "common-args", "-bufsize", flag)
		require.Equal(t, 0, code, "flag=%s stderr=%s", flag, errOut)
		require.NotEmpty(t, strings.TrimSpace(out))
	}

	// 5. Removed legacy flags (--json, --lae-compat) are rejected with exit code 2 (OMF-E7001).
	for _, args := range [][]string{
		{"version", "--json"},
		{"env", "set", "--lae-compat"},
		{"install", "--lae-compat"},
		{"upgrade", "--lae-compat"},
		{"one-install", "--lae-compat"},
	} {
		code, _, errOut := runInternalCLI(t, args...)
		require.Equal(t, 2, code, "args=%v stderr=%s", args, errOut)
		require.Contains(t, errOut, "OMF-E7001", "args=%v stderr=%s", args, errOut)
	}
}
