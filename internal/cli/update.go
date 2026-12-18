package cli

import (
	"context"
	"fmt"
	"net/http"
	"os"
	"os/exec"
	"strings"
	"time"

	urfave "github.com/urfave/cli/v3"

	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/core/buildinfo"
	apperrors "github.com/FroyoCatqwq/OneMoreFFmpeg/internal/core/errors"
	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/core/model"
	appcomp "github.com/FroyoCatqwq/OneMoreFFmpeg/internal/feature/completion"
	appenv "github.com/FroyoCatqwq/OneMoreFFmpeg/internal/feature/env"
	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/feature/selfupdate"
	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/infra/netpolicy"
	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/infra/output"
)

// updateCommand exposes the self-update feature. Default is a dry-run check;
// --apply performs the download + verified replacement.
func updateCommand(info buildinfo.Info) *urfave.Command {
	return &urfave.Command{
		Name:        "update",
		Usage:       "check for a newer OneMoreFFmpeg and optionally self-update (default: dry-run)",
		Description: "Changelog: https://github.com/FroyoCatqwq/OneMoreFFmpeg/blob/stable/docs/releases/CHANGELOG.md\nReleases:  https://github.com/FroyoCatqwq/OneMoreFFmpeg/releases",
		Flags: []urfave.Flag{
			&urfave.BoolFlag{Name: "check", Usage: "only check for updates without applying (default)"},
			&urfave.BoolFlag{Name: "apply", Usage: "actually download and install the update"},
			&urfave.BoolFlag{Name: "recover", Usage: "recover from a self-update interrupted by a crash"},
			&urfave.BoolFlag{Name: "prerelease", Usage: "include preview/prerelease builds (e.g. v1.2.14-pre1) alongside stable releases"},
			&urfave.StringFlag{Name: "channel", Usage: "release channel: stable or prerelease (default: auto; stable builds follow stable, prerelease builds follow prerelease+stable)"},
			&urfave.BoolFlag{Name: "no-completion-refresh", Usage: "skip automatic refresh of installed shell completions after --apply"},
		},
		Action: func(ctx context.Context, cmd *urfave.Command) error {
			if err := rejectExtraArgs(cmd); err != nil {
				return err
			}
			if cmd.Bool("apply") && cmd.Bool("check") {
				return apperrors.New(apperrors.E1001, "--apply and --check are mutually exclusive")
			}
			if cmd.Bool("recover") && (cmd.Bool("apply") || cmd.Bool("check")) {
				return apperrors.New(apperrors.E1001, "--recover cannot be combined with --apply or --check")
			}
			cfg := configFrom(ctx)
			rawChannel := cmd.String("channel")
			if !cmd.IsSet("channel") && !cmd.Bool("prerelease") && !cmd.Bool("recover") && rawChannel == "" {
				rawChannel = strings.TrimSpace(cfg.Update.Channel)
			}
			normChannel, err := selfupdate.NormalizeChannel(rawChannel)
			if err != nil {
				return err
			}
			if cmd.Bool("prerelease") && normChannel == selfupdate.ChannelStable {
				return apperrors.New(apperrors.E1001, "--prerelease and --channel stable are mutually exclusive")
			}
			if cmd.Bool("recover") && (cmd.Bool("prerelease") || (cmd.IsSet("channel") && normChannel != "")) {
				return apperrors.New(apperrors.E1001, "--recover cannot be combined with --prerelease or --channel")
			}
			exe, err := os.Executable()
			if err != nil {
				return apperrors.New(apperrors.E9003, "cannot determine executable path").WithCause(err.Error())
			}
			netCfg, err := networkConfigFor(ctx, cmd)
			if err != nil {
				return err
			}
			timeout, _ := time.ParseDuration(netCfg.Timeout)
			httpClient, err := netpolicy.NewHTTPClientWithConfig(timeout, netCfg.Proxy, netCfg.CAPath, netCfg.HTTP3Enabled())
			if err != nil {
				return err
			}
			opts := selfupdate.Options{
				CurrentVersion:    info.Version,
				Executable:        exe,
				HTTPClient:        httpClient,
				GitHubAPI:         netCfg.GitHubAPI,
				Proxy:             netCfg.Proxy,
				GitHubMirror:      netCfg.GitHubMirror,
				MaxAttempts:       netCfg.MaxAttempts,
				Channel:           normChannel,
				IncludePrerelease: cmd.Bool("prerelease"),
				Warn:              warnToStderr(ctx),
			}
			effectiveChannel := opts.EffectiveChannel()
			data := model.UpdateData{
				Schema:         model.UpdateSchema,
				CurrentVersion: info.Version,
				Channel:        effectiveChannel,
				ChangelogURL:   opts.ChangelogURL(),
			}
			if cmd.Bool("recover") {
				data.Channel = ""
				disposition, err := opts.Recover()
				if err != nil {
					return err
				}
				data.Recovered = disposition
				data.Operations = []string{"recover: " + disposition}
				return writeResult(cmd, "update", data, fmt.Sprintf("recover: %s\nchangelog: %s\n", disposition, opts.ChangelogURL()))
			}
			if cmd.Bool("apply") {
				_ = opts.CleanupCommittedBackup()
			}
			update, err := opts.Check(ctx)
			if err != nil {
				return err
			}
			data.UpdateAvailable = update != nil
			if update != nil {
				data.LatestVersion = update.Version
				data.Prerelease = update.Prerelease
				data.AssetName = update.AssetName
				data.ReleaseURL = update.ReleaseURL
			}
			human := fmt.Sprintf("current: %s (channel: %s)\n", info.Version, effectiveChannel)
			if update == nil {
				human += "already up to date\n"
				if effectiveChannel == selfupdate.ChannelStable {
					human += "hint: pass --prerelease (or --channel prerelease) to also check preview releases\n"
				}
				human += fmt.Sprintf("changelog: %s\nreleases: %s\n", opts.ChangelogURL(), opts.ReleasesURL())
				data.Operations = []string{"check: up to date"}
				return writeResult(cmd, "update", data, human)
			}
			preTag := ""
			if update.Prerelease {
				preTag = " [prerelease]"
			}
			human += fmt.Sprintf("update available: %s%s (%s)\n", update.Version, preTag, update.ReleaseURL)
			human += fmt.Sprintf("release notes: %s\nchangelog: %s\n", update.ReleaseURL, opts.ChangelogURL())
			if !cmd.Bool("apply") {
				human += "dry run: pass --apply to install\n"
				data.Operations = []string{"check: update available"}
				return writeResult(cmd, "update", data, human)
			}

			if shouldEmitStderrProgress(cmd) {
				stderr := stderrFrom(ctx)
				opts.Progress = func(label string, total int64) selfupdate.Progress {
					return output.NewProgress(stderr, label, total)
				}
			}
			// Binary downloads can take longer than the short API timeout; use
			// phase timeouts on the transport without capping total body transfer.
			applyTr, err := netpolicy.NewRoundTripperWithConfig(timeout, netCfg.Proxy, netCfg.CAPath, netCfg.HTTP3Enabled())
			if err != nil {
				return err
			}
			opts.HTTPClient = &http.Client{Transport: applyTr}
			hadWindowsAliasOrShim := appenv.HasManagedWindowsSelfAliasOrShim(exe)
			if err := opts.Apply(ctx, update); err != nil {
				return err
			}
			data.Applied = true
			data.Operations = []string{"download", "verify sha256", "replace executable"}
			human += fmt.Sprintf("applied update to %s\n", update.Version)
			if hadWindowsAliasOrShim {
				if op, syncErr := appenv.SyncWindowsSelfAlias(exe); syncErr == nil && op != "" {
					data.Operations = append(data.Operations, op)
					human += fmt.Sprintf("windows alias updated: %s\n", op)
				} else if syncErr != nil {
					warnToStderr(ctx)("windows self-alias refresh warning: " + syncErr.Error())
				}
			}
			shouldRefreshCompletions := cfg.Update.ShouldRefreshCompletions()
			if cmd.IsSet("no-completion-refresh") {
				shouldRefreshCompletions = !cmd.Bool("no-completion-refresh")
			}
			if shouldRefreshCompletions {
				refreshedShells, reloadHint, warnMsg := refreshCompletionsAfterUpdate(ctx, exe)
				if len(refreshedShells) > 0 {
					summary := strings.Join(refreshedShells, ", ")
					data.Operations = append(data.Operations, "refresh completions: "+summary)
					human += fmt.Sprintf("completions updated: %s\n", summary)
					if reloadHint != "" {
						human += fmt.Sprintf("reload completion: %s\n", reloadHint)
					}
				}
				if warnMsg != "" {
					warnToStderr(ctx)("shell completion refresh warning: " + warnMsg)
				}
			}
			return writeResult(cmd, "update", data, human)
		},
	}
}

