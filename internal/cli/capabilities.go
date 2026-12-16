package cli

import (
	"context"
	"fmt"
	"strings"

	urfave "github.com/urfave/cli/v3"

	apperrors "github.com/FroyoCatqwq/OneMoreFFmpeg/internal/core/errors"
	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/core/model"
	appcaps "github.com/FroyoCatqwq/OneMoreFFmpeg/internal/feature/capabilities"
)

func capabilitiesBaseFlags() []urfave.Flag {
	flags := make([]urfave.Flag, 0, len(detectionFlags())+6)
	for _, flag := range detectionFlags() {
		// capabilities always validates, so advertising --no-validate would
		// only lead users into an E7001 error.
		if flagName(flag) == "no-validate" {
			continue
		}
		flags = append(flags, flag)
	}
	return append(flags,
		&urfave.StringFlag{Name: "ffmpeg", Usage: "explicit ffmpeg executable path (alternative to --dir)"},
		&urfave.StringFlag{Name: "installation-id", Usage: "capabilities target installation id"},
		&urfave.StringFlag{Name: "cache-dir", Usage: "capability cache directory"},
		&urfave.BoolFlag{Name: "refresh", Usage: "ignore existing capability cache"},
		&urfave.BoolFlag{Name: "no-cache", Usage: "do not read or write capability cache"},
	)
}

func capabilitiesRootFlags() []urfave.Flag {
	flags := capabilitiesBaseFlags()
	return append(flags,
		&urfave.StringFlag{Name: "help-topic", Usage: "query only one FFmpeg help topic: basic|common|long|full|formats|format=<name>|decoder=<name>|encoder=<name>|filter=<name>|muxer=<name>|demuxer=<name>|bsf=<name>|protocol=<name>|common-args=-<arg>|common-args=[-<arg1>|-<arg2>]"},
		&urfave.StringFlag{Name: "only", Usage: "run and output only one list: " + strings.Join(appcaps.CapabilityKinds(), "|")},
		&urfave.StringFlag{Name: "match", Usage: "filter list entries or help options by case-insensitive substring"},
		&urfave.StringFlag{Name: "flags", Usage: "filter list entries by readable flag text (case-insensitive, e.g. video, hardware, timeline) or FFmpeg flag code"},
	)
}

func capabilitiesListFlags() []urfave.Flag {
	flags := capabilitiesBaseFlags()
	return append(flags,
		&urfave.StringFlag{Name: "match", Usage: "filter entries by case-insensitive substring (name or description)"},
		&urfave.StringFlag{Name: "flags", Usage: "filter entries by readable flag text (case-insensitive, e.g. video, hardware, timeline) or FFmpeg flag code"},
	)
}

func capabilitiesTopicFlags() []urfave.Flag {
	flags := capabilitiesBaseFlags()
	return append(flags,
		&urfave.StringFlag{Name: "topic", Usage: "help topic: basic|common|long|full|formats|format=<name>|decoder=<name>|encoder=<name>|filter=<name>|muxer=<name>|demuxer=<name>|bsf=<name>|protocol=<name>|common-args=-<arg>|common-args=[-<arg1>|-<arg2>]"},
		&urfave.StringFlag{Name: "match", Usage: "filter parsed options by case-insensitive substring (section, name, type, flags, description, or enum values)"},
	)
}

func capabilitiesOptionsFlags() []urfave.Flag {
	flags := capabilitiesBaseFlags()
	return append(flags,
		&urfave.StringFlag{Name: "scope", Usage: "common option scope: basic|long|full (default: long)"},
		&urfave.StringFlag{Name: "match", Usage: "filter parsed options by case-insensitive substring (section, name, type, flags, description, or enum values)"},
	)
}

func capabilitiesCommonArgsFlags() []urfave.Flag {
	flags := capabilitiesBaseFlags()
	return append(flags,
		&urfave.StringFlag{Name: "help-topic", Aliases: []string{"topic"}, Usage: "limit parameter lookup to a specific FFmpeg help topic (e.g. encoder=libx264, format=mp4, formats, long, full)"},
	)
}

