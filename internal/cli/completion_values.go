package cli

import (
	"context"
	"fmt"
	"strings"

	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/app"
	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/cli/compcatalog"
	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/core/contractv2"
	appcaps "github.com/FroyoCatqwq/OneMoreFFmpeg/internal/feature/capabilities"
	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/feature/provider/martinriedl"
	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/feature/provider/official"
	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/infra/paths"
	"github.com/samber/lo"
	urfave "github.com/urfave/cli/v3"
)

func completeKnownFlagValues(ctx context.Context, cmd *urfave.Command, flagName, inlinePrefix, prefix string) bool {
	_ = ctx
	cmdName := ""
	if cmd != nil {
		cmdName = cmd.Name
	}

	if items, ok := compcatalog.StaticFlagValues[flagName]; ok {
		printCompletionItemsWithInline(cmd, inlinePrefix, prefix, items)
		return true
	}

	switch flagName {
	case "--where":
		return completeWhereFlagValues(cmd, inlinePrefix, prefix)
	case "--provider":
		completeProviderFlagValues(cmd, cmdName, inlinePrefix, prefix)
		return true
	case "--target":
		completeTargetFlagValues(cmd, cmdName, inlinePrefix, prefix)
		return true
	case "--scope":
		completeScopeFlagValues(cmd, cmdName, inlinePrefix, prefix)
		return true
	case "--codec", "--codecs", "--encoder":
		items := append([][2]string(nil), compcatalog.CodecItems...)
		if flagName != "--codec" {
			items = append([][2]string{{"all", "probe all declared non-experimental encoders"}}, items...)
		}
		printCompletionItemsWithInline(cmd, inlinePrefix, prefix, items)
		return true
	case "--only", "--list":
		items := lo.Map(appcaps.CapabilityKinds(), func(k string, _ int) [2]string {
			return [2]string{k, "capability list: " + k}
		})
		if flagName == "--list" {
			items = append(items,
				[2]string{"encoders,decoders", "batch query encoders and decoders"},
				[2]string{"formats,muxers,demuxers", "batch query container formats"},
			)
		}
		printCompletionItemsWithInline(cmd, inlinePrefix, prefix, items)
		return true
	case "--installation-id":
		printManagedInstallationIDCompletions(cmd, inlinePrefix, prefix)
		return true
	case "--flags":
		printCompletionItemsWithInline(cmd, inlinePrefix, prefix, compcatalog.FlagsForCommand(cmdName))
		return true
	default:
		return false
	}
}

func completeWhereFlagValues(cmd *urfave.Command, inlinePrefix, prefix string) bool {
	cmdKey := completionCommandKey(cmd)
	guide, ok := contractv2.WhereFieldGuide(cmdKey)
	if !ok {
		return false
	}
	items := make([][2]string, 0, len(guide.Examples)+len(guide.Fields)+len(guide.DocFields))
	items = append(items, lo.Map(guide.Examples, func(ex string, _ int) [2]string {
		return [2]string{ex, "example expr filter for " + cmdKey}
	})...)
	items = append(items, lo.Map(guide.Fields, func(f string, _ int) [2]string {
		return [2]string{f, "item field for " + cmdKey}
	})...)
	items = append(items, lo.Map(guide.DocFields, func(df string, _ int) [2]string {
		return [2]string{df, "full JSON document field for " + cmdKey}
	})...)
	printCompletionItemsWithInline(cmd, inlinePrefix, prefix, items)
	return true
}

func completeProviderFlagValues(cmd *urfave.Command, cmdName, inlinePrefix, prefix string) {
	hostScoped := isHostScopedInstallCmd(cmdName)
	var items [][2]string
	if !hostScoped || app.ValidateHostProvider(official.ProviderID) == nil {
		items = append(items, [2]string{official.ProviderID, "official FFmpeg-Builds provider (Windows/Linux default)"})
	}
	if !hostScoped || app.ValidateHostProvider(martinriedl.ProviderID) == nil {
		items = append(items, [2]string{martinriedl.ProviderID, "Martin Riedl static builds (macOS default, optional on Linux with --allow-nonfree)"})
	}
	if custom, err := loadCustomProviders(); err == nil {
		for _, entry := range custom {
			items = append(items, [2]string{entry.ID, "custom provider (" + entry.URL + ")"})
		}
	}
	printCompletionItemsWithInline(cmd, inlinePrefix, prefix, items)
}