// refreshCompletionsAfterUpdate invokes the newly installed binary's
// `completion update` subcommand so updated completion hooks/scripts take
// effect immediately, falling back to in-process refresh if needed.
func refreshCompletionsAfterUpdate(ctx context.Context, exe string) (shells []string, reloadHint, warnMsg string) {
	subCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()

	if exe != "" {
		proc := exec.CommandContext(subCtx, exe, "completion", "update", "--quiet")
		if out, err := proc.Output(); err == nil {
			for line := range strings.SplitSeq(strings.ReplaceAll(string(out), "\r\n", "\n"), "\n") {
				trimmed := strings.TrimSpace(line)
				if strings.HasPrefix(trimmed, "update: shell=") {
					rest := strings.TrimPrefix(trimmed, "update: shell=")
					if sh, _, ok := strings.Cut(rest, " "); ok && sh != "" {
						shells = append(shells, sh)
					}
				} else if strings.HasPrefix(trimmed, "reload: ") {
					reloadHint = strings.TrimSpace(strings.TrimPrefix(trimmed, "reload: "))
				}
			}
			return shells, reloadHint, ""
		}
	}

	outcome, err := appcomp.RefreshInstalled(appcomp.RefreshOptions{
		SelfExecutable: exe,
	})
	if err != nil {
		return nil, "", err.Error()
	}
	for _, r := range outcome.Refreshed {
		shells = append(shells, r.Shell)
	}
	if len(outcome.Warnings) > 0 {
		warnMsg = strings.Join(outcome.Warnings, "; ")
	}
	return shells, outcome.ActiveReloadHint, warnMsg
}
