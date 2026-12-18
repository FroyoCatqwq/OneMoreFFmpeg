package app

import (
	"context"
	"fmt"
	"path/filepath"

	apperrors "github.com/FroyoCatqwq/OneMoreFFmpeg/internal/core/errors"
	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/core/model"
	appenv "github.com/FroyoCatqwq/OneMoreFFmpeg/internal/feature/env"
	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/feature/install"
	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/feature/journal"
	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/infra/lock"
)

// RollbackJournal validates a journal record, returns a dry-run preview when
// apply is false, or acquires the DataRoot transaction lock and rolls back
// either an env or install/uninstall transaction.
func RollbackJournal(ctx context.Context, dataRoot, journalID string, apply bool) (model.JournalActionData, error) {
	return RollbackJournalWithSelf(ctx, dataRoot, journalID, "", apply)
}

// RollbackJournalWithSelf behaves like RollbackJournal while pinning Windows
// env alias/shim rollback paths to selfExecutable's directory when non-empty.
func RollbackJournalWithSelf(ctx context.Context, dataRoot, journalID, selfExecutable string, apply bool) (model.JournalActionData, error) {
	if journalID == "" {
		return model.JournalActionData{}, apperrors.New(apperrors.E6005, "--journal id is required for rollback")
	}
	journalDir := filepath.Join(dataRoot, "journal")
	record, err := journal.Read(journalDir, journalID)
	if err != nil {
		return model.JournalActionData{}, err
	}
	if record.Status == journal.StatusRolledBack {
		return model.JournalActionData{}, apperrors.New(apperrors.E7001, "journal was already rolled back")
	}
	switch record.Action {
	case "env-set", "env-unset", "install", "uninstall":
	default:
		return model.JournalActionData{}, apperrors.New(apperrors.E7001, "journal action cannot be rolled back").
			WithDetails(map[string]any{"action": record.Action})
	}
	if !apply {
		return model.JournalActionData{
			Schema:    model.JournalActionSchema,
			JournalID: journalID,
			Action:    record.Action,
			Applied:   false,
			Detail:    "dry-run (use --apply to roll back)",
		}, nil
	}

	unlock, err := lock.DataRoot(dataRoot)
	if err != nil {
		return model.JournalActionData{}, err
	}
	defer unlock()

	if ctxErr := ctx.Err(); ctxErr != nil {
		return model.JournalActionData{}, apperrors.ContextError(ctxErr, apperrors.E6005, apperrors.E9004,
			"journal rollback timed out", "context canceled")
	}
	// Re-read under lock so concurrent rollbacks cannot run twice on a stale snapshot.
	record, err = journal.Read(journalDir, journalID)
	if err != nil {
		return model.JournalActionData{}, err
	}
	if record.Status == journal.StatusRolledBack {
		return model.JournalActionData{}, apperrors.New(apperrors.E7001, "journal was already rolled back")
	}
	switch record.Action {
	case "env-set", "env-unset", "install", "uninstall":
	default:
		return model.JournalActionData{}, apperrors.New(apperrors.E7001, "journal action cannot be rolled back").
			WithDetails(map[string]any{"action": record.Action})
	}

	detail := ""
	switch record.Action {
	case "env-set", "env-unset":
		result, err := appenv.RollbackWithOptions(ctx, appenv.RollbackOptions{
			DataRoot:       dataRoot,
			JournalID:      journalID,
			SelfExecutable: selfExecutable,
		})
		if err != nil {
			return model.JournalActionData{}, err
		}
		detail = fmt.Sprintf("%d operations restored", len(result.Operations))
	case "install", "uninstall":
		detail, err = install.Rollback(dataRoot, record)
		if err != nil {
			return model.JournalActionData{}, err
		}
		record.Status = journal.StatusRolledBack
		if err := journal.Write(journalDir, record); err != nil {
			return model.JournalActionData{}, err
		}
	}
	return model.JournalActionData{
		Schema:    model.JournalActionSchema,
		JournalID: journalID,
		Action:    record.Action,
		Applied:   true,
		Detail:    detail,
	}, nil
}
