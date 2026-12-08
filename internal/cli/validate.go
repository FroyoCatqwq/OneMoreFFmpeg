package cli

import (
	"context"
	"fmt"
	"strings"

	urfave "github.com/urfave/cli/v3"

	apperrors "github.com/FroyoCatqwq/OneMoreFFmpeg/internal/core/errors"
	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/core/model"
)

func validateCommand() *urfave.Command {
	flags := append(detectionFlags(),
		&urfave.StringFlag{
			Name:  "ffmpeg",
			Usage: "explicit ffmpeg executable path (alternative to --dir)",
		},
		&urfave.StringFlag{
			Name:  "installation-id",
			Usage: "validate a previously detected installation id",
		},
	)
	return &urfave.Command{
		Name:  "validate",
		Usage: "validate one FFmpeg installation (read-only)",
		Flags: flags,
		Action: func(ctx context.Context, cmd *urfave.Command) error {
			if err := rejectExtraArgs(cmd); err != nil {
				return err
			}
			if cmd.Bool("no-validate") {
				return apperrors.New(apperrors.E7001, "validate cannot skip validation; remove --no-validate")
			}
			opts, err := parseDetectOptions(cmd, false)
			if err != nil {
				return err
			}
			dir := strings.TrimSpace(cmd.String("dir"))
			ffmpegPath := strings.TrimSpace(cmd.String("ffmpeg"))
			id := strings.TrimSpace(cmd.String("installation-id"))
			if err := rejectPathDiscoveryConflictInChain(cmd, dir, ffmpegPath); err != nil {
				return err
			}
			if id != "" && (cmd.Bool("scan") || cmd.Bool("recursive") || len(parseRoots(cmd.String("roots"))) > 0) {
				return apperrors.New(apperrors.E7001, "--installation-id cannot be combined with --scan, --recursive or --roots")
			}

			selected, reports, err := selectTargetInstallation(ctx, cmd, opts, "validate", dir, ffmpegPath, id, false)
			if err != nil {
				return err
			}
			report, ok := reports[selected.ID]
			if !ok {
				return apperrors.New(apperrors.E9001, "validation report missing")
			}
			return writeResult(cmd, "validate", report, formatValidateHuman(report, selected))
		},
	}
}

func formatValidateHuman(report model.ValidateData, inst model.Installation) string {
	var b strings.Builder
	fmt.Fprintf(&b, "validate: %s status=%s", report.InstallationID, report.Status)
	if inst.Version != "" {
		fmt.Fprintf(&b, " version=%s", inst.Version)
	}
	if inst.FFmpeg != "" {
		fmt.Fprintf(&b, " (%s)", inst.FFmpeg)
	}
	b.WriteByte('\n')
	for _, chk := range report.Checks {
		mark := "ok"
		if !chk.OK {
			mark = "fail"
		}
		if chk.Detail != "" {
			fmt.Fprintf(&b, "  - %s: %s (%s)\n", chk.Name, mark, chk.Detail)
		} else {
			fmt.Fprintf(&b, "  - %s: %s\n", chk.Name, mark)
		}
	}
	for _, w := range report.Warnings {
		fmt.Fprintf(&b, "warning: %s: %s\n", w.Code, w.Message)
	}
	return b.String()
}
