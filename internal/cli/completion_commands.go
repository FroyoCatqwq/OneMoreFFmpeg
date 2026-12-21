package cli

import (
	"context"
	"fmt"
	"strings"

	apperrors "github.com/FroyoCatqwq/OneMoreFFmpeg/internal/core/errors"
	appcomp "github.com/FroyoCatqwq/OneMoreFFmpeg/internal/feature/completion"
	urfave "github.com/urfave/cli/v3"
)

func configureCompletionCommand(c *urfave.Command) {
	c.Hidden = false
	c.Usage = "generate dynamic shell completion or auto-install for current shell"
	c.ArgsUsage = "<bash|zsh|fish|pwsh|powershell|install|update|uninstall|detect>"
	c.Description = `Generate dynamic completion scripts or auto-detect and install completion
for the current shell.

Supported shells ONLY:
  bash        Bash
  zsh         Zsh
  fish        Fish
  pwsh        PowerShell 7+
  powershell  Windows PowerShell 5.1

Unsupported shells (including cmd and sh) are explicitly rejected.

Examples:
  one-more-ffmpeg completion install             # auto-detect current shell and install
  one-more-ffmpeg completion update              # refresh all already-installed shell completions
  one-more-ffmpeg completion detect              # show detected shell and target profile path
  one-more-ffmpeg completion bash                # print dynamic bash completion script
  one-more-ffmpeg completion pwsh                # print dynamic PowerShell 7 script
  one-more-ffmpeg completion powershell          # print dynamic Windows PowerShell 5 script`

	c.Commands = []*urfave.Command{
		completionScriptCommand("bash", nil, "output dynamic bash completion script"),
		completionScriptCommand("zsh", nil, "output dynamic zsh completion script"),
		completionScriptCommand("fish", nil, "output dynamic fish completion script"),
		completionScriptCommand("pwsh", []string{"pwsh7", "powershell7", "powershell-7", "pwsh-7"}, "output dynamic PowerShell 7 completion script"),
		completionScriptCommand("powershell", []string{"powershell5", "powershell-5", "winps", "windows-powershell"}, "output dynamic Windows PowerShell 5.1 completion script"),
		completionInstallCommand(),
		completionUpdateCommand(),
		completionUninstallCommand(),
		completionDetectCommand(),
	}

	c.ShellComplete = func(ctx context.Context, cmd *urfave.Command) {
		_, last := completionLastArgsCtx(ctx, cmd)
		if strings.HasPrefix(last, "-") {
			state, _ := completionStateFrom(ctx)
			printCommandFlagsCompletion(cmd, last, state.usedFlags)
			return
		}
		printCompletionItems(cmd, last, [][2]string{
			{"bash", "output dynamic bash completion script"},
			{"zsh", "output dynamic zsh completion script"},
			{"fish", "output dynamic fish completion script"},
			{"pwsh", "output dynamic PowerShell 7 completion script"},
			{"powershell", "output dynamic Windows PowerShell 5.1 completion script"},
			{"install", "auto-detect active shell and install dynamic completion"},
			{"update", "refresh all already-installed shell completion hooks"},
			{"uninstall", "remove installed dynamic completion hook"},
			{"detect", "detect the active shell and completion target path"},
		})
	}

	c.Action = func(ctx context.Context, cmd *urfave.Command) error {
		if err := rejectPlainTextUnderJSON(cmd); err != nil {
			return err
		}
		if cmd.NArg() > 1 {
			return apperrors.New(apperrors.E7001, "expected at most one shell argument").
				WithDetails(map[string]any{"args": cmd.Args().Slice(), "supported": appcomp.SupportedShells()})
		}
		if cmd.NArg() == 1 {
			shell := cmd.Args().First()
			script, err := appcomp.RenderScript(shell, resolveSelfExecutable())
			if err != nil {
				return err
			}
			_, err = fmt.Fprint(writerFor(cmd), script)
			return err
		}
		return urfave.DefaultShowSubcommandHelp(cmd)
	}

	// Ensure completion subcommands inherit the same writers and error handlers
	// configured on root (urfave creates the completion command during setup).
	if root := c.Root(); root != nil {
		var applyWriters func(*urfave.Command)
		applyWriters = func(node *urfave.Command) {
			node.Writer = root.Writer
			node.ErrWriter = root.ErrWriter
			node.OnUsageError = root.OnUsageError
			node.ExitErrHandler = root.ExitErrHandler
			node.ShellComplete = smartShellComplete(node.ShellComplete)
			for _, child := range node.Commands {
				applyWriters(child)
			}
		}
		applyWriters(c)
	}
}

