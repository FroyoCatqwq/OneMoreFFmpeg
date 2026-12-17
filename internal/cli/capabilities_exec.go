package cli

import (
	"context"
	"strings"
	"time"

	apperrors "github.com/FroyoCatqwq/OneMoreFFmpeg/internal/core/errors"
	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/core/model"
	appcaps "github.com/FroyoCatqwq/OneMoreFFmpeg/internal/feature/capabilities"
	urfave "github.com/urfave/cli/v3"
)

func resolveCapabilitiesOptions(ctx context.Context, cmd *urfave.Command, commandLabel string) (appcaps.Options, error) {
	detectOptions, err := parseDetectOptionsInChain(cmd, false)
	if err != nil {
		return appcaps.Options{}, err
	}
	dir := stringFlagInChain(cmd, "dir")
	ffmpegPath := stringFlagInChain(cmd, "ffmpeg")
	id := stringFlagInChain(cmd, "installation-id")
	if err := rejectPathDiscoveryConflictInChain(cmd, dir, ffmpegPath); err != nil {
		return appcaps.Options{}, err
	}
	installation, _, err := selectTargetInstallation(ctx, cmd, detectOptions, commandLabel, dir, ffmpegPath, id, true)
	if err != nil {
		return appcaps.Options{}, err
	}
	cfg := configFrom(ctx)
	commandTimeout := detectOptions.ProbeTimeout
	if !isFlagSetInChain(cmd, "probe-timeout") {
		commandTimeout = 0
		if raw := strings.TrimSpace(cfg.Capabilities.ProbeTimeout); raw != "" {
			if parsed, pErr := time.ParseDuration(raw); pErr == nil && parsed > 0 {
				commandTimeout = parsed
			}
		}
	}
	cacheDir := stringFlagInChain(cmd, "cache-dir")
	if !isFlagSetInChain(cmd, "cache-dir") && cacheDir == "" {
		cacheDir = strings.TrimSpace(cfg.Cache.Dir)
	}
	noCache := boolFlagInChain(cmd, "no-cache")
	if !isFlagSetInChain(cmd, "no-cache") && !cfg.Cache.IsEnabled() {
		noCache = true
	}
	return appcaps.Options{
		Installation:   installation,
		Refresh:        boolFlagInChain(cmd, "refresh"),
		NoCache:        noCache,
		CacheDir:       cacheDir,
		CommandTimeout: commandTimeout,
	}, nil
}

func runCapabilitiesAll(ctx context.Context, cmd *urfave.Command, commandLabel string) error {
	opts, err := resolveCapabilitiesOptions(ctx, cmd, commandLabel)
	if err != nil {
		return err
	}
	opts.HelpTopic = "full"
	set, err := appcaps.New().Collect(ctx, opts)
	if err != nil {
		return err
	}
	if set.CacheHit {
		if verCmd, ok := set.Commands["-version"]; ok && verCmd.CommandLine != "" {
			logFFmpegCommand(ctx, "exec ffmpeg (cached)", verCmd.CommandLine)
		}
	}
	includeRaw := rawEnabled(cmd)
	if !includeRaw {
		set = set.StripRaw()
	}
	return writeResult(cmd, "capabilities", set, formatCapabilitiesAllHuman(set, includeRaw))
}

func runCapabilitiesList(ctx context.Context, cmd *urfave.Command, commandLabel, kind, match, flagsFilter string) error {
	if err := appcaps.ValidateFlagsFilter(kind, flagsFilter); err != nil {
		return err
	}
	opts, err := resolveCapabilitiesOptions(ctx, cmd, commandLabel)
	if err != nil {
		return err
	}
	list, err := appcaps.New().CollectList(ctx, opts, kind)
	if err != nil {
		return err
	}
	if list.CacheHit && list.CommandLine != "" {
		logFFmpegCommand(ctx, "exec ffmpeg (cached)", list.CommandLine)
	}
	list = appcaps.FilterList(list, match, flagsFilter)
	includeRaw := rawEnabled(cmd)
	human := formatCapabilitiesListHuman(list, includeRaw)
	if !includeRaw {
		list = list.StripRaw()
	}
	return writeResult(cmd, "capabilities", list, human)
}

func runCapabilitiesHelp(ctx context.Context, cmd *urfave.Command, commandLabel, topic, match string) error {
	opts, err := resolveCapabilitiesOptions(ctx, cmd, commandLabel)
	if err != nil {
		return err
	}
	helpData, err := appcaps.New().CollectHelp(ctx, opts, topic)
	if err != nil {
		return err
	}
	if helpData.CacheHit && helpData.CommandLine != "" {
		logFFmpegCommand(ctx, "exec ffmpeg (cached)", helpData.CommandLine)
	}
	helpData = appcaps.FilterHelpOptions(helpData, match)
	includeRaw := rawEnabled(cmd)
	if !includeRaw {
		helpData = helpData.StripRaw()
	}
	return writeResult(cmd, "capabilities", helpData, formatCapabilitiesHelpHuman(helpData, includeRaw))
}

func runCapabilitiesCommonArg(ctx context.Context, cmd *urfave.Command, commandLabel, rawArg, scopeTopic string) error {
	opts, err := resolveCapabilitiesOptions(ctx, cmd, commandLabel)
	if err != nil {
		return err
	}
	helpData, err := appcaps.New().CollectCommonArg(ctx, opts, rawArg, scopeTopic)
	if err != nil {
		return err
	}
	if helpData.CacheHit && helpData.CommandLine != "" {
		logFFmpegCommand(ctx, "exec ffmpeg (cached)", helpData.CommandLine)
	}
	includeRaw := rawEnabled(cmd)
	if !includeRaw {
		helpData = helpData.StripRaw()
	}
	return writeResult(cmd, "capabilities", helpData, formatCapabilitiesHelpHuman(helpData, includeRaw))
}

// rewriteCapabilitiesCommonArgs inserts `--` before single-dash FFmpeg argument
// queries passed to `capabilities common-args` (such as -bufsize, -crf, -c:v)
// while keeping CLI flags (such as --json, --help-topic, --dir) parsed normally.
func rewriteCapabilitiesCommonArgs(args []string) []string {
	if len(args) < 3 {
		return args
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
		return args
	}
	i = capIdx + 1
	subIdx := skipFlags()
	if subIdx < 0 {
		return args
	}
	switch args[subIdx] {
	case "common-args", "inspect", "expr", "batch", "check-args", "check", "topic", "help-topic":
	default:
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
		"--json", "-json",
		"--raw", "-raw",
		"--quiet", "-quiet",
		"--in-detail-usage", "-in-detail-usage", "--usage", "-usage",
		"--compact", "-compact",
		"--recursive", "--scan", "--include-removable", "--include-network",
		"--no-path", "--no-env", "--no-common", "--no-validate",
		"--refresh", "--no-cache",
		"--all", "--fail-fast", "--static-only",
	)
}

func requireUsableInstallation(installation model.Installation) (model.Installation, error) {
	if installation.Status == "unusable" || installation.Status == "unknown" {
		return model.Installation{}, apperrors.New(apperrors.E1004, "installation is not validated")
	}
	return installation, nil
}
