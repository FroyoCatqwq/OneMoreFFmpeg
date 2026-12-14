package cli

import (
	"context"
	"fmt"
	"net/http"
	"os"
	"time"

	urfave "github.com/urfave/cli/v3"

	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/core/buildinfo"
	apperrors "github.com/FroyoCatqwq/OneMoreFFmpeg/internal/core/errors"
	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/core/model"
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
		Description: "Changelog: https://github.com/FroyoCatqwq/OneMoreFFmpeg/blob/main/docs/releases/CHANGELOG.md\nReleases:  https://github.com/FroyoCatqwq/OneMoreFFmpeg/releases",
		Flags: []urfave.Flag{
			&urfave.BoolFlag{Name: "check", Usage: "only check for updates without applying (default)"},
			&urfave.BoolFlag{Name: "apply", Usage: "actually download and install the update"},
			&urfave.BoolFlag{Name: "recover", Usage: "recover from a self-update interrupted by a crash"},
			&urfave.BoolFlag{Name: "prerelease", Usage: "include preview/prerelease builds (e.g. v1.2.14-pre1) alongside stable releases"},
			&urfave.StringFlag{Name: "channel", Usage: "release channel: stable or prerelease (default: auto; stable builds follow stable, prerelease builds follow prerelease+stable)"},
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
			rawChannel := cmd.String("channel")
			normChannel, err := selfupdate.NormalizeChannel(rawChannel)
			if err != nil {
				return err
			}
			if cmd.Bool("prerelease") && normChannel == selfupdate.ChannelStable {
				return apperrors.New(apperrors.E1001, "--prerelease and --channel stable are mutually exclusive")
			}
			if cmd.Bool("recover") && (cmd.Bool("prerelease") || normChannel != "") {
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
			httpClient, err := netpolicy.NewHTTPClientWithCA(timeout, netCfg.Proxy, netCfg.CAPath)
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

			if !jsonEnabled(cmd) && !quietEnabled(cmd) {
				stderr := stderrFrom(ctx)
				opts.Progress = func(label string, total int64) selfupdate.Progress {
					return output.NewProgress(stderr, label, total)
				}
			}
			// Binary downloads can take longer than the short API timeout; use
			// phase timeouts on the transport without capping total body transfer.
			applyTr, err := netpolicy.NewTransportWithCA(timeout, netCfg.Proxy, netCfg.CAPath)
			if err != nil {
				return err
			}
			opts.HTTPClient = &http.Client{Transport: applyTr}
			if err := opts.Apply(ctx, update); err != nil {
				return err
			}
			data.Applied = true
			data.Operations = []string{"download", "verify sha256", "replace executable"}
			human += fmt.Sprintf("applied update to %s\n", update.Version)
			return writeResult(cmd, "update", data, human)
		},
	}
}
