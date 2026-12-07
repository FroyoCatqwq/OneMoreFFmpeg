package cli

import (
	"context"
	"fmt"
	"strings"

	urfave "github.com/urfave/cli/v3"

	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/app"
	apperrors "github.com/FroyoCatqwq/OneMoreFFmpeg/internal/core/errors"
	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/core/model"
	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/infra/paths"
)

func uninstallCommand() *urfave.Command {
	return &urfave.Command{
		Name:  "uninstall",
		Usage: "remove one managed installation (dry-run by default)",
		Flags: []urfave.Flag{
			&urfave.StringFlag{Name: "root", Usage: "installation root under <data-root>/apps"},
			&urfave.StringFlag{Name: "release", Usage: "release JSON used to locate the install directory"},
			&urfave.StringFlag{Name: "provider", Usage: "provider id (with --release-tag)"},
			&urfave.StringFlag{Name: "release-tag", Usage: "release tag (with --provider)"},
			&urfave.BoolFlag{Name: "apply", Usage: "actually delete (default is dry-run)"},
		},
		Action: func(ctx context.Context, cmd *urfave.Command) error {
			if err := rejectExtraArgs(cmd); err != nil {
				return err
			}
			dataRoot, err := paths.DataRoot()
			if err != nil {
				return err
			}
			rootFlag := strings.TrimSpace(cmd.String("root"))
			releaseFlag := strings.TrimSpace(cmd.String("release"))
			providerFlag := cmd.String("provider")
			tagFlag := cmd.String("release-tag")

			locators := 0
			if rootFlag != "" {
				locators++
			}
			if releaseFlag != "" {
				locators++
			}
			if providerFlag != "" || tagFlag != "" {
				locators++
			}
			if locators > 1 {
				return apperrors.New(apperrors.E7001,
					"use exactly one of --root, --release, or --provider with --release-tag")
			}

			var release *model.Release
			if releaseFlag != "" {
				loaded, err := loadReleaseFile(releaseFlag)
				if err != nil {
					return err
				}
				release = &loaded
			}

			data, err := app.Uninstall(app.UninstallRequest{
				DataRoot:   dataRoot,
				Root:       rootFlag,
				Release:    release,
				Provider:   providerFlag,
				ReleaseTag: tagFlag,
				Apply:      cmd.Bool("apply"),
			})
			if err != nil {
				return err
			}
			if data.DryRun {
				return writeResult(cmd, "uninstall", data, "dry-run (use --apply to delete)\nroot: "+data.RootDir+"\n")
			}
			return writeResult(cmd, "uninstall", data, fmt.Sprintf("quarantined %s (rollback: journal rollback --journal %s)\n", data.RootDir, data.JournalID))
		},
	}
}
