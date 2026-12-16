package cli

import (
	"bufio"
	"context"
	"fmt"
	"io"
	"os"
	"strings"

	urfave "github.com/urfave/cli/v3"

	apperrors "github.com/FroyoCatqwq/OneMoreFFmpeg/internal/core/errors"
	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/core/model"
	appcaps "github.com/FroyoCatqwq/OneMoreFFmpeg/internal/feature/capabilities"
)

func capabilitiesCheckArgsFlags() []urfave.Flag {
	flags := capabilitiesBaseFlags()
	return append(flags,
		&urfave.StringSliceFlag{Name: "cmd", Usage: "FFmpeg command or argument snippet to check (repeatable for concurrent checking)"},
		&urfave.StringFlag{Name: "file", Usage: "read newline-separated FFmpeg commands from a file (or '-' for stdin; ignores blank lines and '#' comments)"},
		&urfave.BoolFlag{Name: "static-only", Usage: "skip live FFmpeg dry-run probe and run static capability analysis only"},
		&urfave.IntFlag{Name: "concurrency", Usage: "maximum concurrent command checks (default: min(CPU, 8))"},
	)
}

func capabilitiesCheckArgsCommand() *urfave.Command {
	return &urfave.Command{
		Name:                      "check-args",
		Aliases:                   []string{"check"},
		Usage:                     "validate full or partial FFmpeg command(s) via capabilities + live dry-run probe, with fix suggestions (concurrent)",
		ArgsUsage:                 "[ffmpeg-command...]",
		DisableSliceFlagSeparator: true,
		Flags:                     capabilitiesCheckArgsFlags(),
		ShellComplete: func(ctx context.Context, cmd *urfave.Command) {
			_, last := completionLastArgsCtx(ctx, cmd)
			if strings.HasPrefix(last, "--") {
				state, _ := completionStateFrom(ctx)
				printCommandFlagsCompletion(cmd, last, state.usedFlags)
				return
			}
			printCompletionItems(cmd, last, [][2]string{
				{`"ffmpeg -i in.mp4 -c:v libx264 -c:a aac out.mp4"`, "check a full FFmpeg command"},
				{`"-vf yadif,crop=640:480,fps=15:round=down"`, "check a partial filtergraph snippet"},
				{"--cmd", "pass a command string (repeatable for concurrent checks)"},
				{"--file", "read multiple commands from a file or '-' for stdin"},
				{"--static-only", "run static capability check only without executing FFmpeg dry-run"},
				{"--concurrency", "maximum concurrent command checks"},
			})
		},
		Action: func(ctx context.Context, cmd *urfave.Command) error {
			commands, err := collectCheckArgsCommands(ctx, cmd)
			if err != nil {
				return err
			}
			opts, err := resolveCapabilitiesOptions(ctx, cmd, "capabilities check-args")
			if err != nil {
				return err
			}
			concurrency := cmd.Int("concurrency")
			if concurrency < 0 {
				return apperrors.New(apperrors.E7005, "--concurrency must be >= 0").
					WithDetails(map[string]any{"concurrency": concurrency})
			}
			checkOpts := appcaps.CheckArgsOptions{
				StaticOnly:   cmd.Bool("static-only"),
				Concurrency:  concurrency,
				ProbeTimeout: opts.CommandTimeout,
			}
			data, err := appcaps.New().CheckArgs(ctx, opts, commands, checkOpts)
			if err != nil {
				return err
			}
			includeRaw := rawEnabled(cmd)
			human := formatCapabilitiesCheckArgsHuman(data, includeRaw)
			if !includeRaw {
				data = data.StripRaw()
			}
			return writeResult(cmd, "capabilities", data, human)
		},
	}
}

