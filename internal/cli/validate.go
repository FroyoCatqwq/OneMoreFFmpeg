package cli

import (
	"context"
	"fmt"
	"strings"

	urfave "github.com/urfave/cli/v3"

	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/core/model"
	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/engine"
)

func validateCommand() *urfave.Command {
	flags := NewFlagSet(
		TargetSelectFlags("validate a previously detected installation id"),
		DiscoverySourceFlags(),
	).Build()
	return &urfave.Command{
		Name:  "validate",
		Usage: "validate one FFmpeg installation (read-only)",
		Flags: flags,
		Action: func(ctx context.Context, cmd *urfave.Command) error {
			if err := rejectExtraArgs(cmd); err != nil {
				return err
			}
			opts, err := parseDetectOptions(cmd, false)
			if err != nil {
				return err
			}
			// validate is an authoritative real-time integrity check: never read or
			// write probe cache so binary corruption, DLL breakage, or permission
			// changes are detected immediately.
			opts.NoCache = true
			opts.WriteCache = false
			dir := strings.TrimSpace(cmd.String("dir"))
			ffmpegPath := strings.TrimSpace(cmd.String("ffmpeg"))
			id := strings.TrimSpace(cmd.String("installation-id"))

			selected, reports, err := selectTargetInstallation(ctx, cmd, opts, "validate", dir, ffmpegPath, id, false)
			if err != nil {
				return err
			}
			res, err := engineFrom(ctx).Validate(ctx, engine.ValidateRequest{
				Installation: &selected,
				Reports:      reports,
			})
			if err != nil {
				return err
			}
			return writeResult(cmd, "validate", res.Report, formatValidateHuman(res.Report, res.Installation))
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
