package cli

import (
	"context"
	"fmt"
	"strings"

	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/cli/render"
	apperrors "github.com/FroyoCatqwq/OneMoreFFmpeg/internal/core/errors"
	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/engine"
	appcaps "github.com/FroyoCatqwq/OneMoreFFmpeg/internal/feature/capabilities"
	urfave "github.com/urfave/cli/v3"
)

func resolveCapabilitiesRequest(ctx context.Context, cmd *urfave.Command, commandLabel string) (engine.CapabilitiesRequest, error) {
	detectOptions, err := parseDetectOptionsInChain(cmd, false)
	if err != nil {
		return engine.CapabilitiesRequest{}, err
	}
	noCache := boolFlagInChain(cmd, "no-cache")
	refresh := boolFlagInChain(cmd, "refresh")
	cacheDir := strings.TrimSpace(stringFlagInChain(cmd, "cache-dir"))
	detectOptions.NoCache = noCache || refresh
	detectOptions.WriteCache = !detectOptions.NoCache
	if cacheDir != "" {
		detectOptions.CacheDir = cacheDir
	}
	dir := stringFlagInChain(cmd, "dir")
	ffmpegPath := stringFlagInChain(cmd, "ffmpeg")
	id := stringFlagInChain(cmd, "installation-id")
	if err := rejectPathDiscoveryConflictInChain(cmd, dir, ffmpegPath); err != nil {
		return engine.CapabilitiesRequest{}, err
	}
	installation, _, err := selectTargetInstallation(ctx, cmd, detectOptions, commandLabel, dir, ffmpegPath, id, true)
	if err != nil {
		return engine.CapabilitiesRequest{}, err
	}
	commandTimeout := detectOptions.ProbeTimeout
	if !isFlagSetInChain(cmd, "probe-timeout") {
		commandTimeout = 0
	}
	return engine.CapabilitiesRequest{
		Installation:   &installation,
		Refresh:        refresh,
		NoCache:        noCache,
		CacheDir:       cacheDir,
		CommandTimeout: commandTimeout,
		IncludeRaw:     rawEnabled(cmd),
	}, nil
}

func runCapabilitiesAll(ctx context.Context, cmd *urfave.Command, commandLabel string) error {
	req, err := resolveCapabilitiesRequest(ctx, cmd, commandLabel)
	if err != nil {
		return err
	}
	set, err := engineFrom(ctx).CapabilitiesAll(ctx, req)
	if err != nil {
		return err
	}
	if set.CacheHit {
		if verCmd, ok := set.Commands["-version"]; ok && verCmd.CommandLine != "" {
			logFFmpegCommand(ctx, "exec ffmpeg (cached)", verCmd.CommandLine)
		}
	}
	return writeResult(cmd, "capabilities", set, render.CapabilitiesAll(set, req.IncludeRaw))
}

func runCapabilitiesProfile(ctx context.Context, cmd *urfave.Command, commandLabel string) error {
	req, err := resolveCapabilitiesRequest(ctx, cmd, commandLabel)
	if err != nil {
		return err
	}
	profile, err := engineFrom(ctx).CapabilitiesProfile(ctx, req)
	if err != nil {
		return err
	}
	return writeResult(cmd, "capabilities", profile, render.CapabilitiesProfile(profile))
}

func runCapabilitiesList(ctx context.Context, cmd *urfave.Command, commandLabel, kind, match, flagsFilter string) error {
	if err := appcaps.ValidateFlagsFilter(kind, flagsFilter); err != nil {
		return err
	}
	base, err := resolveCapabilitiesRequest(ctx, cmd, commandLabel)
	if err != nil {
		return err
	}
	includeRaw := base.IncludeRaw
	base.IncludeRaw = true
	list, err := engineFrom(ctx).CapabilitiesList(ctx, engine.CapabilitiesListRequest{
		Base:        base,
		Kind:        kind,
		Match:       match,
		FlagsFilter: flagsFilter,
	})
	if err != nil {
		return err
	}
	if list.CacheHit && list.CommandLine != "" {
		logFFmpegCommand(ctx, "exec ffmpeg (cached)", list.CommandLine)
	}
	human := render.CapabilitiesList(list, includeRaw)
	if !includeRaw {
		list = list.StripRaw()
	}
	return writeResult(cmd, "capabilities", list, human)
}

func runCapabilitiesHelp(ctx context.Context, cmd *urfave.Command, commandLabel, topic, match string) error {
	base, err := resolveCapabilitiesRequest(ctx, cmd, commandLabel)
	if err != nil {
		return err
	}
	helpData, err := engineFrom(ctx).CapabilitiesHelp(ctx, engine.CapabilitiesHelpRequest{
		Base:  base,
		Topic: topic,
		Match: match,
	})
	if err != nil {
		return err
	}
	if helpData.CacheHit && helpData.CommandLine != "" {
		logFFmpegCommand(ctx, "exec ffmpeg (cached)", helpData.CommandLine)
	}
	return writeResult(cmd, "capabilities", helpData, render.CapabilitiesHelp(helpData, base.IncludeRaw))
}

func runCapabilitiesCommonArg(ctx context.Context, cmd *urfave.Command, commandLabel, rawArg, scopeTopic string) error {
	base, err := resolveCapabilitiesRequest(ctx, cmd, commandLabel)
	if err != nil {
		return err
	}
	helpData, err := engineFrom(ctx).CapabilitiesCommonArg(ctx, engine.CapabilitiesCommonArgRequest{
		Base:       base,
		RawArg:     rawArg,
		ScopeTopic: scopeTopic,
	})
	if err != nil {
		return err
	}
	if helpData.CacheHit && helpData.CommandLine != "" {
		logFFmpegCommand(ctx, "exec ffmpeg (cached)", helpData.CommandLine)
	}
	return writeResult(cmd, "capabilities", helpData, render.CapabilitiesHelp(helpData, base.IncludeRaw))
}