func collectCheckArgsCommands(_ context.Context, cmd *urfave.Command) ([]string, error) {
	var commands []string
	for _, raw := range cmd.StringSlice("cmd") {
		if trimmed := strings.TrimSpace(raw); trimmed != "" {
			commands = append(commands, trimmed)
		}
	}
	if filePath := strings.TrimSpace(cmd.String("file")); filePath != "" {
		fromFile, err := readCommandsFromFile(filePath)
		if err != nil {
			return nil, err
		}
		commands = append(commands, fromFile...)
	}

	pos := cmd.Args().Slice()
	if len(pos) > 0 {
		// If every positional argument looks like a standalone multi-token command
		// (contains whitespace), treat each positional argument as an independent
		// command to check concurrently. Otherwise join raw unquoted tokens into
		// a single command (e.g. `check-args -vf yadif,crop=640:480,round=down`).
		allMultiToken := len(pos) > 1
		if allMultiToken {
			for _, p := range pos {
				if !strings.ContainsAny(strings.TrimSpace(p), " \t\r\n") {
					allMultiToken = false
					break
				}
			}
		}
		if allMultiToken {
			for _, p := range pos {
				if trimmed := strings.TrimSpace(p); trimmed != "" {
					commands = append(commands, trimmed)
				}
			}
		} else {
			joined := make([]string, 0, len(pos))
			for _, p := range pos {
				if strings.ContainsAny(p, " \t") && !strings.HasPrefix(p, `"`) && !strings.HasPrefix(p, `'`) && len(pos) > 1 {
					joined = append(joined, `"`+strings.ReplaceAll(p, `"`, `\"`)+`"`)
				} else {
					joined = append(joined, p)
				}
			}
			if s := strings.TrimSpace(strings.Join(joined, " ")); s != "" {
				commands = append(commands, s)
			}
		}
	}

	if len(commands) == 0 {
		return nil, apperrors.New(apperrors.E7001,
			"at least one FFmpeg command or argument snippet is required (pass positional args, --cmd, or --file)").
			WithDetails(map[string]any{"examples": []string{
				`one-more-ffmpeg capabilities check-args "ffmpeg -i in.mp4 -c:v libx264 -c:a aac out.mp4"`,
				`one-more-ffmpeg capabilities check-args -vf yadif,crop=640:480,round=down`,
				`one-more-ffmpeg capabilities check-args --cmd "ffmpeg -i in.mp4 -c:v flv out.mp4" --cmd "ffmpeg -i in.mp4 -c:v libx264 out.mp4"`,
			}})
	}
	return commands, nil
}

func readCommandsFromFile(path string) ([]string, error) {
	var r io.Reader
	if path == "-" {
		r = os.Stdin
	} else {
		f, err := os.Open(path)
		if err != nil {
			return nil, apperrors.New(apperrors.E7005, "cannot open --file for check-args").
				WithCause(err.Error()).
				WithDetails(map[string]any{"file": path})
		}
		defer func() { _ = f.Close() }()
		r = f
	}
	var out []string
	scanner := bufio.NewScanner(r)
	scanner.Buffer(make([]byte, 0, 64*1024), 1024*1024)
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		out = append(out, line)
	}
	if err := scanner.Err(); err != nil {
		return nil, apperrors.New(apperrors.E7005, "failed reading --file for check-args").
			WithCause(err.Error()).
			WithDetails(map[string]any{"file": path})
	}
	return out, nil
}

func formatCapabilitiesCheckArgsHuman(data model.CapabilityCheckArgsData, includeRaw bool) string {
	var b strings.Builder
	mode := "static+probe"
	if data.StaticOnly {
		mode = "static-only"
	}
	fmt.Fprintf(&b, "check-args: total=%d valid=%d invalid=%d (mode=%s, concurrency=%d, installation=%s)\n",
		data.Total, data.Valid, data.Invalid, mode, data.Concurrency, data.InstallationID)

	for _, r := range data.Results {
		status := "PASS"
		if !r.Valid {
			status = "FAIL"
		}
		timing := ""
		if r.ProbeDurationMs > 0 {
			timing = fmt.Sprintf(", %dms", r.ProbeDurationMs)
		}
		fmt.Fprintf(&b, "\n[%d/%d] %s (%s, probe=%s%s): %s\n",
			r.Index+1, data.Total, status, r.Mode, r.ProbeStatus, timing, r.Command)

		for _, d := range r.Diagnostics {
			tok := ""
			if d.Token != "" {
				tok = " (" + d.Token + ")"
			}
			fmt.Fprintf(&b, "  [%s] %s%s: %s\n", d.Severity, d.Code, tok, d.Message)
			if d.Suggestion != "" {
				fmt.Fprintf(&b, "    suggestion: %s\n", d.Suggestion)
			}
			if len(d.Candidates) > 0 {
				fmt.Fprintf(&b, "    candidates: %s\n", strings.Join(d.Candidates, ", "))
			}
			if d.DocsURL != "" {
				fmt.Fprintf(&b, "    docs: %s\n", d.DocsURL)
			}
		}
		if r.SuggestedCommand != "" {
			fmt.Fprintf(&b, "  suggested: %s\n", r.SuggestedCommand)
		}
		if includeRaw && r.RawProbeStderr != "" {
			fmt.Fprintf(&b, "  probe_stderr:\n    %s\n", strings.ReplaceAll(strings.TrimSpace(r.RawProbeStderr), "\n", "\n    "))
		}
	}
	for _, w := range data.Warnings {
		fmt.Fprintf(&b, "warning: %s: %s\n", w.Code, w.Message)
	}
	return b.String()
}
