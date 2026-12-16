package cli

import (
	"context"
	"fmt"
	"io"
	"slices"
	"strings"

	urfave "github.com/urfave/cli/v3"

	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/core/model"
	apppreflight "github.com/FroyoCatqwq/OneMoreFFmpeg/internal/feature/preflight"
	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/infra/logging"
	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/infra/paths"
)

func preflightFlags() []urfave.Flag {
	flags := capabilitiesBaseFlags()
	return append(flags,
		&urfave.BoolFlag{Name: "all", Usage: "probe all declared non-experimental encoders (video, audio, image, subtitle) + hwaccels; with --format, probes all matching-media encoders"},
		&urfave.StringFlag{Name: "scope", Usage: "optional preset scope: hardware (all declared hwaccels & HW encoders) | all (same as --all)"},
		&urfave.StringSliceFlag{Name: "media-type", Usage: "filter encoder media types (comma-separated or repeatable): video, audio, image, subtitle"},
		&urfave.StringFlag{Name: "codec", Usage: "single real FFmpeg encoder to probe (video/audio/image/subtitle, e.g. h264_nvenc, h261, aac, png)"},
		&urfave.StringSliceFlag{Name: "codecs", Aliases: []string{"encoder"}, Usage: "multiple real FFmpeg encoders (comma-separated or repeatable; supports '+' combos with --format and 'all')"},
		&urfave.StringSliceFlag{Name: "decoder", Usage: "targeted decoder name(s) to probe (repeatable or comma-separated)"},
		&urfave.StringSliceFlag{Name: "hwaccel", Usage: "targeted hwaccel backend(s) to probe (repeatable or comma-separated)"},
		&urfave.StringSliceFlag{Name: "filter", Usage: "targeted filter name(s) to probe (repeatable or comma-separated)"},
		&urfave.StringFlag{Name: "format", Usage: "output container/format or image extension (e.g. mp4, matroska, webm, webp, jpg, png, mp3, srt); requires --codec/--codecs/--all"},
		&urfave.BoolFlag{Name: "verify-play", Usage: "additionally verify muxed format outputs with headless ffplay playback (requires ffplay binary)"},
		&urfave.BoolFlag{Name: "no-hardware", Usage: "skip host hardware probing before running short-chain FFmpeg checks"},
	)
}

func preflightCommand() *urfave.Command {
	return &urfave.Command{
		Name:  "preflight",
		Usage: "[experimental] run short-chain FFmpeg probes (declared vs runnable) and output format compatibility checks",
		Flags: preflightFlags(),
		Action: func(ctx context.Context, cmd *urfave.Command) error {
			if err := rejectExtraArgs(cmd); err != nil {
				return err
			}
			capOpts, err := resolveCapabilitiesOptions(ctx, cmd, "preflight")
			if err != nil {
				return err
			}
			dataRoot, _ := paths.DataRoot()
			codecs := splitCSVTokens(cmd.StringSlice("codecs"))
			var progressWriter io.Writer
			if !quietEnabled(cmd) {
				progressWriter = stderrFrom(ctx)
			}
			opts := apppreflight.Options{
				Installation:   capOpts.Installation,
				All:            cmd.Bool("all"),
				Scope:          strings.TrimSpace(cmd.String("scope")),
				MediaTypes:     splitCSVTokens(cmd.StringSlice("media-type")),
				Codec:          strings.TrimSpace(cmd.String("codec")),
				Codecs:         codecs,
				Decoders:       splitCSVTokens(cmd.StringSlice("decoder")),
				HWAccels:       splitCSVTokens(cmd.StringSlice("hwaccel")),
				Filters:        splitCSVTokens(cmd.StringSlice("filter")),
				Format:         strings.TrimSpace(cmd.String("format")),
				VerifyPlay:     cmd.Bool("verify-play"),
				Timeout:        capOpts.CommandTimeout,
				Refresh:        capOpts.Refresh,
				NoCache:        capOpts.NoCache,
				CacheDir:       capOpts.CacheDir,
				DataRoot:       dataRoot,
				SkipHardware:   cmd.Bool("no-hardware"),
				ProgressWriter: progressWriter,
			}

			runner := apppreflight.New()
			data, err := runner.Run(ctx, opts)
			if err != nil {
				return err
			}
			if data.CacheHit {
				for _, c := range data.Checks {
					if c.CommandLine != "" {
						logging.LogProbe(ctx, "exec ffmpeg (cached)", "tool", "ffmpeg", "phase", "preflight", "command", c.CommandLine)
					}
				}
				for _, fp := range data.FormatProbes {
					if fp.CommandLine != "" {
						logging.LogProbe(ctx, "exec ffmpeg (cached)", "tool", "ffmpeg", "phase", "preflight", "command", fp.CommandLine)
					}
				}
			}
			if !rawEnabled(cmd) {
				data = data.StripRaw()
			}
			bulkFormatAll := opts.Format != "" && (opts.All || strings.EqualFold(opts.Scope, "all") || slices.ContainsFunc(codecs, func(s string) bool {
				return strings.EqualFold(s, "all")
			}))
			return writeResult(cmd, "preflight", data, formatPreflightHuman(data, rawEnabled(cmd), bulkFormatAll))
		},
	}
}

