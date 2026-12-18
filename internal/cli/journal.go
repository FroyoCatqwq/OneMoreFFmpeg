package cli

import (
	"context"
	"fmt"
	"path/filepath"
	"strings"

	urfave "github.com/urfave/cli/v3"

	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/app"
	apperrors "github.com/FroyoCatqwq/OneMoreFFmpeg/internal/core/errors"
	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/core/model"
	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/feature/journal"
	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/infra/paths"
)

func journalCommand() *urfave.Command {
	return &urfave.Command{
		Name:  "journal",
		Usage: "inspect and roll back install/environment transactions",
		Commands: []*urfave.Command{
			journalListCommand(),
			journalRollbackCommand(),
		},
		Action: func(ctx context.Context, cmd *urfave.Command) error {
			if cmd.NArg() > 0 {
				return apperrors.New(apperrors.E7001, "unknown journal subcommand")
			}
			if err := rejectPlainTextUnderJSON(cmd); err != nil {
				return err
			}
			return urfave.DefaultShowSubcommandHelp(cmd)
		},
	}
}

func journalListCommand() *urfave.Command {
	return &urfave.Command{
		Name:  "list",
		Usage: "list transaction journals",
		Action: func(ctx context.Context, cmd *urfave.Command) error {
			if err := rejectExtraArgs(cmd); err != nil {
				return err
			}
			dataRoot, err := paths.DataRoot()
			if err != nil {
				return err
			}
			records, err := journal.List(filepath.Join(dataRoot, "journal"))
			if err != nil {
				return err
			}
			result := model.JournalListData{Schema: model.JournalListSchema, Records: []model.JournalEntry{}, Pending: []string{}}
			for _, record := range records {
				result.Records = append(result.Records, model.JournalEntry{
					ID: record.ID, Action: record.Action, Status: record.Status,
					Target: record.Target, CreatedAt: record.CreatedAt, UpdatedAt: record.UpdatedAt,
				})
				if record.Status == journal.StatusPending || record.Status == journal.StatusFailed {
					result.Pending = append(result.Pending, record.ID)
				}
			}
			var human strings.Builder
			fmt.Fprintf(&human, "journals: %d pending=%d\n", len(result.Records), len(result.Pending))
			for _, rec := range result.Records {
				fmt.Fprintf(&human, "  - %s  %-10s  %-11s  %s\n", rec.ID, rec.Action, rec.Status, emptyAs(rec.Target, "-"))
			}
			return writeResult(cmd, "journal.list", result, human.String())
		},
	}
}

func journalRollbackCommand() *urfave.Command {
	return &urfave.Command{
		Name:  "rollback",
		Usage: "roll back one install/uninstall/env transaction",
		Flags: []urfave.Flag{
			&urfave.StringFlag{Name: "journal", Usage: "journal id"},
			&urfave.BoolFlag{Name: "apply", Usage: "actually roll back (default is dry-run)"},
		},
		Action: func(ctx context.Context, cmd *urfave.Command) error {
			if err := rejectExtraArgs(cmd); err != nil {
				return err
			}
			dataRoot, err := paths.DataRoot()
			if err != nil {
				return err
			}
			result, err := app.RollbackJournalWithSelf(ctx, dataRoot, cmd.String("journal"), resolveSelfExecutable(), cmd.Bool("apply"))
			if err != nil {
				return err
			}
			return writeResult(cmd, "journal.rollback", result, result.Detail+"\n")
		},
	}
}
