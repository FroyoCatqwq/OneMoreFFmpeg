package cli

import (
	"context"
	"fmt"
	"strings"

	urfave "github.com/urfave/cli/v3"

	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/cli/render"
	apperrors "github.com/FroyoCatqwq/OneMoreFFmpeg/internal/core/errors"
	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/core/model"
	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/engine"
	appcaps "github.com/FroyoCatqwq/OneMoreFFmpeg/internal/feature/capabilities"
)

func capabilitiesInspectFlags() []urfave.Flag {
	return capabilitiesBaseFlags()
}

func capabilitiesBatchFlags() []urfave.Flag {
	flags := capabilitiesBaseFlags()
	return append(flags,
		&urfave.StringSliceFlag{Name: "list", Usage: "comma-separated capability list kind(s) (repeatable, e.g. encoders,decoders)"},
		&urfave.StringSliceFlag{Name: "topic", Usage: "comma-separated help topic(s) (repeatable, e.g. encoder=libx264,decoder=wmv3)"},
		&urfave.StringSliceFlag{Name: "options", Usage: "comma-separated option scope(s): basic|long|full (repeatable)"},
		&urfave.StringSliceFlag{Name: "common-args", Usage: "common-args query expression (repeatable, e.g. -crf or [-bufsize|-crf])"},
		&urfave.StringSliceFlag{Name: "inspect", Usage: "compound FFmpeg argument/filter expression to inspect (repeatable, e.g. \"-vf yadif,crop=640:480\")"},
		&urfave.BoolFlag{Name: "all", Usage: "include the full capability set probe in the batch"},
		&urfave.StringFlag{Name: "match", Usage: "filter list/topic/options entries in the batch by case-insensitive substring"},
		&urfave.StringFlag{Name: "flags", Usage: "filter list entries in the batch by readable flag text or FFmpeg flag code"},
		&urfave.BoolFlag{Name: "fail-fast", Usage: "abort the batch on the first failing item instead of collecting per-item errors"},
		&urfave.BoolFlag{Name: "count-only", Usage: "for list items, return only entry and hardware counts without individual rows"},
	)
}

func capabilitiesInspectCommand() *urfave.Command {
	return &urfave.Command{
		Name:      "inspect",
		Aliases:   []string{"expr"},
		Usage:     "inspect compound FFmpeg arguments and filter chains (e.g. -vf yadif,crop=640:480)",
		ArgsUsage: "<ffmpeg-expr...>",
		Flags:     capabilitiesInspectFlags(),
		ShellComplete: func(ctx context.Context, cmd *urfave.Command) {
			_, last := completionLastArgsCtx(ctx, cmd)
			if strings.HasPrefix(last, "--") {
				state, _ := completionStateFrom(ctx)
				printCommandFlagsCompletion(cmd, last, state.usedFlags)
				return
			}
			printCompletionItems(cmd, last, [][2]string{
				{"-vf", "inspect video filtergraph (e.g. -vf yadif,crop=640:480)"},
				{"-af", "inspect audio filtergraph (e.g. -af aresample=48000,volume=0.8)"},
				{"-filter_complex", "inspect complex filtergraph"},
				{"-c:v", "inspect video encoder/decoder (e.g. -c:v libx264)"},
				{"-c:a", "inspect audio encoder/decoder (e.g. -c:a aac)"},
				{"-f", "inspect container muxer/demuxer format (e.g. -f mp4)"},
				{"-bsf:v", "inspect video bitstream filter"},
				{"-pix_fmt", "inspect pixel format support (e.g. -pix_fmt yuv420p)"},
				{"-hwaccel", "inspect hardware acceleration method (e.g. -hwaccel cuda)"},
				{"-sample_fmt", "inspect audio sample format"},
				{"-ch_layout", "inspect channel layout"},
			})
		},
		Action: func(ctx context.Context, cmd *urfave.Command) error {
			args := cmd.Args().Slice()
			if _, err := appcaps.ParseInspectTokens(args); err != nil {
				return err
			}
			base, err := resolveCapabilitiesRequest(ctx, cmd, "capabilities inspect")
			if err != nil {
				return err
			}
			includeRaw := base.IncludeRaw
			base.IncludeRaw = true
			data, err := engineFrom(ctx).CapabilitiesInspect(ctx, engine.CapabilitiesInspectRequest{
				Base: base,
				Args: args,
			})
			if err != nil {
				return err
			}
			human := formatCapabilitiesInspectHuman(data, includeRaw)
			if !includeRaw {
				data = data.StripRaw()
			}
			return writeResult(cmd, "capabilities", data, human)
		},
	}
}

