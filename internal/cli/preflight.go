package cli

import (
	"context"
	"fmt"
	"io"
	"slices"
	"strings"
	"time"

	"github.com/dustin/go-humanize"
	urfave "github.com/urfave/cli/v3"

	apperrors "github.com/FroyoCatqwq/OneMoreFFmpeg/internal/core/errors"
	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/core/model"
	apppreflight "github.com/FroyoCatqwq/OneMoreFFmpeg/internal/feature/preflight"
	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/infra/logging"
	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/infra/output"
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
		&urfave.StringFlag{Name: "subtitle-mode", Usage: "subtitle verification mode for format probes: soft (default) | burn | both | none"},
		&urfave.StringFlag{Name: "subtitle-format", Usage: "synthetic subtitle fixture format: auto (default) | srt | ass | vtt | pgs | dvdsub | dvbsub"},
		&urfave.StringFlag{Name: "input", Usage: "optional local or authenticated SMB2/SMB3 media file (mapped drive or Windows UNC; SMB1 and unmounted smb:// are rejected)"},
		&urfave.IntFlag{Name: "chunk-size-mib", Value: 4, Usage: "chunk size in MiB for SMB/large input staged reads (default: 4)"},
		&urfave.StringSliceFlag{Name: "status", Usage: "filter results by status (comma-separated or repeatable): supported, verified, declared_but_failed, not_declared, skipped"},
		&urfave.StringSliceFlag{Name: "tag", Usage: "filter results by tag (comma-separated or repeatable): hwaccel, video, audio, image, subtitle, decoder, filter, encoder, format"},
		&urfave.Float64Flag{Name: "smb-max-rtt-ms", Usage: "maximum allowed SMB P95 probe latency in ms before forbidding SMB reads (default: 150, env: OMF_SMB_MAX_RTT_MS)"},
		&urfave.Float64Flag{Name: "smb-max-jitter-ms", Usage: "maximum allowed SMB probe jitter in ms before forbidding SMB reads (default: 80, env: OMF_SMB_MAX_JITTER_MS)"},
		&urfave.Float64Flag{Name: "smb-min-mbps", Usage: "minimum required SMB probe read throughput in MiB/s (default: 5, env: OMF_SMB_MIN_MBPS)"},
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
			// Suppress interactive stderr wait notices under --quiet or when
			// stdout is piped to external tools (jq/ripgrep) without explicit --log-level.
			if !quietEnabled(cmd) && (!output.IsPipedOutput(writerFor(cmd)) || isFlagSetInChain(cmd, "log-level")) {
				progressWriter = stderrFrom(ctx)
			}
			cfg := configFrom(ctx)
			pfCfg := cfg.Preflight
			chunkMiB := cmd.Int("chunk-size-mib")
			if !cmd.IsSet("chunk-size-mib") && pfCfg.ChunkSizeMiB > 0 {
				chunkMiB = pfCfg.ChunkSizeMiB
			}
			if chunkMiB < 1 || chunkMiB > 64 {
				return apperrors.New(apperrors.E7005, "--chunk-size-mib must be between 1 and 64").
					WithDetails(map[string]any{"chunk_size_mib": chunkMiB})
			}
			var smbHealthDefaults *apppreflight.SMBHealthConfig
			if pfCfg.SMB.MaxRTTMs > 0 || pfCfg.SMB.MaxJitterMs > 0 || pfCfg.SMB.MinMBps > 0 {
				smbHealthDefaults = &apppreflight.SMBHealthConfig{
					MaxP95RTTMs:       pfCfg.SMB.MaxRTTMs,
					MaxJitterMs:       pfCfg.SMB.MaxJitterMs,
					MinThroughputMBps: pfCfg.SMB.MinMBps,
				}
			}
			var smbHealthCfg *apppreflight.SMBHealthConfig
			maxRTT := cmd.Float64("smb-max-rtt-ms")
			maxJitter := cmd.Float64("smb-max-jitter-ms")
			minMBps := cmd.Float64("smb-min-mbps")
			if maxRTT < 0 || maxJitter < 0 || minMBps < 0 {
				return apperrors.New(apperrors.E7005, "SMB health thresholds (--smb-max-rtt-ms, --smb-max-jitter-ms, --smb-min-mbps) must be >= 0")
			}
			if maxRTT > 0 || maxJitter > 0 || minMBps > 0 {
				smbHealthCfg = &apppreflight.SMBHealthConfig{
					MaxP95RTTMs:       maxRTT,
					MaxJitterMs:       maxJitter,
					MinThroughputMBps: minMBps,
				}
			}
			probeTimeout := capOpts.CommandTimeout
			if !isFlagSetInChain(cmd, "probe-timeout") {
				probeTimeout = 0
				if raw := strings.TrimSpace(pfCfg.Timeout); raw != "" {
					if parsed, pErr := time.ParseDuration(raw); pErr == nil && parsed > 0 {
						probeTimeout = parsed
					}
				}
			}
			subtitleMode := strings.TrimSpace(cmd.String("subtitle-mode"))
			if !cmd.IsSet("subtitle-mode") && subtitleMode == "" {
				subtitleMode = strings.TrimSpace(pfCfg.SubtitleMode)
			}
			subtitleFormat := strings.TrimSpace(cmd.String("subtitle-format"))
			if !cmd.IsSet("subtitle-format") && subtitleFormat == "" {
				subtitleFormat = strings.TrimSpace(pfCfg.SubtitleFormat)
			}
			verifyPlay := cmd.Bool("verify-play")
			if !cmd.IsSet("verify-play") {
				verifyPlay = pfCfg.VerifyPlay
			}
			skipHardware := cmd.Bool("no-hardware")
			if !cmd.IsSet("no-hardware") {
				skipHardware = pfCfg.NoHardware
			}
			opts := apppreflight.Options{
				Installation:      capOpts.Installation,
				All:               cmd.Bool("all"),
				Scope:             strings.TrimSpace(cmd.String("scope")),
				MediaTypes:        splitCSVTokens(cmd.StringSlice("media-type")),
				Codec:             strings.TrimSpace(cmd.String("codec")),
				Codecs:            codecs,
				Decoders:          splitCSVTokens(cmd.StringSlice("decoder")),
				HWAccels:          splitCSVTokens(cmd.StringSlice("hwaccel")),
				Filters:           splitCSVTokens(cmd.StringSlice("filter")),
				Format:            strings.TrimSpace(cmd.String("format")),
				SubtitleMode:      subtitleMode,
				SubtitleFormat:    subtitleFormat,
				Input:             strings.TrimSpace(cmd.String("input")),
				ChunkSizeBytes:    int64(chunkMiB) << 20,
				StatusFilters:     splitCSVTokens(cmd.StringSlice("status")),
				TagFilters:        splitCSVTokens(cmd.StringSlice("tag")),
				SMBHealthDefaults: smbHealthDefaults,
				SMBHealthConfig:   smbHealthCfg,
				VerifyPlay:        verifyPlay,
				Timeout:           probeTimeout,
				MaxParallel:       pfCfg.MaxParallel,
				Refresh:           capOpts.Refresh,
				NoCache:           capOpts.NoCache,
				CacheDir:          capOpts.CacheDir,
				DataRoot:          dataRoot,
				SkipHardware:      skipHardware,
				ProgressWriter:    progressWriter,
			}

			runner := apppreflight.New()
			data, err := runner.Run(ctx, opts)
			if err != nil {
				return err
			}
			if data.CacheHit {
				logCachedPreflightSteps(ctx, data)
			}
			if !rawEnabled(cmd) {
				data = data.StripRaw()
			}
			bulkFormatAll := opts.Format != "" && len(data.StatusFilter) == 0 && len(data.TagFilter) == 0 && (opts.All || strings.EqualFold(opts.Scope, "all") || slices.ContainsFunc(codecs, func(s string) bool {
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

func formatTaggedEncoderCombo(fp model.PreflightFormatProbe) string {
	if len(fp.EncoderDetails) > 0 {
		parts := make([]string, 0, len(fp.EncoderDetails))
		for _, d := range fp.EncoderDetails {
			mt := d.MediaType
			if mt == "" {
				mt = "unknown"
			}
			parts = append(parts, fmt.Sprintf("[%s] %s", mt, d.Name))
		}
		return strings.Join(parts, " + ")
	}
	parts := make([]string, 0, len(fp.Encoders))
	for i, enc := range fp.Encoders {
		mt := "unknown"
		if i < len(fp.MediaTypes) && fp.MediaTypes[i] != "" {
			mt = fp.MediaTypes[i]
		}
		parts = append(parts, fmt.Sprintf("[%s] %s", mt, enc))
	}
	return strings.Join(parts, " + ")
}

func formatCheckTag(c model.PreflightCheck) string {
	if c.Kind == "encoder" && c.MediaType != "" {
		return "[" + c.MediaType + "]"
	}
	if c.MediaType != "" && c.Kind != "hwaccel" {
		return "[" + c.Kind + "/" + c.MediaType + "]"
	}
	return "[" + c.Kind + "]"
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
	if (data.SubtitleMode != "" && data.SubtitleMode != apppreflight.SubtitleModeSoft) ||
		(data.SubtitleFormat != "" && data.SubtitleFormat != "auto") {
		fmt.Fprintf(&b, "  subtitle: mode=%s · format=%s\n", data.SubtitleMode, data.SubtitleFormat)
	}
	if data.InputSource != nil {
		in := data.InputSource
		meta := fmt.Sprintf("%s · %s", humanize.IBytes(uint64(max(in.SizeBytes, 0))), in.SourceType)
		if in.SourceType == "smb" {
			meta += fmt.Sprintf(" %s · auth=%t", in.SMBDialect, in.Authenticated)
		}
		if in.TransferMode != "" {
			meta += fmt.Sprintf(" · %s", in.TransferMode)
			if in.ChunksRead > 0 {
				meta += fmt.Sprintf(" (%d chunks, %dms)", in.ChunksRead, in.TransferMs)
			}
		}
		fmt.Fprintf(&b, "  input:    %s (%s)\n", in.Path, meta)
		if len(in.DetectedStreams) > 0 {
			fmt.Fprintf(&b, "  streams:  %s\n", strings.Join(in.DetectedStreams, ", "))
		}
		if in.SMBHealth != nil {
			h := in.SMBHealth
			fmt.Fprintf(&b, "  smb_net:  healthy=%t · rtt_p95=%.1fms · jitter=%.1fms · throughput=%.1f MiB/s (%d/%d ok)\n",
				h.Healthy, h.P95RTTMs, h.JitterMs, h.ThroughputMBps, h.Samples-h.FailedSamples, h.Samples)
		}
		if in.DecodeReason != "" {
			fmt.Fprintf(&b, "  decode:   FAILED reason=%s (%s)\n", in.DecodeReason, in.DecodeHint)
		}
	}

	if len(data.StatusFilter) > 0 || len(data.TagFilter) > 0 {
		var parts []string
		if len(data.StatusFilter) > 0 {
			parts = append(parts, "status="+strings.Join(data.StatusFilter, ","))
		}
		if len(data.TagFilter) > 0 {
			parts = append(parts, "tag="+strings.Join(data.TagFilter, ","))
		}
		fmt.Fprintf(&b, "  filter:   %s (showing %d/%d)\n", strings.Join(parts, " · "), data.Summary.Total, data.UnfilteredTotal)
	}

	fmt.Fprintf(&b, "  summary:  total=%d supported=%d verified=%d declared_but_failed=%d not_declared=%d skipped=%d\n",
		data.Summary.Total, data.Summary.Supported, data.Summary.Verified, data.Summary.DeclaredButFailed, data.Summary.NotDeclared, data.Summary.Skipped)

	if len(data.Checks) > 0 {
		b.WriteString("\nchecks:\n")
		tagW, nameW := 10, 18
		for _, c := range data.Checks {
			if w := len(formatCheckTag(c)); w > tagW {
				tagW = w
			}
			if w := len(c.Name); w > nameW {
				nameW = w
			}
		}
		indent := strings.Repeat(" ", 2+tagW+2+nameW+2)
		for _, c := range data.Checks {
			tag := formatCheckTag(c)
			line := fmt.Sprintf("  %-*s  %-*s  %-20s %4dms", tagW, tag, nameW, c.Name, c.Status, c.DurationMs)
			if c.Verified {
				line += "  [verified]"
			}
			if c.FailureReason != "" {
				line += "  reason=" + c.FailureReason
			}
			b.WriteString(line + "\n")
			if c.Hint != "" {
				if c.Status == model.PreflightStatusSupported {
					fmt.Fprintf(&b, "%snote: %s\n", indent, c.Hint)
				} else {
					fmt.Fprintf(&b, "%shint: %s\n", indent, c.Hint)
				}
			}
			if raw && len(c.VerifyStages) > 0 {
				fmt.Fprintf(&b, "%sverify: %s\n", indent, strings.Join(c.VerifyStages, " -> "))
			}
			if raw && c.RawStderr != "" {
				fmt.Fprintf(&b, "%sstderr: %s\n", indent, strings.TrimSpace(c.RawStderr))
			}
		}
	}

	if len(data.FormatProbes) > 0 {
		b.WriteString("\nformat compatibility:\n")
		visible := make([]model.PreflightFormatProbe, 0, len(data.FormatProbes))
		omitted := 0
		for _, fp := range data.FormatProbes {
			if bulkFormatAll && !raw && fp.Status != model.PreflightStatusSupported && fp.Status != model.PreflightStatusNotDeclared {
				omitted++
				continue
			}
			visible = append(visible, fp)
		}
		fmtW, comboW := 8, 22
		for _, fp := range visible {
			if w := len(fp.Format); w > fmtW {
				fmtW = w
			}
			if w := len(formatTaggedEncoderCombo(fp)); w > comboW {
				comboW = w
			}
		}
		indent := strings.Repeat(" ", 2+fmtW+2)
		for _, fp := range visible {
			combo := formatTaggedEncoderCombo(fp)
			line := fmt.Sprintf("  %-*s  %-*s  %-20s %4dms", fmtW, fp.Format, comboW, combo, fp.Status, fp.DurationMs)
			if fp.Verified {
				line += "  [verified]"
			}
			if fp.FailureReason != "" {
				line += "  reason=" + fp.FailureReason
			}
			b.WriteString(line + "\n")
			if fp.Hint != "" {
				if fp.Status == model.PreflightStatusSupported {
					fmt.Fprintf(&b, "%snote: %s\n", indent, fp.Hint)
				} else {
					fmt.Fprintf(&b, "%shint: %s\n", indent, fp.Hint)
				}
			}
			if raw && len(fp.VerifyStages) > 0 {
				fmt.Fprintf(&b, "%sverify: %s\n", indent, strings.Join(fp.VerifyStages, " -> "))
			}
			if raw && fp.RawStderr != "" {
				fmt.Fprintf(&b, "%sstderr: %s\n", indent, strings.TrimSpace(fp.RawStderr))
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

func logCachedPreflightSteps(ctx context.Context, data model.PreflightData) {
	for _, c := range data.Checks {
		if c.CommandLine != "" {
			logging.LogProbe(ctx, "exec ffmpeg (cached)", "tool", "ffmpeg", "phase", "probe", "target", c.Name, "verify_stages", strings.Join(c.VerifyStages, ","), "command", c.CommandLine)
		}
		for _, step := range c.VerifyCommands {
			tool := step.Tool
			if tool == "" {
				tool = "ffmpeg"
			}
			logging.LogProbe(ctx, "exec "+tool+" (cached)", "tool", tool, "phase", step.Phase, "target", c.Name, "command", step.CommandLine)
		}
	}
	for _, fp := range data.FormatProbes {
		target := fp.Format + ":" + strings.Join(fp.Encoders, "+")
		if fp.CommandLine != "" {
			logging.LogProbe(ctx, "exec ffmpeg (cached)", "tool", "ffmpeg", "phase", "encode", "target", target, "verify_stages", strings.Join(fp.VerifyStages, ","), "command", fp.CommandLine)
		}
		for _, step := range fp.VerifyCommands {
			tool := step.Tool
			if tool == "" {
				tool = "ffmpeg"
			}
			logging.LogProbe(ctx, "exec "+tool+" (cached)", "tool", tool, "phase", step.Phase, "target", target, "command", step.CommandLine)
		}
	}
}
