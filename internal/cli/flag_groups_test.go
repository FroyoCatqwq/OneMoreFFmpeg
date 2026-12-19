package cli_test

import (
	"slices"
	"testing"

	appcli "github.com/FroyoCatqwq/OneMoreFFmpeg/internal/cli"
	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/core/buildinfo"
	"github.com/stretchr/testify/require"
	urfave "github.com/urfave/cli/v3"
)

func TestFlagSetDeduplicationAndExclusion(t *testing.T) {
	flags := appcli.NewFlagSet(
		appcli.TargetSelectFlags("target id"),
		appcli.TargetSelectFlags("duplicate group"),
		appcli.CacheControlFlags(),
	).Exclude("ffmpeg").Build()

	var names []string
	for _, f := range flags {
		names = append(names, f.Names()[0])
	}
	require.Equal(t, []string{"dir", "installation-id", "probe-timeout", "cache-dir", "refresh"}, names)
}

func TestNoSubcommandShadowsGlobalFlags(t *testing.T) {
	root, err := appcli.New(appcli.RunOptions{Version: buildinfo.Info{Version: "test"}})
	require.NoError(t, err)

	globals := make(map[string]struct{}, len(root.Flags))
	for _, f := range root.Flags {
		for _, n := range f.Names() {
			globals[n] = struct{}{}
		}
	}

	var walk func(cmd *urfave.Command, path string)
	walk = func(cmd *urfave.Command, path string) {
		for _, sub := range cmd.Commands {
			if sub == nil || sub.Name == "help" {
				continue
			}
			cur := sub.Name
			if path != "" {
				cur = path + " " + sub.Name
			}
			for _, f := range sub.Flags {
				for _, n := range f.Names() {
					_, shadowed := globals[n]
					require.False(t, shadowed, "command %q redundantly redeclares global flag --%s", cur, n)
				}
			}
			walk(sub, cur)
		}
	}
	walk(root, "")
}

func TestDeepScanFlagsExclusiveToDetect(t *testing.T) {
	root, err := appcli.New(appcli.RunOptions{Version: buildinfo.Info{Version: "test"}})
	require.NoError(t, err)

	deepScan := []string{
		"recursive", "scan", "roots", "max-depth", "max-files",
		"include-removable", "include-network", "no-validate",
	}

	findCmd := func(name string) *urfave.Command {
		for _, sub := range root.Commands {
			if sub != nil && sub.Name == name {
				return sub
			}
		}
		return nil
	}

	flagNames := func(cmd *urfave.Command) []string {
		var out []string
		for _, f := range cmd.Flags {
			out = append(out, f.Names()...)
		}
		return out
	}

	detectCmd := findCmd("detect")
	require.NotNil(t, detectCmd)
	detectNames := flagNames(detectCmd)
	for _, want := range deepScan {
		require.True(t, slices.Contains(detectNames, want), "detect missing deep-scan flag --%s", want)
	}

	for _, name := range []string{"validate", "capabilities", "preflight"} {
		cmd := findCmd(name)
		require.NotNil(t, cmd)
		names := flagNames(cmd)
		for _, banned := range deepScan {
			require.False(t, slices.Contains(names, banned), "%s should not expose deep-scan flag --%s", name, banned)
		}
	}
}