func flagName(flag urfave.Flag) string {
	switch typed := flag.(type) {
	case *urfave.StringFlag:
		return typed.Name
	case *urfave.BoolFlag:
		return typed.Name
	case *urfave.IntFlag:
		return typed.Name
	}
	return ""
}

func capabilitiesCommand() *urfave.Command {
	subcommands := []*urfave.Command{
		capabilitiesAllCommand(),
		capabilitiesListCommand(),
		capabilitiesTopicCommand(),
		capabilitiesOptionsCommand(),
		capabilitiesCommonArgsCommand(),
		capabilitiesInspectCommand(),
		capabilitiesBatchCommand(),
		capabilitiesCheckArgsCommand(),
		capabilitiesKindShortcutCommand("encoders", nil, "list supported encoders"),
		capabilitiesKindShortcutCommand("decoders", nil, "list supported decoders"),
		capabilitiesKindShortcutCommand("codecs", nil, "list supported codecs"),
		capabilitiesKindShortcutCommand("filters", nil, "list supported filters"),
		capabilitiesKindShortcutCommand("formats", nil, "list supported file formats (muxers and demuxers)"),
		capabilitiesKindShortcutCommand("muxers", nil, "list supported muxers"),
		capabilitiesKindShortcutCommand("demuxers", nil, "list supported demuxers"),
		capabilitiesKindShortcutCommand("devices", nil, "list supported devices"),
		capabilitiesKindShortcutCommand("hwaccels", nil, "list supported hardware acceleration methods"),
		capabilitiesKindShortcutCommand("protocols", nil, "list supported protocols"),
		capabilitiesKindShortcutCommand("bsfs", nil, "list supported bitstream filters"),
		capabilitiesKindShortcutCommand("pix-fmts", []string{"pixel-formats", "pixel_formats"}, "list supported pixel formats"),
		capabilitiesKindShortcutCommand("layouts", []string{"channel-layouts", "channel_layouts"}, "list supported channel layouts"),
		capabilitiesKindShortcutCommand("sample-fmts", []string{"sample-formats", "sample_formats"}, "list supported sample formats"),
		capabilitiesKindShortcutCommand("buildconf", nil, "list FFmpeg build configuration flags"),
	}
	return &urfave.Command{
		Name:     "capabilities",
		Usage:    "query FFmpeg capabilities from a detected or specified installation",
		Flags:    capabilitiesRootFlags(),
		Commands: subcommands,
		Action: func(ctx context.Context, cmd *urfave.Command) error {
			if err := rejectExtraArgs(cmd); err != nil {
				return err
			}
			only := strings.TrimSpace(cmd.String("only"))
			hasHelpTopic := cmd.IsSet("help-topic")
			topic := strings.TrimSpace(cmd.String("help-topic"))
			if only != "" && hasHelpTopic {
				return apperrors.New(apperrors.E1001,
					"--only cannot be combined with --help-topic").WithDetails(map[string]any{"only": only})
			}
			if hasHelpTopic {
				if strings.TrimSpace(cmd.String("flags")) != "" {
					return apperrors.New(apperrors.E7001, "--flags is only supported for capability lists, not --help-topic")
				}
				if err := appcaps.ValidateHelpTopic(topic); err != nil {
					return err
				}
				return runCapabilitiesHelp(ctx, cmd, "capabilities --help-topic "+topic, topic, cmd.String("match"))
			}
			if only != "" {
				canonical, ok := appcaps.ResolveCapabilityKind(only)
				if !ok {
					return apperrors.New(apperrors.E7005, "unsupported capability kind").
						WithDetails(map[string]any{"kind": only, "allowed": appcaps.CapabilityKinds()})
				}
				return runCapabilitiesList(ctx, cmd, "capabilities --only "+canonical, canonical, cmd.String("match"), cmd.String("flags"))
			}
			if strings.TrimSpace(cmd.String("match")) != "" || strings.TrimSpace(cmd.String("flags")) != "" {
				return apperrors.New(apperrors.E7001, "--match and --flags require --only, --help-topic, or a capability subcommand")
			}
			return runCapabilitiesAll(ctx, cmd, "capabilities")
		},
	}
}