func capabilitiesBatchCommand() *urfave.Command {
	return &urfave.Command{
		Name:                      "batch",
		Usage:                     "run multiple capability queries in one command (lists, topics, options, common-args, inspect, all)",
		ArgsUsage:                 "[query...]",
		DisableSliceFlagSeparator: true,
		Flags:                     capabilitiesBatchFlags(),
		ShellComplete: func(ctx context.Context, cmd *urfave.Command) {
			_, last := completionLastArgsCtx(ctx, cmd)
			if strings.HasPrefix(last, "--") {
				state, _ := completionStateFrom(ctx)
				printCommandFlagsCompletion(cmd, last, state.usedFlags)
				return
			}
			printCompletionItems(cmd, last, [][2]string{
				{"encoders,decoders", "batch query multiple capability lists"},
				{"encoder=libx264,decoder=wmv3", "batch query multiple help topics"},
				{"list:", "explicit list prefix (e.g. list:encoders,formats)"},
				{"topic:", "explicit topic prefix (e.g. topic:formats,format=mp4)"},
				{"options:", "explicit options prefix (e.g. options:basic,long)"},
				{"common-args:", "explicit common-args prefix (e.g. common-args:[-bufsize|-crf])"},
				{"inspect:", "explicit compound inspect prefix (e.g. inspect:-vf yadif)"},
				{"all", "include full capability set probe"},
			})
		},
		Action: func(ctx context.Context, cmd *urfave.Command) error {
			specs, err := collectBatchSpecsFromCmd(cmd)
			if err != nil {
				return err
			}
			base, err := resolveCapabilitiesRequest(ctx, cmd, "capabilities batch")
			if err != nil {
				return err
			}
			includeRaw := base.IncludeRaw
			base.IncludeRaw = true
			batchOpts := appcaps.BatchOptions{
				Match:     stringFlagInChain(cmd, "match"),
				Flags:     stringFlagInChain(cmd, "flags"),
				FailFast:  cmd.Bool("fail-fast"),
				CountOnly: cmd.Bool("count-only"),
			}
			data, err := engineFrom(ctx).CapabilitiesBatch(ctx, engine.CapabilitiesBatchRequest{
				Base:    base,
				Specs:   specs,
				Options: batchOpts,
			})
			if err != nil {
				return err
			}
			human := formatCapabilitiesBatchHuman(data, includeRaw)
			if !includeRaw {
				data = data.StripRaw()
			}
			return writeResult(cmd, "capabilities", data, human)
		},
	}
}

func collectBatchSpecsFromCmd(cmd *urfave.Command) ([]appcaps.BatchSpec, error) {
	var specs []appcaps.BatchSpec
	if cmd.Bool("all") {
		specs = append(specs, appcaps.BatchSpec{Query: "all", Kind: "all", Target: "all"})
	}
	for _, raw := range cmd.StringSlice("list") {
		items, err := appcaps.ParseBatchListSpecs(raw)
		if err != nil {
			return nil, err
		}
		specs = append(specs, items...)
	}
	for _, raw := range cmd.StringSlice("topic") {
		items, err := appcaps.ParseBatchTopicSpecs(raw)
		if err != nil {
			return nil, err
		}
		specs = append(specs, items...)
	}
	for _, raw := range cmd.StringSlice("options") {
		items, err := appcaps.ParseBatchOptionsSpecs(raw)
		if err != nil {
			return nil, err
		}
		specs = append(specs, items...)
	}
	for _, raw := range cmd.StringSlice("common-args") {
		items, err := appcaps.ParseBatchCommonArgsSpec(raw)
		if err != nil {
			return nil, err
		}
		specs = append(specs, items...)
	}
	for _, raw := range cmd.StringSlice("inspect") {
		items, err := appcaps.ParseBatchInspectSpec(raw)
		if err != nil {
			return nil, err
		}
		specs = append(specs, items...)
	}
	if cmd.NArg() > 0 {
		posSpecs, err := appcaps.ParseBatchSpecs(cmd.Args().Slice())
		if err != nil {
			return nil, err
		}
		specs = append(specs, posSpecs...)
	}
	if len(specs) == 0 {
		return nil, apperrors.New(apperrors.E7001,
			"at least one batch query is required (e.g. encoders,decoders, encoder=libx264,decoder=wmv3, or --list/--topic/--inspect)").
			WithDetails(map[string]any{"examples": []string{
				"one-more-ffmpeg capabilities batch encoders,decoders",
				"one-more-ffmpeg capabilities batch encoder=libx264,decoder=wmv3",
				"one-more-ffmpeg capabilities batch list:encoders,formats topic:format=mp4 \"inspect:-vf yadif,crop=640:480\"",
			}})
	}
	return specs, nil
}