func completionScriptCommand(shell string, aliases []string, usage string) *urfave.Command {
	return &urfave.Command{
		Name:    shell,
		Aliases: aliases,
		Usage:   usage,
		Action: func(ctx context.Context, cmd *urfave.Command) error {
			if err := rejectPlainTextUnderJSON(cmd); err != nil {
				return err
			}
			if err := rejectExtraArgs(cmd); err != nil {
				return err
			}
			script, err := appcomp.RenderScript(shell, resolveSelfExecutable())
			if err != nil {
				return err
			}
			_, err = fmt.Fprint(writerFor(cmd), script)
			return err
		},
	}
}

func completionInstallCommand() *urfave.Command {
	return completionManageCommand("install", "auto-detect active shell and install dynamic completion", true)
}

func completionUpdateCommand() *urfave.Command {
	return &urfave.Command{
		Name:      "update",
		Aliases:   []string{"refresh"},
		Usage:     "refresh all already-installed shell completion hooks (or a selected shell)",
		ArgsUsage: "[bash|zsh|fish|pwsh|powershell]",
		Flags: []urfave.Flag{
			&urfave.StringFlag{Name: "shell", Usage: "target shell: bash|zsh|fish|pwsh|powershell (omit to refresh all installed shells)"},
			&urfave.StringFlag{Name: "path", Usage: "override target shell profile/completion file path"},
			&urfave.BoolFlag{Name: "dry-run", Usage: "preview targets without writing files"},
		},
		ShellComplete: completeShellFlagOrArg,
		Action: func(ctx context.Context, cmd *urfave.Command) error {
			if err := rejectPlainTextUnderJSON(cmd); err != nil {
				return err
			}
			if cmd.NArg() > 1 {
				return apperrors.New(apperrors.E7001, "expected at most one shell argument").
					WithDetails(map[string]any{"args": cmd.Args().Slice(), "supported": appcomp.SupportedShells()})
			}
			shellFlag := strings.TrimSpace(cmd.String("shell"))
			if shellFlag != "" && cmd.NArg() == 1 {
				return apperrors.New(apperrors.E7001, "specify shell either as an argument or via --shell, not both")
			}
			shell := shellFlag
			if shell == "" && cmd.NArg() == 1 {
				shell = strings.TrimSpace(cmd.Args().First())
			}

			outcome, err := appcomp.RefreshInstalled(appcomp.RefreshOptions{
				Shell:          shell,
				Path:           cmd.String("path"),
				SelfExecutable: resolveSelfExecutable(),
				DryRun:         cmd.Bool("dry-run"),
			})
			if err != nil {
				return err
			}

			var out strings.Builder
			if len(outcome.Refreshed) == 0 {
				out.WriteString("update: no installed shell completion hooks found (run 'one-more-ffmpeg completion install' first)\n")
			} else {
				for _, res := range outcome.Refreshed {
					fmt.Fprintf(&out, "update: shell=%s path=%s dry_run=%v applied=%v changed=%v\n",
						res.Shell, res.TargetPath, res.DryRun, res.Applied, res.Changed)
				}
				if !cmd.Bool("dry-run") && outcome.ActiveReloadHint != "" {
					fmt.Fprintf(&out, "reload: %s\n", outcome.ActiveReloadHint)
				}
			}
			for _, w := range outcome.Warnings {
				fmt.Fprintf(&out, "warning: %s\n", w)
			}
			_, err = fmt.Fprint(writerFor(cmd), out.String())
			return err
		},
	}
}

func completionUninstallCommand() *urfave.Command {
	return completionManageCommand("uninstall", "remove managed dynamic completion hook for active or selected shell", false)
}