func capabilitiesAllCommand() *urfave.Command {
	return &urfave.Command{
		Name:  "all",
		Usage: "run all FFmpeg capability probes",
		Flags: capabilitiesBaseFlags(),
		Action: func(ctx context.Context, cmd *urfave.Command) error {
			if err := rejectExtraArgs(cmd); err != nil {
				return err
			}
			return runCapabilitiesAll(ctx, cmd, "capabilities all")
		},
	}
}

func capabilitiesListCommand() *urfave.Command {
	return &urfave.Command{
		Name:      "list",
		Usage:     "query one capability list: " + strings.Join(appcaps.CapabilityKinds(), "|"),
		ArgsUsage: "<kind>",
		Flags:     capabilitiesListFlags(),
		ShellComplete: func(ctx context.Context, cmd *urfave.Command) {
			_, last := completionLastArgsCtx(ctx, cmd)
			if strings.HasPrefix(last, "-") {
				state, _ := completionStateFrom(ctx)
				printCommandFlagsCompletion(cmd, last, state.usedFlags)
				return
			}
			for _, kind := range appcaps.CapabilityKinds() {
				if last == "" || strings.HasPrefix(kind, last) {
					_, _ = fmt.Fprintln(writerFor(cmd), kind)
				}
			}
		},
		Action: func(ctx context.Context, cmd *urfave.Command) error {
			if cmd.NArg() != 1 {
				return apperrors.New(apperrors.E7001, "expected exactly one capability kind argument").
					WithDetails(map[string]any{"allowed": appcaps.CapabilityKinds()})
			}
			rawKind := strings.TrimSpace(cmd.Args().First())
			canonical, ok := appcaps.ResolveCapabilityKind(rawKind)
			if !ok {
				return apperrors.New(apperrors.E7005, "unsupported capability kind").
					WithDetails(map[string]any{"kind": rawKind, "allowed": appcaps.CapabilityKinds()})
			}
			return runCapabilitiesList(ctx, cmd, "capabilities list "+canonical, canonical,
				stringFlagInChain(cmd, "match"), stringFlagInChain(cmd, "flags"))
		},
	}
}

func capabilitiesTopicCommand() *urfave.Command {
	return &urfave.Command{
		Name:      "topic",
		Aliases:   []string{"help-topic"},
		Usage:     "query help for one FFmpeg topic (e.g. basic, long, full, formats, format=mp4, encoder=libx264, filter=scale)",
		ArgsUsage: "<topic>",
		Flags:     capabilitiesTopicFlags(),
		ShellComplete: func(ctx context.Context, cmd *urfave.Command) {
			_, last := completionLastArgsCtx(ctx, cmd)
			if strings.HasPrefix(last, "-") {
				state, _ := completionStateFrom(ctx)
				printCommandFlagsCompletion(cmd, last, state.usedFlags)
				return
			}
			printCompletionItems(cmd, last, [][2]string{
				{"basic", "basic FFmpeg CLI options (-h)"},
				{"common", "alias for basic FFmpeg CLI options"},
				{"long", "common and advanced FFmpeg CLI options (-h long)"},
				{"full", "all CLI options and component AVOptions (-h full)"},
				{"formats", "common muxer/demuxer format options (AVFormatContext)"},
				{"format=", "query combined muxer + demuxer help (e.g. format=mp4)"},
				{"encoder=", "query encoder topic (e.g. encoder=libx264)"},
				{"decoder=", "query decoder topic (e.g. decoder=h264)"},
				{"filter=", "query filter topic (e.g. filter=scale)"},
				{"muxer=", "query muxer topic (e.g. muxer=mp4)"},
				{"demuxer=", "query demuxer topic (e.g. demuxer=mov)"},
				{"bsf=", "query bitstream filter topic"},
				{"protocol=", "query protocol topic"},
				{"common-args=-", "query single FFmpeg parameter (e.g. common-args=-bufsize)"},
			})
		},
		Action: func(ctx context.Context, cmd *urfave.Command) error {
			topicFlag := strings.TrimSpace(cmd.String("topic"))
			if cmd.NArg() > 1 {
				return apperrors.New(apperrors.E7001, "unexpected positional arguments").
					WithDetails(map[string]any{"args": cmd.Args().Slice()})
			}
			if topicFlag != "" && cmd.NArg() == 1 {
				return apperrors.New(apperrors.E7001, "specify topic either as an argument or via --topic, not both")
			}
			topic := topicFlag
			if topic == "" && cmd.NArg() == 1 {
				topic = strings.TrimSpace(cmd.Args().First())
			}
			if topic == "" {
				return apperrors.New(apperrors.E7001, "topic is required (e.g. basic, long, formats, format=mp4, encoder=libx264, filter=scale, full)")
			}
			if err := appcaps.ValidateHelpTopic(topic); err != nil {
				return err
			}
			return runCapabilitiesHelp(ctx, cmd, "capabilities topic "+topic, topic, stringFlagInChain(cmd, "match"))
		},
	}
}