var misplacedOMFGlobalFlagsAfterDashDash = map[string]bool{
	"--output-format": true,
	"--detail":        true,
	"--where":         true,
	"--limit":         true,
	"--cursor":        true,
	"--output-file":   true,
	"--no-cache":      true,
	"--raw":           true,
	"--compact":       true,
	"--log-level":     true,
	"--quiet":         true,
}

func findCapabilitiesDashDashSubcommand(args []string) (int, bool) {
	if len(args) < 3 {
		return -1, false
	}
	i := 1
	skipFlags := func() int {
		for i < len(args) {
			arg := args[i]
			if arg == "--" {
				return -1
			}
			if !strings.HasPrefix(arg, "-") {
				return i
			}
			name, _, hasEquals := strings.Cut(arg, "=")
			i++
			if takesValue[name] && !hasEquals && i < len(args) {
				i++
			}
		}
		return -1
	}

	capIdx := skipFlags()
	if capIdx < 0 || args[capIdx] != "capabilities" {
		return -1, false
	}
	i = capIdx + 1
	subIdx := skipFlags()
	if subIdx < 0 {
		return -1, false
	}
	switch args[subIdx] {
	case "common-args", "inspect", "expr", "batch", "check-args", "check", "topic", "help-topic":
		return subIdx, true
	default:
		return -1, false
	}
}

// rejectMisplacedOMFFlagsAfterDashDash catches OMF-exclusive double-dash global
// flags placed after an explicit `--` on raw pre-rewrite argv before
// rewriteCapabilitiesCommonArgs inserts its own `--`.
func rejectMisplacedOMFFlagsAfterDashDash(args []string) error {
	subIdx, ok := findCapabilitiesDashDashSubcommand(args)
	if !ok {
		return nil
	}
	subName := args[subIdx]
	tail := args[subIdx+1:]
	ddIdx := -1
	for idx := 0; idx < len(tail); idx++ {
		arg := tail[idx]
		if arg == "--" {
			ddIdx = idx
			break
		}
		name, _, hasEquals := strings.Cut(arg, "=")
		if strings.HasPrefix(name, "--") && shouldSkipFlagValue(tail, idx, name, hasEquals) {
			idx++
		}
	}
	if ddIdx < 0 {
		return nil
	}
	for _, tok := range tail[ddIdx+1:] {
		if !strings.HasPrefix(tok, "--") || len(tok) <= 2 {
			continue
		}
		flagName, _, _ := strings.Cut(tok, "=")
		if misplacedOMFGlobalFlagsAfterDashDash[flagName] {
			return apperrors.New(apperrors.E7001,
				fmt.Sprintf("OneMoreFFmpeg flag %q was placed after `--` and would be treated as an FFmpeg argument", flagName)).
				WithDetails(map[string]any{
					"flag":       flagName,
					"subcommand": subName,
					"example":    fmt.Sprintf("one-more-ffmpeg capabilities %s %s ... -- <ffmpeg-args>", subName, flagName),
				})
		}
	}
	return nil
}

// rewriteCapabilitiesCommonArgs inserts `--` before single-dash FFmpeg argument
// queries passed to `capabilities common-args` (such as -bufsize, -crf, -c:v)
// while keeping CLI flags (such as --json, --help-topic, --dir) parsed normally.
func rewriteCapabilitiesCommonArgs(args []string) []string {
	subIdx, ok := findCapabilitiesDashDashSubcommand(args)
	if !ok {
		return args
	}

	flagsPart := make([]string, 0)
	posPart := make([]string, 0)
	tail := args[subIdx+1:]
	for idx := 0; idx < len(tail); idx++ {
		arg := tail[idx]
		if arg == "--" {
			posPart = append(posPart, tail[idx+1:]...)
			break
		}
		name, _, hasEquals := strings.Cut(arg, "=")
		switch {
		case isCommonArgsCLIFlag(arg, name):
			flagsPart = append(flagsPart, arg)
			if strings.HasPrefix(name, "--") && shouldSkipFlagValue(tail, idx, name, hasEquals) {
				idx++
				flagsPart = append(flagsPart, tail[idx])
			}
		case strings.HasPrefix(arg, "--") && len(arg) > 2:
			flagsPart = append(flagsPart, arg)
		default:
			posPart = append(posPart, arg)
		}
	}

	out := make([]string, 0, subIdx+1+len(flagsPart)+1+len(posPart))
	out = append(out, args[:subIdx+1]...)
	out = append(out, flagsPart...)
	if len(posPart) > 0 {
		out = append(out, "--")
		out = append(out, posPart...)
	}
	return out
}

func isCommonArgsCLIFlag(arg, name string) bool {
	if name == "--help" || name == "-h" || name == "-help" {
		return true
	}
	if strings.HasPrefix(name, "--") && takesValue[name] {
		return true
	}
	return matchesBoolFlag(arg,
		"--raw", "-raw",
		"--quiet", "-quiet",
		"--in-detail-usage", "-in-detail-usage", "--usage", "-usage",
		"--compact", "-compact",
		"--recursive", "--scan", "--include-removable", "--include-network",
		"--no-path", "--no-env", "--no-common", "--no-managed", "--isolated", "--no-validate",
		"--refresh", "--no-cache",
		"--all", "--fail-fast", "--count-only", "--static-only", "--verify-decode",
	)
}