func formatCapabilitiesInspectHuman(data model.CapabilityInspectData, includeRaw bool) string {
	var b strings.Builder
	fmt.Fprintf(&b, "inspect: %s (found=%t, installation=%s, cache=%t)\n",
		data.Expression, data.Found, data.InstallationID, data.CacheHit)
	if data.DocsURL != "" {
		fmt.Fprintf(&b, "docs: %s (index: %s)\n", data.DocsURL, appcaps.FFmpegDocsIndexURL)
	}
	for idx, item := range data.Items {
		status := "found"
		if !item.Found {
			status = "not found"
			if item.Kind == "filtergraph" && len(item.Filters) > 0 {
				allFiltersFound := true
				for _, f := range item.Filters {
					if !f.Found {
						allFiltersFound = false
						break
					}
				}
				if allFiltersFound {
					status = "invalid parameters"
				}
			}
		}
		fmt.Fprintf(&b, "\n[%d] %s: %s (%s)\n", idx+1, item.Kind, item.Raw, status)
		if item.Flag != "" {
			flagDesc := item.Flag
			if item.StreamTarget != "" {
				flagDesc += " [" + item.StreamTarget + "]"
			}
			if item.FlagHelp != nil && len(item.FlagHelp.Options) > 0 && item.FlagHelp.Options[0].Description != "" {
				flagDesc += " — " + item.FlagHelp.Options[0].Description
			}
			fmt.Fprintf(&b, "    flag: %s\n", flagDesc)
		}
		if item.Summary != "" {
			fmt.Fprintf(&b, "    summary: %s\n", item.Summary)
		}
		if item.DocsURL != "" {
			fmt.Fprintf(&b, "    docs: %s\n", item.DocsURL)
		}

		switch item.Kind {
		case "filtergraph":
			for _, node := range item.Filters {
				nodeStatus := "found"
				if !node.Found {
					nodeStatus = "not found"
				}
				padInfo := ""
				if len(node.Inputs) > 0 {
					padInfo += fmt.Sprintf(" in=[%s]", strings.Join(node.Inputs, ","))
				}
				if len(node.Outputs) > 0 {
					padInfo += fmt.Sprintf(" out=[%s]", strings.Join(node.Outputs, ","))
				}
				line := fmt.Sprintf("    filter #%d (chain %d): %s [%s]%s",
					node.Index+1, node.ChainIndex+1, node.Name, nodeStatus, padInfo)
				if node.Found && node.OptionsCount > 0 {
					line += fmt.Sprintf(" (options=%d)", node.OptionsCount)
				}
				if node.Summary != "" {
					line += " — " + node.Summary
				}
				b.WriteString(line + "\n")
				if node.DocsURL != "" {
					fmt.Fprintf(&b, "      docs: %s\n", node.DocsURL)
				}
				if node.Hint != "" {
					fmt.Fprintf(&b, "      hint: %s\n", node.Hint)
				}
				for _, p := range node.Params {
					label := p.Raw
					if p.Key != "" {
						label = p.Key + "=" + p.Value
					} else if p.Position > 0 {
						label = fmt.Sprintf("#%d=%s", p.Position, p.Value)
					}
					if p.Matched && p.Option != nil {
						optLine := fmt.Sprintf("      param %-16s -> %s", label, p.Option.Name)
						if p.Option.Type != "" {
							optLine += " " + p.Option.Type
						}
						if p.Option.Flags != "" {
							optLine += " [" + p.Option.Flags + "]"
						}
						if p.Option.Description != "" {
							optLine += "  " + p.Option.Description
						}
						if p.Note != "" {
							optLine += " (" + p.Note + ")"
						}
						b.WriteString(optLine + "\n")
					} else {
						note := p.Note
						if note == "" {
							note = "unmatched"
						}
						fmt.Fprintf(&b, "      param %-16s -> %s\n", label, note)
					}
				}
				if includeRaw && node.Help != nil && strings.TrimSpace(node.Help.Raw) != "" {
					fmt.Fprintf(&b, "      --- raw filter=%s ---\n%s\n", node.Name, strings.TrimRight(node.Help.Raw, "\r\n"))
				}
			}

		case "component":
			if item.ComponentTopic != "" {
				fmt.Fprintf(&b, "    topic: %s\n", item.ComponentTopic)
			}
			if item.ComponentHelp != nil {
				for _, capLine := range item.ComponentHelp.Capabilities {
					fmt.Fprintf(&b, "    %s\n", capLine)
				}
				if len(item.ComponentHelp.Options) > 0 {
					fmt.Fprintf(&b, "    options: %d (use `capabilities topic %s` for full option list)\n",
						len(item.ComponentHelp.Options), item.ComponentTopic)
				}
				if includeRaw && strings.TrimSpace(item.ComponentHelp.Raw) != "" {
					fmt.Fprintf(&b, "    --- raw %s ---\n%s\n", item.ComponentTopic, strings.TrimRight(item.ComponentHelp.Raw, "\r\n"))
				}
			}
			if item.ListKind != "" && item.ListEntry != nil {
				fmt.Fprintf(&b, "    list: %s -> %s\n", item.ListKind, item.ListEntry.Name)
			}

		case "flag":
			if item.Value != "" {
				fmt.Fprintf(&b, "    value: %s\n", item.Value)
			}
			if item.FlagHelp != nil && len(item.FlagHelp.Options) > 0 {
				limit := min(len(item.FlagHelp.Options), 5)
				for _, opt := range item.FlagHelp.Options[:limit] {
					fmt.Fprintf(&b, "    option: [%s] %s %s %s\n", opt.Section, opt.Name, opt.Type, opt.Description)
				}
				if len(item.FlagHelp.Options) > limit {
					fmt.Fprintf(&b, "    ... +%d more matching option(s)\n", len(item.FlagHelp.Options)-limit)
				}
			}
		}
	}
	for _, w := range data.Warnings {
		fmt.Fprintf(&b, "warning: %s: %s\n", w.Code, w.Message)
	}
	return b.String()
}