func capabilitiesOptionsCommand() *urfave.Command {
	return &urfave.Command{
		Name:      "options",
		Aliases:   []string{"common"},
		Usage:     "query and parse common FFmpeg CLI options (basic, long, or full; default: long)",
		ArgsUsage: "[basic|long|full]",
		Flags:     capabilitiesOptionsFlags(),
		ShellComplete: func(ctx context.Context, cmd *urfave.Command) {
			_, last := completionLastArgsCtx(ctx, cmd)
			if strings.HasPrefix(last, "-") {
				state, _ := completionStateFrom(ctx)
				printCommandFlagsCompletion(cmd, last, state.usedFlags)
				return
			}
			printCompletionItems(cmd, last, [][2]string{
				{"basic", "basic FFmpeg CLI options (-h)"},
				{"long", "common and advanced FFmpeg CLI options (-h long)"},
				{"full", "all CLI options and component AVOptions (-h full)"},
			})
		},
		Action: func(ctx context.Context, cmd *urfave.Command) error {
			scopeFlag := strings.TrimSpace(cmd.String("scope"))
			if cmd.NArg() > 1 {
				return apperrors.New(apperrors.E7001, "unexpected positional arguments").
					WithDetails(map[string]any{"args": cmd.Args().Slice()})
			}
			if scopeFlag != "" && cmd.NArg() == 1 {
				return apperrors.New(apperrors.E7001, "specify scope either as an argument or via --scope, not both")
			}
			scope := scopeFlag
			if scope == "" && cmd.NArg() == 1 {
				scope = strings.TrimSpace(cmd.Args().First())
			}
			if scope == "" {
				scope = "long"
			}
			topic := appcaps.NormalizeHelpTopic(scope)
			switch topic {
			case "basic", "long", "full":
			default:
				return apperrors.New(apperrors.E2005, "invalid options scope (expected basic, long, or full)").
					WithDetails(map[string]any{"scope": scope, "allowed": []string{"basic", "long", "full"}})
			}
			return runCapabilitiesHelp(ctx, cmd, "capabilities options "+topic, topic, stringFlagInChain(cmd, "match"))
		},
	}
}

