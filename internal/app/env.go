package app

import (
	"context"
	"path/filepath"

	apperrors "github.com/FroyoCatqwq/OneMoreFFmpeg/internal/core/errors"
	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/core/model"
	appenv "github.com/FroyoCatqwq/OneMoreFFmpeg/internal/feature/env"
	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/feature/journal"
	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/infra/lock"
	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/infra/platform"
)

// EnvWriteRequest configures an env set or env unset transaction.
type EnvWriteRequest struct {
	DataRoot        string
	SelfExecutable  string
	Add             bool
	Apply           bool
	NoPath          bool
	NoVariables     bool
	NoShellRC       bool
	LAECompat       bool
	System          bool
	AuthorizeSystem bool
	Store           platform.EnvStore
}

// WriteEnv authorizes system scope when needed, acquires the single DataRoot
// lock when Apply is true, and executes env set/unset.
func WriteEnv(ctx context.Context, req EnvWriteRequest) (model.EnvSetData, error) {
	if req.System {
		if err := platform.AuthorizeSystemScope(req.AuthorizeSystem, req.Apply); err != nil {
			return model.EnvSetData{}, err
		}
	}
	options := appenv.ApplyOptions{
		DataRoot:       req.DataRoot,
		SelfExecutable: req.SelfExecutable,
		Apply:          req.Apply,
		NoPath:         req.NoPath,
		NoVariables:    req.NoVariables,
		NoShellRC:      req.NoShellRC,
		LAECompat:      req.LAECompat,
		System:         req.System,
		Store:          req.Store,
	}
	if options.Apply {
		unlock, err := lock.DataRoot(req.DataRoot)
		if err != nil {
			return model.EnvSetData{}, err
		}
		defer unlock()
	}
	if req.Add {
		return appenv.Apply(ctx, options)
	}
	return appenv.Unset(ctx, options)
}

// RollbackEnv validates an env journal record and rolls it back under DataRoot lock.
func RollbackEnv(ctx context.Context, dataRoot, journalID string, apply bool) (model.EnvSetData, error) {
	return RollbackEnvWithSelf(ctx, dataRoot, journalID, "", apply)
}

// RollbackEnvWithSelf validates an env journal record and rolls it back under
// DataRoot lock, pinning Windows self-alias/shim rollback targets to selfExecutable's
// directory when non-empty.
func RollbackEnvWithSelf(ctx context.Context, dataRoot, journalID, selfExecutable string, apply bool) (model.EnvSetData, error) {
	return rollbackEnv(ctx, dataRoot, journalID, selfExecutable, apply, nil)
}

// RollbackEnvWithStore validates an env journal record and rolls it back using
// an injectable EnvStore under the DataRoot lock.
func RollbackEnvWithStore(ctx context.Context, dataRoot, journalID string, apply bool, store platform.EnvStore) (model.EnvSetData, error) {
	return rollbackEnv(ctx, dataRoot, journalID, "", apply, store)
}

func rollbackEnv(ctx context.Context, dataRoot, journalID, selfExecutable string, apply bool, store platform.EnvStore) (model.EnvSetData, error) {
	if journalID == "" {
		return model.EnvSetData{}, apperrors.New(apperrors.E6005, "--journal id is required for rollback")
	}
	record, err := journal.Read(filepath.Join(dataRoot, "journal"), journalID)
	if err != nil {
		return model.EnvSetData{}, err
	}
	if record.Action != "env-set" && record.Action != "env-unset" {
		return model.EnvSetData{}, apperrors.New(apperrors.E7001, "journal is not an env transaction").
			WithDetails(map[string]any{"action": record.Action})
	}
	if record.Status == journal.StatusRolledBack {
		return model.EnvSetData{}, apperrors.New(apperrors.E7001, "journal was already rolled back")
	}
	if !apply {
		return model.EnvSetData{
			Schema:            model.EnvSetSchema,
			DryRun:            true,
			Applied:           false,
			Operations:        []string{},
			JournalID:         journalID,
			RollbackSupported: true,
		}, nil
	}
	unlock, err := lock.DataRoot(dataRoot)
	if err != nil {
		return model.EnvSetData{}, err
	}
	defer unlock()
	return appenv.RollbackWithOptions(ctx, appenv.RollbackOptions{
		DataRoot:       dataRoot,
		JournalID:      journalID,
		SelfExecutable: selfExecutable,
		Store:          store,
	})
}