func formatCapabilitiesBatchHuman(data model.CapabilityBatchData, includeRaw bool) string {
	var b strings.Builder
	fmt.Fprintf(&b, "batch: %d queries (succeeded=%d, failed=%d, installation=%s)\n",
		data.Total, data.Succeeded, data.Failed, data.InstallationID)
	for _, item := range data.Items {
		fmt.Fprintf(&b, "\n=== [%d/%d] %s (kind=%s, ok=%t, cache=%t) ===\n",
			item.Index+1, data.Total, item.Query, item.Kind, item.OK, item.CacheHit)
		if !item.OK && item.Error != nil {
			fmt.Fprintf(&b, "error: %s: %s\n", item.Error.Code, item.Error.Message)
			if item.Error.Cause != "" {
				fmt.Fprintf(&b, "cause: %s\n", item.Error.Cause)
			}
			continue
		}
		switch {
		case item.All != nil:
			b.WriteString(render.CapabilitiesAll(*item.All, includeRaw))
		case item.List != nil:
			if item.List.CountOnly {
				fmt.Fprintf(&b, "%s: count=%d hardware=%d (count_only=true, cache=%t)\n",
					item.List.Kind, item.Count, item.HardwareCount, item.CacheHit)
			} else {
				b.WriteString(render.CapabilitiesList(*item.List, includeRaw))
			}
		case item.Help != nil:
			b.WriteString(render.CapabilitiesHelp(*item.Help, includeRaw))
		case item.Inspect != nil:
			b.WriteString(formatCapabilitiesInspectHuman(*item.Inspect, includeRaw))
		}
	}
	for _, w := range data.Warnings {
		fmt.Fprintf(&b, "warning: %s: %s\n", w.Code, w.Message)
	}
	return b.String()
}