func capabilitiesCommonArgsCommand() *urfave.Command {
	return &urfave.Command{
		Name:      "common-args",
		Usage:     "query one FFmpeg argument or bracket list (e.g. -bufsize or [-bufsize|-crf])",
		ArgsUsage: "<-arg | [-args1|-args2]>",
		Flags:     capabilitiesCommonArgsFlags(),
		ShellComplete: func(ctx context.Context, cmd *urfave.Command) {
			_, last := completionLastArgsCtx(ctx, cmd)
			if strings.HasPrefix(last, "--") {
				state, _ := completionStateFrom(ctx)
				printCommandFlagsCompletion(cmd, last, state.usedFlags)
				return
			}
			printCompletionItems(cmd, last, [][2]string{
				{"[-bufsize|-crf]", "multi-argument query example (use [-args1|-args2])"},
				{"-bufsize", "ratecontrol buffer size (AVCodecContext)"},
				{"-crf", "constant rate factor quality (encoder AVOption)"},
				{"-c:v", "select video encoder/decoder (alias: -vcodec)"},
				{"-c:a", "select audio encoder/decoder (alias: -acodec)"},
				{"-b:v", "video bitrate (alias: -vb)"},
				{"-b:a", "audio bitrate (alias: -ab)"},
				{"-ac", "number of audio channels"},
				{"-ar", "audio sampling rate (Hz)"},
				{"-vf", "video filtergraph (alias for -filter:v)"},
				{"-af", "audio filtergraph (alias for -filter:a)"},
				{"-ss", "start time offset"},
				{"-t", "stop after duration"},
				{"-to", "stop at timestamp"},
				{"-f", "force container format"},
				{"-map", "set input stream mapping"},
				{"-preset", "encoder speed/quality preset"},
				{"-profile", "codec profile"},
				{"-g", "GOP size (keyframe interval)"},
				{"-maxrate", "maximum bitrate for VBV"},
				{"-pix_fmt", "set pixel format"},
				{"-hwaccel", "hardware-accelerated decoding"},
				{"-probesize", "input probing size (AVFormatContext)"},
				{"-flags", "codec flags (AVCodecContext)"},
				{"-y", "overwrite output files"},
				{"-n", "never overwrite output files"},
			})
		},
		Action: func(ctx context.Context, cmd *urfave.Command) error {
			if cmd.NArg() == 0 {
				return apperrors.New(apperrors.E7001,
					"argument is required: pass a single FFmpeg argument (-bufsize) or bracket list ([-bufsize|-crf])").
					WithDetails(map[string]any{"examples": []string{"-bufsize", "-crf", "-c:v", "[-bufsize|-crf]", "[-c:v|-b:v|-ac]"}})
			}
			if cmd.NArg() > 1 {
				return apperrors.New(apperrors.E7001,
					"common-args expects one expression: pass -arg or [-args1|-args2] (e.g. [-bufsize|-crf])").
					WithDetails(map[string]any{"args": cmd.Args().Slice()})
			}
			rawArg := cmd.Args().First()
			if _, err := appcaps.ParseCommonArgQueries(rawArg); err != nil {
				return err
			}
			scopeTopic := strings.TrimSpace(stringFlagInChain(cmd, "help-topic"))
			if scopeTopic == "" {
				scopeTopic = strings.TrimSpace(stringFlagInChain(cmd, "topic"))
			}
			return runCapabilitiesCommonArg(ctx, cmd, "capabilities common-args "+strings.TrimSpace(rawArg), rawArg, scopeTopic)
		},
	}
}