func completeTargetFlagValues(cmd *urfave.Command, cmdName, inlinePrefix, prefix string) {
	allTargets := [][2]string{
		{"win64", "Windows x86_64"},
		{"linux64", "Linux x86_64"},
		{"linuxarm64", "Linux ARM64 (aarch64)"},
		{"macos-arm64", "macOS 14+ Apple Silicon (arm64, martin-riedl)"},
	}
	if isHostScopedInstallCmd(cmdName) {
		if hostTarget, err := app.HostInstallTarget(); err == nil {
			filtered := lo.Filter(allTargets, func(item [2]string, _ int) bool {
				return item[0] == hostTarget
			})
			if len(filtered) > 0 {
				allTargets = filtered
			}
		}
	}
	printCompletionItemsWithInline(cmd, inlinePrefix, prefix, allTargets)
}

func completeScopeFlagValues(cmd *urfave.Command, cmdName, inlinePrefix, prefix string) {
	switch cmdName {
	case "options", "common":
		printCompletionItemsWithInline(cmd, inlinePrefix, prefix, [][2]string{
			{"basic", "basic FFmpeg CLI options (-h)"},
			{"long", "common and advanced FFmpeg CLI options (-h long)"},
			{"full", "all CLI options and component AVOptions (-h full)"},
		})
	case "preflight":
		printCompletionItemsWithInline(cmd, inlinePrefix, prefix, [][2]string{
			{"auto", "default: hardware targets + common software baseline encoders"},
			{"hardware", "all FFmpeg-declared hardware hwaccels and hardware encoders"},
			{"all", "all declared non-experimental encoders (video/audio/image/subtitle) + hwaccels"},
		})
	default:
		printCompletionItemsWithInline(cmd, inlinePrefix, prefix, [][2]string{
			{"user", "current user environment/PATH (default)"},
			{"system", "system-wide environment/PATH (requires elevation)"},
		})
	}
}

func isHostScopedInstallCmd(cmdName string) bool {
	switch cmdName {
	case "install", "one-key-install-ffmpeg", "one-install", "one-key-install", "upgrade":
		return true
	default:
		return false
	}
}

func printManagedInstallationIDCompletions(cmd *urfave.Command, inlinePrefix, prefix string) {
	dataRoot, err := paths.DataRoot()
	if err != nil {
		return
	}
	managed, err := app.ListManagedInstallations(dataRoot)
	if err != nil {
		return
	}
	if strings.HasPrefix(prefix, "-") {
		prefix = ""
	}
	seen := map[string]bool{}
	var items [][2]string
	for _, m := range managed {
		desc := fmt.Sprintf("%s/%s", emptyAs(m.Provider, "managed"), emptyAs(m.ReleaseTag, "-"))
		if m.IsCurrent {
			desc += " (current)"
		}
		for _, id := range []string{m.DetectID, m.InstallationID} {
			if id != "" && !seen[id] {
				seen[id] = true
				items = append(items, [2]string{id, desc})
			}
		}
	}
	printCompletionItemsWithInline(cmd, inlinePrefix, prefix, items)
}

func completionCommandKey(cmd *urfave.Command) string {
	if cmd == nil {
		return ""
	}
	lineage := cmd.Lineage()
	parts := make([]string, 0, len(lineage))
	for i := len(lineage) - 1; i >= 0; i-- {
		node := lineage[i]
		if node == nil || node == cmd.Root() {
			continue
		}
		if node.Name != "" {
			parts = append(parts, node.Name)
		}
	}
	if len(parts) == 0 {
		return cmd.Name
	}
	return strings.Join(parts, " ")
}