func completionManageCommand(name, usage string, install bool) *urfave.Command {
	return &urfave.Command{
		Name:      name,
		Usage:     usage,
		ArgsUsage: "[bash|zsh|fish|pwsh|powershell]",
		Flags: []urfave.Flag{
			&urfave.StringFlag{Name: "shell", Usage: "target shell: bash|zsh|fish|pwsh|powershell (auto-detected when omitted)"},
			&urfave.StringFlag{Name: "path", Usage: "override target shell profile/completion file path"},
			&urfave.BoolFlag{Name: "dry-run", Usage: "preview target path and action without writing files"},
		},
		ShellComplete: completeShellFlagOrArg,
		Action: func(ctx context.Context, cmd *urfave.Command) error {
			if err := rejectPlainTextUnderJSON(cmd); err != nil {
				return err
			}
			if cmd.NArg() > 1 {
				return apperrors.New(apperrors.E7001, "expected at most one shell argument").
					WithDetails(map[string]any{"args": cmd.Args().Slice(), "supported": appcomp.SupportedShells()})
			}
			shellFlag := strings.TrimSpace(cmd.String("shell"))
			if shellFlag != "" && cmd.NArg() == 1 {
				return apperrors.New(apperrors.E7001, "specify shell either as an argument or via --shell, not both")
			}
			shell := shellFlag
			if shell == "" && cmd.NArg() == 1 {
				shell = strings.TrimSpace(cmd.Args().First())
			}

			opts := appcomp.InstallOptions{
				Shell:          shell,
				Path:           cmd.String("path"),
				SelfExecutable: resolveSelfExecutable(),
				DryRun:         cmd.Bool("dry-run"),
			}
			var res appcomp.InstallResult
			var err error
			if install {
				res, err = appcomp.Install(opts)
			} else {
				res, err = appcomp.Uninstall(opts)
			}
			if err != nil {
				return err
			}

			var out strings.Builder
			fmt.Fprintf(&out, "%s: shell=%s source=%s path=%s dry_run=%v applied=%v changed=%v\n",
				name, res.Shell, res.DetectSource, res.TargetPath, res.DryRun, res.Applied, res.Changed)
			if install && !res.DryRun && res.ReloadHint != "" {
				fmt.Fprintf(&out, "reload: %s\n", res.ReloadHint)
			}
			_, err = fmt.Fprint(writerFor(cmd), out.String())
			return err
		},
	}
}

func completionDetectCommand() *urfave.Command {
	return &urfave.Command{
		Name:  "detect",
		Usage: "detect the active shell and show where completion would be installed",
		Action: func(ctx context.Context, cmd *urfave.Command) error {
			if err := rejectPlainTextUnderJSON(cmd); err != nil {
				return err
			}
			if err := rejectExtraArgs(cmd); err != nil {
				return err
			}
			det, err := appcomp.DetectShell(appcomp.DetectOptions{})
			if err != nil {
				return err
			}
			target, err := appcomp.TargetPath(det.Shell, "", "", "")
			if err != nil {
				return err
			}
			_, err = fmt.Fprintf(writerFor(cmd), "shell: %s\nsource: %s\ntarget: %s\n", det.Shell, det.Source, target)
			return err
		},
	}
}

func completeShellFlagOrArg(ctx context.Context, cmd *urfave.Command) {
	state, _ := completionStateFrom(ctx)
	prev, last := completionLastArgsCtx(ctx, cmd)
	alreadyHasShell := cmd.NArg() > 0 || state.usedFlags["--shell"]
	if prev == "--shell" || (!alreadyHasShell && !strings.HasPrefix(last, "-")) {
		prefix := last
		if prev == "--shell" && strings.HasPrefix(last, "-") {
			prefix = ""
		}
		printCompletionItems(cmd, prefix, [][2]string{
			{"bash", "Bash dynamic completion"},
			{"zsh", "Zsh dynamic completion"},
			{"fish", "Fish dynamic completion"},
			{"pwsh", "PowerShell 7+ dynamic completion"},
			{"powershell", "Windows PowerShell 5.1 dynamic completion"},
		})
		return
	}
	printCommandFlagsCompletion(cmd, last, state.usedFlags)
}