func capabilitiesKindShortcutCommand(name string, aliases []string, usage string) *urfave.Command {
	canonical, _ := appcaps.ResolveCapabilityKind(name)
	return &urfave.Command{
		Name:    name,
		Aliases: aliases,
		Usage:   usage,
		Flags:   capabilitiesListFlags(),
		Action: func(ctx context.Context, cmd *urfave.Command) error {
			if err := rejectExtraArgs(cmd); err != nil {
				return err
			}
			return runCapabilitiesList(ctx, cmd, "capabilities "+name, canonical,
				stringFlagInChain(cmd, "match"), stringFlagInChain(cmd, "flags"))
		},
	}
}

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
	commandTimeout := detectOptions.ProbeTimeout
	if !isFlagSetInChain(cmd, "probe-timeout") {
		commandTimeout = 0
	}
	return appcaps.Options{
		Installation:   installation,
		Refresh:        boolFlagInChain(cmd, "refresh"),
		NoCache:        boolFlagInChain(cmd, "no-cache"),
		CacheDir:       stringFlagInChain(cmd, "cache-dir"),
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
	case "common-args", "inspect", "expr", "batch", "check-args", "check":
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

func formatCapabilitiesAllHuman(set model.CapabilitySet, includeRaw bool) string {
	var b strings.Builder
	version := emptyAs(set.Version.Version, "unknown")
	fmt.Fprintf(&b, "capabilities: %s (%s) commands=%d cache=%t\n",
		set.InstallationID, version, len(set.Commands), set.CacheHit)
	fmt.Fprintf(&b, "encoders=%d decoders=%d codecs=%d filters=%d hwaccels=%d protocols=%d bsfs=%d\n",
		len(set.Encoders), len(set.Decoders), len(set.Codecs), len(set.Filters),
		len(set.HWAccels), len(set.Protocols), len(set.BSFs))
	fmt.Fprintf(&b, "formats=%d muxers=%d demuxers=%d devices=%d pix_fmts=%d layouts=%d sample_fmts=%d buildconf=%d\n",
		len(set.Formats), len(set.Muxers), len(set.Demuxers), len(set.Devices),
		len(set.PixelFormats), len(set.ChannelLayouts), len(set.SampleFormats), len(set.BuildConf))
	if set.License.Summary != "" {
		fmt.Fprintf(&b, "license: %s\n", set.License.Summary)
	}
	fmt.Fprintf(&b, "docs: %s\n", appcaps.FFmpegDocsIndexURL)
	if includeRaw && strings.TrimSpace(set.Version.Raw) != "" {
		fmt.Fprintf(&b, "--- version raw ---\n%s\n", strings.TrimRight(set.Version.Raw, "\r\n"))
	}
	for _, w := range set.Warnings {
		fmt.Fprintf(&b, "warning: %s: %s\n", w.Code, w.Message)
	}
	return b.String()
}

func formatCapabilitiesListHuman(list model.CapabilityListData, includeRaw bool) string {
	var b strings.Builder
	countText := fmt.Sprintf("%d", len(list.Entries))
	if list.TotalEntries > 0 && (list.Match != "" || list.FlagsFilter != "") {
		countText = fmt.Sprintf("%d/%d", len(list.Entries), list.TotalEntries)
	}
	fmt.Fprintf(&b, "%s: %s entries (installation=%s, cache=%t)\n",
		list.Kind, countText, list.InstallationID, list.CacheHit)
	if docsURL := emptyAs(list.DocsURL, appcaps.DocsURLForKind(list.Kind)); docsURL != "" {
		fmt.Fprintf(&b, "docs: %s\n", docsURL)
	}
	if appcaps.HasNativeTable(list.Kind) {
		var rendered string
		if includeRaw {
			rendered = appcaps.FormatNativeTableRaw(list)
		} else {
			rendered = appcaps.FormatNativeTableExplained(list)
		}
		if rendered != "" {
			b.WriteString(rendered + "\n")
			for _, w := range list.Warnings {
				fmt.Fprintf(&b, "warning: %s: %s\n", w.Code, w.Message)
			}
			return b.String()
		}
	}
	for _, entry := range list.Entries {
		if includeRaw && strings.TrimSpace(entry.Raw) != "" {
			b.WriteString(entry.Raw + "\n")
			continue
		}
		switch {
		case entry.Flags != "" && entry.Description != "":
			fmt.Fprintf(&b, "  %-24s [%s]  %s\n", entry.Name, entry.Flags, entry.Description)
		case entry.Flags != "":
			fmt.Fprintf(&b, "  %-24s [%s]\n", entry.Name, entry.Flags)
		case entry.Description != "":
			fmt.Fprintf(&b, "  %-24s %s\n", entry.Name, entry.Description)
		default:
			fmt.Fprintf(&b, "  %s\n", entry.Name)
		}
	}
	for _, w := range list.Warnings {
		fmt.Fprintf(&b, "warning: %s: %s\n", w.Code, w.Message)
	}
	return b.String()
}

func shouldShowHelpSections(help model.CapabilityHelpData) bool {
	if help.Query != "" {
		return true
	}
	seen := ""
	for _, opt := range help.Options {
		sec := strings.TrimSpace(opt.Section)
		if sec == "" {
			continue
		}
		if seen == "" {
			seen = sec
		} else if sec != seen {
			return true
		}
		// Always show section headers for common/CLI option sections (anything
		// other than a single component's `<name> AVOptions`).
		if !strings.HasSuffix(sec, "AVOptions") {
			return true
		}
	}
	return false
}

func formatCapabilitiesHelpHuman(help model.CapabilityHelpData, includeRaw bool) string {
	var b strings.Builder
	docsURL := emptyAs(help.DocsURL, appcaps.DocsURLForTopic(help.Topic))
	if includeRaw {
		if strings.TrimSpace(help.Raw) != "" {
			b.WriteString(help.Raw)
			if !strings.HasSuffix(help.Raw, "\n") {
				b.WriteByte('\n')
			}
			if docsURL != "" {
				fmt.Fprintf(&b, "docs: %s (index: %s)\n", docsURL, appcaps.FFmpegDocsIndexURL)
			}
			return b.String()
		}
	}
	status := "found"
	if !help.Found {
		status = "not found"
	}
	fmt.Fprintf(&b, "help %s: %s (installation=%s, cache=%t)\n",
		help.Topic, status, help.InstallationID, help.CacheHit)
	if docsURL != "" {
		if docsURL != appcaps.FFmpegDocsIndexURL {
			fmt.Fprintf(&b, "docs: %s (index: %s)\n", docsURL, appcaps.FFmpegDocsIndexURL)
		} else {
			fmt.Fprintf(&b, "docs: %s\n", docsURL)
		}
	}
	if help.Summary != "" {
		fmt.Fprintf(&b, "%s\n", help.Summary)
	}
	for _, line := range help.Capabilities {
		fmt.Fprintf(&b, "  %s\n", line)
	}
	if len(help.Options) > 0 {
		if help.TotalOptions > 0 && help.Match != "" {
			fmt.Fprintf(&b, "options (%d/%d, match=%q):\n", len(help.Options), help.TotalOptions, help.Match)
		} else {
			fmt.Fprintf(&b, "options (%d):\n", len(help.Options))
		}
		showSections := shouldShowHelpSections(help)
		lastSection := ""
		for _, opt := range help.Options {
			if showSections && opt.Section != "" && opt.Section != lastSection {
				fmt.Fprintf(&b, "  [%s]\n", opt.Section)
				lastSection = opt.Section
			}
			switch {
			case opt.Type != "" && opt.Flags != "":
				fmt.Fprintf(&b, "  %-20s %-12s [%s]  %s\n", opt.Name, opt.Type, opt.Flags, opt.Description)
			case opt.Type != "":
				fmt.Fprintf(&b, "  %-20s %-12s %s\n", opt.Name, opt.Type, opt.Description)
			case opt.Flags != "":
				fmt.Fprintf(&b, "  %-20s [%s]  %s\n", opt.Name, opt.Flags, opt.Description)
			default:
				fmt.Fprintf(&b, "  %-20s %s\n", opt.Name, opt.Description)
			}
			for _, val := range opt.Values {
				valToken := ""
				if val.Value != "" {
					valToken = "= " + val.Value
				}
				switch {
				case valToken != "" && val.Flags != "" && val.Description != "":
					fmt.Fprintf(&b, "      %-16s %-12s [%s]  %s\n", val.Name, valToken, val.Flags, val.Description)
				case valToken != "" && val.Flags != "":
					fmt.Fprintf(&b, "      %-16s %-12s [%s]\n", val.Name, valToken, val.Flags)
				case valToken != "" && val.Description != "":
					fmt.Fprintf(&b, "      %-16s %-12s %s\n", val.Name, valToken, val.Description)
				case valToken != "":
					fmt.Fprintf(&b, "      %-16s %s\n", val.Name, valToken)
				case val.Flags != "" && val.Description != "":
					fmt.Fprintf(&b, "      %-16s              [%s]  %s\n", val.Name, val.Flags, val.Description)
				case val.Flags != "":
					fmt.Fprintf(&b, "      %-16s              [%s]\n", val.Name, val.Flags)
				case val.Description != "":
					fmt.Fprintf(&b, "      %-16s %s\n", val.Name, val.Description)
				default:
					fmt.Fprintf(&b, "      %s\n", val.Name)
				}
			}
		}
	} else if help.Found && help.Match != "" {
		fmt.Fprintf(&b, "options (0/%d, match=%q)\n", help.TotalOptions, help.Match)
	} else if help.Found && !includeRaw {
		b.WriteString("hint: pass --raw to display full FFmpeg help output\n")
	}
	for _, w := range help.Warnings {
		fmt.Fprintf(&b, "warning: %s: %s\n", w.Code, w.Message)
	}
	return b.String()
}

func requireUsableInstallation(installation model.Installation) (model.Installation, error) {
	if installation.Status == "unusable" || installation.Status == "unknown" {
		return model.Installation{}, apperrors.New(apperrors.E1004, "installation is not validated")
	}
	return installation, nil
}
