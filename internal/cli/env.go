package cli

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	urfave "github.com/urfave/cli/v3"

	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/app"
	apperrors "github.com/FroyoCatqwq/OneMoreFFmpeg/internal/core/errors"
	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/feature/doctor"
	appenv "github.com/FroyoCatqwq/OneMoreFFmpeg/internal/feature/env"
	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/infra/paths"
)

func envCommand() *urfave.Command {
	return &urfave.Command{
		Name:  "env",
		Usage: "inspect or update managed environment and PATH",
		Commands: []*urfave.Command{
			envStatusCommand(),
			envSetCommand(),
			envUnsetCommand(),
			envRollbackCommand(),
		},
		Action: func(ctx context.Context, cmd *urfave.Command) error {
			if cmd.NArg() > 0 {
				return apperrors.New(apperrors.E7001, "unknown env subcommand").WithDetails(map[string]any{"args": cmd.Args().Slice()})
			}
			if err := rejectPlainTextUnderJSON(cmd); err != nil {
				return err
			}
			return urfave.DefaultShowSubcommandHelp(cmd)
		},
	}
}

func envStatusCommand() *urfave.Command {
	return &urfave.Command{
		Name:  "status",
		Usage: "show current pointer, PATH and key variables",
		Action: func(ctx context.Context, cmd *urfave.Command) error {
			if err := rejectExtraArgs(cmd); err != nil {
				return err
			}
			dataRoot, err := paths.DataRoot()
			if err != nil {
				return err
			}
			status := appenv.Status(appenv.Options{DataRoot: dataRoot})
			human := fmt.Sprintf("current: %s (%s)\npath: %v\nffmpeg: %s\n",
				status.CurrentType, emptyAs(status.CurrentTarget, "-"),
				status.PathContainsCurrent, emptyAs(status.ResolvedFFmpeg, "-"))
			return writeResult(cmd, "env.status", status, human)
		},
	}
}

func doctorCommand() *urfave.Command {
	return &urfave.Command{
		Name:  "doctor",
		Usage: "check current pointer, trio, PATH and journals (read-only)",
		Flags: []urfave.Flag{
			&urfave.BoolFlag{Name: "strict", Usage: "exit non-zero (OMF-E6006) when the report is unhealthy"},
		},
		Action: func(ctx context.Context, cmd *urfave.Command) error {
			if err := rejectExtraArgs(cmd); err != nil {
				return err
			}
			dataRoot, err := paths.DataRoot()
			if err != nil {
				return err
			}
			report, err := doctor.Run(ctx, doctor.Options{DataRoot: dataRoot, Runner: newInstallRunner()})
			if err != nil {
				return err
			}
			if cmd.Bool("strict") && !report.Healthy {
				failed := []string{}
				for _, check := range report.Checks {
					if !check.OK {
						detail := truncateRunes(strings.Join(strings.Fields(check.Detail), " "), 80)
						failed = append(failed, check.Name+" ("+detail+")")
					}
				}
				msg := "doctor detected an unhealthy state"
				if len(failed) > 0 {
					joined := truncateRunes(strings.Join(failed, "; "), 160)
					msg += ": " + joined
				}
				return apperrors.New(apperrors.E6006, msg).WithDetails(map[string]any{"report": report})
			}
			var human strings.Builder
			fmt.Fprintf(&human, "healthy: %v\n", report.Healthy)
			for _, check := range report.Checks {
				fmt.Fprintf(&human, "- %s: %v (%s)\n", check.Name, check.OK, check.Detail)
			}
			for _, warning := range report.Warnings {
				fmt.Fprintf(&human, "warning: %s: %s\n", warning.Code, warning.Message)
			}
			return writeResult(cmd, "doctor", report, human.String())
		},
	}
}

func envSetCommand() *urfave.Command {
	return envWriteCommand("set", "add current/bin to user PATH and set FFmpeg variables")
}

func envUnsetCommand() *urfave.Command {
	return envWriteCommand("unset", "remove managed PATH entries and variables")
}