func splitCSVTokens(inputs []string) []string {
	var out []string
	for _, raw := range inputs {
		for part := range strings.SplitSeq(raw, ",") {
			trimmed := strings.TrimSpace(part)
			if trimmed != "" {
				out = append(out, trimmed)
			}
		}
	}
	return out
}

func formatPreflightHuman(data model.PreflightData, raw, bulkFormatAll bool) string {
	var b strings.Builder
	prefix := ""
	if data.Experimental {
		prefix = "[experimental] "
	}
	fmt.Fprintf(&b, "%spreflight: scope=%s (installation=%s, cache=%t)\n",
		prefix, data.Scope, data.InstallationID, data.CacheHit)

	if data.HardwareSummary != nil {
		hw := data.HardwareSummary
		gpuDesc := "none"
		var allGPUs []string
		allGPUs = append(allGPUs, hw.DiscreteGPUs...)
		allGPUs = append(allGPUs, hw.IntegratedGPUs...)
		if len(allGPUs) > 0 {
			gpuDesc = strings.Join(allGPUs, ", ")
		}
		fmt.Fprintf(&b, "  hardware: %s/%s · %dC/%dT · gpus=%s\n",
			hw.OS, hw.Arch, hw.PhysicalCores, hw.LogicalCores, gpuDesc)
		if len(hw.CandidateBackends) > 0 {
			fmt.Fprintf(&b, "  backends: %s\n", strings.Join(hw.CandidateBackends, ", "))
		}
	}

	fmt.Fprintf(&b, "  summary:  total=%d supported=%d declared_but_failed=%d not_declared=%d skipped=%d\n",
		data.Summary.Total, data.Summary.Supported, data.Summary.DeclaredButFailed, data.Summary.NotDeclared, data.Summary.Skipped)

	if len(data.Checks) > 0 {
		b.WriteString("\nchecks:\n")
		for _, c := range data.Checks {
			label := c.Kind
			if c.Kind == "encoder" && c.MediaType != "" {
				label = "enc/" + c.MediaType
			}
			line := fmt.Sprintf("  %-12s %-18s %-20s %4dms", label, c.Name, c.Status, c.DurationMs)
			if c.FailureReason != "" {
				line += "  reason=" + c.FailureReason
			}
			b.WriteString(line + "\n")
			if c.Hint != "" {
				if c.Status == model.PreflightStatusSupported {
					fmt.Fprintf(&b, "               note: %s\n", c.Hint)
				} else {
					fmt.Fprintf(&b, "               hint: %s\n", c.Hint)
				}
			}
			if raw && c.RawStderr != "" {
				fmt.Fprintf(&b, "               stderr: %s\n", strings.TrimSpace(c.RawStderr))
			}
		}
	}

	if len(data.FormatProbes) > 0 {
		b.WriteString("\nformat compatibility:\n")
		omitted := 0
		for _, fp := range data.FormatProbes {
			if bulkFormatAll && !raw && fp.Status != model.PreflightStatusSupported && fp.Status != model.PreflightStatusNotDeclared {
				omitted++
				continue
			}
			combo := strings.Join(fp.Encoders, "+")
			line := fmt.Sprintf("  %-10s %-22s %-20s %4dms", fp.Format, combo, fp.Status, fp.DurationMs)
			if fp.FailureReason != "" {
				line += "  reason=" + fp.FailureReason
			}
			b.WriteString(line + "\n")
			if fp.Hint != "" {
				if fp.Status == model.PreflightStatusSupported {
					fmt.Fprintf(&b, "             note: %s\n", fp.Hint)
				} else {
					fmt.Fprintf(&b, "             hint: %s\n", fp.Hint)
				}
			}
			if raw && fp.RawStderr != "" {
				fmt.Fprintf(&b, "             stderr: %s\n", strings.TrimSpace(fp.RawStderr))
			}
		}
		if omitted > 0 {
			fmt.Fprintf(&b, "  (%d incompatible/unavailable encoder(s) omitted; pass --raw or --json for full list)\n", omitted)
		}
	}

	for _, w := range data.Warnings {
		fmt.Fprintf(&b, "warning: %s: %s\n", w.Code, w.Message)
	}
	return b.String()
}
