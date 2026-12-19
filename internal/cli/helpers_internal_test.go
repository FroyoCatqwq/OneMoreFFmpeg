package cli

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
	urfave "github.com/urfave/cli/v3"

	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/core/buildinfo"
	apperrors "github.com/FroyoCatqwq/OneMoreFFmpeg/internal/core/errors"
	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/core/model"
)

func TestSanitizePanicDropsValue(t *testing.T) {
	secret := "ghp_supersecrettoken"
	got := sanitizePanic(secret)
	require.False(t, strings.Contains(got, secret))
	require.Contains(t, got, "string")
}

func TestWarnToStderrUsesInjectedWriter(t *testing.T) {
	var buf strings.Builder
	ctx := withStderr(t.Context(), &buf)
	warnToStderr(ctx)("degraded")
	require.Contains(t, buf.String(), "warning: degraded")
}

func TestHasHelpFlag(t *testing.T) {
	require.True(t, hasHelpFlag([]string{"--output-format", "json", "--help"}))
	require.True(t, hasHelpFlag([]string{"provider", "-h"}))
	require.True(t, hasHelpFlag([]string{"--help-topic", "--help"}), "help flag after value flag must trigger help")
	require.True(t, hasHelpFlag([]string{"preflight", "--scope", "hardware", "--input", "--help"}))
	require.False(t, hasHelpFlag([]string{"--help-topic=--help"}), "explicit equals value must not trigger help")
	require.False(t, hasHelpFlag([]string{"--", "--help"}), "args after -- are not flags")
}

func TestHasHelpSubcommand(t *testing.T) {
	require.True(t, hasHelpSubcommand([]string{"one-more-ffmpeg", "--output-format", "json", "help"}))
	require.True(t, hasHelpSubcommand([]string{"one-more-ffmpeg", "--output-format", "json", "help", "version"}))
	require.False(t, hasHelpSubcommand([]string{"one-more-ffmpeg", "--dir", "help", "detect"}), "flag value must not count")
	require.False(t, hasHelpSubcommand([]string{"one-more-ffmpeg", "--", "help"}), "after -- is not a command")
	require.False(t, hasHelpSubcommand([]string{"one-more-ffmpeg", "version"}))
	// Nested built-in help commands on parent commands must be detected too.
	for _, parent := range []string{"provider", "env", "journal", "release"} {
		require.True(t, hasHelpSubcommand([]string{"one-more-ffmpeg", "--output-format", "json", parent, "help"}), parent)
	}
	require.True(t, hasHelpSubcommand([]string{"one-more-ffmpeg", "--output-format", "json", "env", "set", "help"}))
	require.False(t, hasHelpSubcommand([]string{"one-more-ffmpeg", "--dir", "help", "detect"}), "flag value is not a command")
}

func TestHasInDetailUsageStopsAtSeparator(t *testing.T) {
	require.False(t, hasInDetailUsage([]string{"--", "--in-detail-usage"}))
	require.True(t, hasInDetailUsage([]string{"version", "--in-detail-usage"}))
	require.True(t, hasInDetailUsage([]string{"preflight", "--scope", "hardware", "--input", "--usage"}))
	require.False(t, hasInDetailUsage([]string{"preflight", "--input=--usage"}))
}

func TestErrorObjectDegradesOffContractEnvelope(t *testing.T) {
	long := strings.Repeat("x", 600)
	obj := errorObject(apperrors.New(apperrors.E7001, long))
	require.Equal(t, model.ErrorSchema, obj.Schema)
	require.Equal(t, string(apperrors.E9001), obj.Code)
	require.NotContains(t, obj.Message, long)
	require.Equal(t, map[string]any{}, obj.Details)
	require.Empty(t, obj.Cause)
}

func TestTakesValueHasCompleteSet(t *testing.T) {
	for _, name := range []string{"--dir", "--roots", "--max-depth", "--max-files", "--timeout", "--probe-timeout", "--log-level"} {
		require.True(t, takesValue[name], name)
	}
}

// TestDynamicTakesValueMatchesLiveCommandTree dynamically walks the live CLI
// command tree and asserts that EVERY value-taking flag (and its aliases) is
// registered in root_args.go's takesValue map so pre-parse flag scanners never
// misinterpret a flag value as --usage or --output-format.
func TestDynamicTakesValueMatchesLiveCommandTree(t *testing.T) {
	root, err := New(RunOptions{Version: buildinfo.Info{Version: "test"}})
	require.NoError(t, err)

	var missing []string
	var walk func(cmd *urfave.Command, path string)
	walk = func(cmd *urfave.Command, path string) {
		for _, f := range cmd.Flags {
			if _, isBool := f.(*urfave.BoolFlag); isBool {
				continue
			}
			for _, name := range f.Names() {
				token := "--" + name
				if len(name) == 1 {
					token = "-" + name
				}
				if !takesValue[token] {
					missing = append(missing, path+" "+token)
				}
			}
		}
		for _, sub := range cmd.Commands {
			if sub == nil || sub.Name == "help" {
				continue
			}
			walk(sub, path+" "+sub.Name)
		}
	}
	walk(root, root.Name)
	require.Empty(t, missing, "value-taking flags missing from root_args.go takesValue map")
}