func envWriteCommand(name, usage string) *urfave.Command {
	return &urfave.Command{
		Name: name, Usage: usage,
		Flags: []urfave.Flag{
			&urfave.BoolFlag{Name: "apply", Usage: "actually write (default is dry-run)"},
			&urfave.BoolFlag{Name: "no-path", Usage: "do not touch PATH"},
			&urfave.BoolFlag{Name: "no-variables", Usage: "do not touch FFmpeg variables"},
			&urfave.BoolFlag{Name: "lae-compat", Usage: "[DEPRECATED] also set legacy LAE_FFMPEG_DIR (scheduled for removal in v1.4.x)"},
			&urfave.BoolFlag{Name: "no-shell-rc", Usage: "do not touch ~/.profile (Linux)"},
			&urfave.BoolFlag{Name: "system", Usage: "write system scope (HKLM / /usr/local/bin + /etc/profile.d); requires elevation"},
			&urfave.BoolFlag{Name: "authorize-system", Usage: "explicit user consent for system scope when not already elevated"},
		},
		Action: func(ctx context.Context, cmd *urfave.Command) error {
			if err := rejectExtraArgs(cmd); err != nil {
				return err
			}
			root, err := paths.DataRoot()
			if err != nil {
				return err
			}
			result, err := app.WriteEnv(ctx, app.EnvWriteRequest{
				DataRoot:        root,
				SelfExecutable:  resolveSelfExecutable(),
				Add:             name == "set",
				Apply:           cmd.Bool("apply"),
				NoPath:          cmd.Bool("no-path"),
				NoVariables:     cmd.Bool("no-variables"),
				NoShellRC:       cmd.Bool("no-shell-rc"),
				LAECompat:       cmd.Bool("lae-compat"),
				System:          cmd.Bool("system"),
				AuthorizeSystem: cmd.Bool("authorize-system"),
			})
			if err != nil {
				return err
			}
			var human strings.Builder
			fmt.Fprintf(&human, "%s: applied=%v journal=%s\n", name, result.Applied, emptyAs(result.JournalID, "-"))
			for _, op := range result.Operations {
				human.WriteString("- " + op + "\n")
			}
			for _, warning := range result.Warnings {
				fmt.Fprintf(&human, "warning: %s: %s\n", warning.Code, warning.Message)
			}
			return writeResult(cmd, "env."+name, result, human.String())
		},
	}
}

func envRollbackCommand() *urfave.Command {
	return &urfave.Command{
		Name: "rollback", Usage: "restore the previous env state from a journal id",
		Flags: []urfave.Flag{
			&urfave.StringFlag{Name: "journal", Usage: "journal id"},
			&urfave.BoolFlag{Name: "apply", Usage: "actually roll back (default is dry-run)"},
		},
		Action: func(ctx context.Context, cmd *urfave.Command) error {
			if err := rejectExtraArgs(cmd); err != nil {
				return err
			}
			root, err := paths.DataRoot()
			if err != nil {
				return err
			}
			result, err := app.RollbackEnvWithSelf(ctx, root, cmd.String("journal"), resolveSelfExecutable(), cmd.Bool("apply"))
			if err != nil {
				return err
			}
			if result.DryRun {
				return writeResult(cmd, "env.rollback", result, "dry-run (use --apply to roll back)\n")
			}
			return writeResult(cmd, "env.rollback", result, "rollback applied\n")
		},
	}
}

func truncateRunes(s string, limit int) string {
	runes := []rune(s)
	if len(runes) <= limit {
		return s
	}
	return string(runes[:limit]) + "..."
}

// resolveSelfExecutable returns the absolute path of the running CLI binary
// so env writes add both ffmpeg and one-more-ffmpeg directories to PATH.
// Go test binaries (*.test / *.test.exe) are skipped so unit tests stay isolated.
func resolveSelfExecutable() string {
	exe, err := os.Executable()
	if err != nil || strings.TrimSpace(exe) == "" {
		return ""
	}
	lowerBase := strings.ToLower(filepath.Base(exe))
	if strings.HasSuffix(lowerBase, ".test") || strings.HasSuffix(lowerBase, ".test.exe") {
		return ""
	}
	if real, err := filepath.EvalSymlinks(exe); err == nil && filepath.IsAbs(real) {
		exe = real
	}
	return filepath.Clean(exe)
}
