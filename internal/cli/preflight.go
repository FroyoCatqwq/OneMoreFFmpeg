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
		&urfave.StringFlag{Name: "scope", Usage: "probe scope: auto (default, host-matching HW + core SW) | hardware | all"},
		&urfave.StringFlag{Name: "prefer", Usage: "recommendation preference: balanced (default) | speed | quality"},
		&urfave.StringFlag{Name: "codecs", Usage: "comma-separated codec families for recommendations (e.g. h264,hevc,av1) or 'common' with --muxer"},
		&urfave.StringSliceFlag{Name: "encoder", Usage: "targeted encoder name(s) to probe (repeatable or comma-separated)"},
		&urfave.StringSliceFlag{Name: "decoder", Usage: "targeted decoder name(s) to probe (repeatable or comma-separated)"},
		&urfave.StringSliceFlag{Name: "hwaccel", Usage: "targeted hwaccel backend(s) to probe (repeatable or comma-separated)"},
		&urfave.StringSliceFlag{Name: "filter", Usage: "targeted filter name(s) to probe (repeatable or comma-separated)"},
		&urfave.StringFlag{Name: "muxer", Usage: "container muxer to verify codec compatibility (e.g. mp4, matroska, webm)"},
		&urfave.StringFlag{Name: "audio-encoder", Usage: "optional audio encoder paired with --muxer and --encoder"},
		&urfave.BoolFlag{Name: "no-hardware", Usage: "skip host hardware probing before running short-chain FFmpeg checks"},
	)
}

func preflightCommand() *urfave.Command {
	return &urfave.Command{
		Name:  "preflight",
		Usage: "[experimental] run short-chain FFmpeg probes (declared vs runnable), muxer compatibility checks, and hardware acceleration recommendations",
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
				Prefer:       strings.TrimSpace(cmd.String("prefer")),
				Codecs:       splitCSVTokens([]string{cmd.String("codecs")}),
				Encoders:     splitCSVTokens(cmd.StringSlice("encoder")),
				Decoders:     splitCSVTokens(cmd.StringSlice("decoder")),
				HWAccels:     splitCSVTokens(cmd.StringSlice("hwaccel")),
				Filters:      splitCSVTokens(cmd.StringSlice("filter")),
				Muxer:        strings.TrimSpace(cmd.String("muxer")),
				AudioEncoder: strings.TrimSpace(cmd.String("audio-encoder")),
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
	fmt.Fprintf(&b, "%spreflight: scope=%s prefer=%s (installation=%s, cache=%t)\n",
		prefix, data.Scope, emptyAs(data.Prefer, "balanced"), data.InstallationID, data.CacheHit)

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
			line := fmt.Sprintf("  %-8s %-18s %-20s %4dms", c.Kind, c.Name, c.Status, c.DurationMs)
			if c.FailureReason != "" {
				line += "  reason=" + c.FailureReason
			}
			b.WriteString(line + "\n")
			if c.Hint != "" && c.Status != model.PreflightStatusSupported {
				fmt.Fprintf(&b, "           hint: %s\n", c.Hint)
			}
			if raw && c.RawStderr != "" {
				fmt.Fprintf(&b, "           stderr: %s\n", strings.TrimSpace(c.RawStderr))
			}
		}
	}

	if len(data.MuxerProbes) > 0 {
		b.WriteString("\nmuxer compatibility:\n")
		for _, m := range data.MuxerProbes {
			combo := m.VideoEncoder
			if m.AudioEncoder != "" {
				if combo != "" {
					combo += "+" + m.AudioEncoder
				} else {
					combo = m.AudioEncoder
				}
			}
			line := fmt.Sprintf("  %-10s %-20s %-20s %4dms", m.Muxer, combo, m.Status, m.DurationMs)
			if m.FailureReason != "" {
				line += "  reason=" + m.FailureReason
			}
			b.WriteString(line + "\n")
			if m.Hint != "" && m.Status != model.PreflightStatusSupported {
				fmt.Fprintf(&b, "             hint: %s\n", m.Hint)
			}
			if raw && m.RawStderr != "" {
				fmt.Fprintf(&b, "             stderr: %s\n", strings.TrimSpace(m.RawStderr))
			}
		}
	}

	if len(data.Recommendations) > 0 {
		b.WriteString("\nrecommendations:\n")
		for _, rec := range data.Recommendations {
			decode := emptyAs(rec.DecodeHWAccel, "cpu")
			fmt.Fprintf(&b, "  %-6s encode=%-14s decode=%-10s fallback=%-12s [%s]\n",
				rec.Codec, rec.VideoEncoder, decode, emptyAs(rec.SoftwareFallback, "-"), rec.RuleID)
			fmt.Fprintf(&b, "         %s\n", rec.Reason)
			if rec.LowBitrateNote != "" {
				fmt.Fprintf(&b, "         note: %s\n", rec.LowBitrateNote)
			}
		}
	}

	for _, w := range data.Warnings {
		fmt.Fprintf(&b, "warning: %s: %s\n", w.Code, w.Message)
	}
	return b.String()
}
