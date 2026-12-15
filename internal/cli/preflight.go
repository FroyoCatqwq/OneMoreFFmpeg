package cli

import (
	"context"
	"fmt"
	"strings"

	urfave "github.com/urfave/cli/v3"

	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/core/model"
	apppreflight "github.com/FroyoCatqwq/OneMoreFFmpeg/internal/feature/preflight"
	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/infra/paths"
)

func preflightFlags() []urfave.Flag {
	flags := capabilitiesBaseFlags()
	return append(flags,
		&urfave.StringFlag{Name: "scope", Usage: "probe scope: auto (default, host-matching HW + dynamic SW) | hardware | all"},
		&urfave.StringFlag{Name: "codec", Usage: "single real FFmpeg encoder to probe (video/audio/image/subtitle, e.g. h264_nvenc, aac, png)"},
		&urfave.StringSliceFlag{Name: "codecs", Aliases: []string{"encoder"}, Usage: "multiple real FFmpeg encoders (comma-separated or repeatable; supports '+' combos with --format and 'all')"},
		&urfave.StringSliceFlag{Name: "decoder", Usage: "targeted decoder name(s) to probe (repeatable or comma-separated)"},
		&urfave.StringSliceFlag{Name: "hwaccel", Usage: "targeted hwaccel backend(s) to probe (repeatable or comma-separated)"},
		&urfave.StringSliceFlag{Name: "filter", Usage: "targeted filter name(s) to probe (repeatable or comma-separated)"},
		&urfave.StringFlag{Name: "format", Usage: "output container/format to verify encoder compatibility (e.g. mp4, matroska, webm, image2)"},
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
			opts := apppreflight.Options{
				Installation: capOpts.Installation,
				Scope:        strings.TrimSpace(cmd.String("scope")),
				Codec:        strings.TrimSpace(cmd.String("codec")),
				Codecs:       splitCSVTokens(cmd.StringSlice("codecs")),
				Decoders:     splitCSVTokens(cmd.StringSlice("decoder")),
				HWAccels:     splitCSVTokens(cmd.StringSlice("hwaccel")),
				Filters:      splitCSVTokens(cmd.StringSlice("filter")),
				Format:       strings.TrimSpace(cmd.String("format")),
				Timeout:      capOpts.CommandTimeout,
				Refresh:      capOpts.Refresh,
				NoCache:      capOpts.NoCache,
				CacheDir:     capOpts.CacheDir,
				DataRoot:     dataRoot,
				SkipHardware: cmd.Bool("no-hardware"),
			}

			runner := apppreflight.New()
			data, err := runner.Run(ctx, opts)
			if err != nil {
				return err
			}
			if !rawEnabled(cmd) {
				data = data.StripRaw()
			}
			return writeResult(cmd, "preflight", data, formatPreflightHuman(data, rawEnabled(cmd)))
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

func formatPreflightHuman(data model.PreflightData, raw bool) string {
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
			if c.Hint != "" && c.Status != model.PreflightStatusSupported {
				fmt.Fprintf(&b, "               hint: %s\n", c.Hint)
			}
			if raw && c.RawStderr != "" {
				fmt.Fprintf(&b, "               stderr: %s\n", strings.TrimSpace(c.RawStderr))
			}
		}
	}

	if len(data.FormatProbes) > 0 {
		b.WriteString("\nformat compatibility:\n")
		for _, fp := range data.FormatProbes {
			combo := strings.Join(fp.Encoders, "+")
			line := fmt.Sprintf("  %-10s %-22s %-20s %4dms", fp.Format, combo, fp.Status, fp.DurationMs)
			if fp.FailureReason != "" {
				line += "  reason=" + fp.FailureReason
			}
			b.WriteString(line + "\n")
			if fp.Hint != "" && fp.Status != model.PreflightStatusSupported {
				fmt.Fprintf(&b, "             hint: %s\n", fp.Hint)
			}
			if raw && fp.RawStderr != "" {
				fmt.Fprintf(&b, "             stderr: %s\n", strings.TrimSpace(fp.RawStderr))
			}
		}
	}

	for _, w := range data.Warnings {
		fmt.Fprintf(&b, "warning: %s: %s\n", w.Code, w.Message)
	}
	return b.String()
}
