package cli

import (
	"context"
	"strings"

	apperrors "github.com/FroyoCatqwq/OneMoreFFmpeg/internal/core/errors"
	appcaps "github.com/FroyoCatqwq/OneMoreFFmpeg/internal/feature/capabilities"
	urfave "github.com/urfave/cli/v3"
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
		&urfave.StringFlag{Name: "flags", Usage: "filter list entries by comma-separated AND flags/attributes (e.g. Video,Timeline, V->V, I,O,8-8-8, hardware, lossless, planar)"},
	)
}

func capabilitiesListFlags() []urfave.Flag {
	flags := capabilitiesBaseFlags()
	return append(flags,
		&urfave.StringFlag{Name: "match", Usage: "filter entries by case-insensitive substring (name or description)"},
		&urfave.StringFlag{Name: "flags", Usage: "filter entries by comma-separated AND flags/attributes (e.g. Video,Timeline, V->V, I,O,8-8-8, hardware, lossless, planar)"},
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
			state, _ := completionStateFrom(ctx)
			_, last := completionLastArgsCtx(ctx, cmd)
			if strings.HasPrefix(last, "-") || cmd.NArg() > 0 {
				printCommandFlagsCompletion(cmd, last, state.usedFlags)
				return
			}
			kinds := appcaps.CapabilityKinds()
			items := make([][2]string, 0, len(kinds))
			for _, kind := range kinds {
				items = append(items, [2]string{kind, "capability list: " + kind})
			}
			printCompletionItems(cmd, last, items)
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
			state, _ := completionStateFrom(ctx)
			_, last := completionLastArgsCtx(ctx, cmd)
			if strings.HasPrefix(last, "-") || cmd.NArg() > 0 || state.usedFlags["--topic"] {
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
			state, _ := completionStateFrom(ctx)
			_, last := completionLastArgsCtx(ctx, cmd)
			if strings.HasPrefix(last, "-") || cmd.NArg() > 0 || state.usedFlags["--scope"] {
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
				{"-s", "video frame size (WxH or abbreviation, e.g. 640x360, hd720)"},
				{"-i", "input file path or URL"},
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
