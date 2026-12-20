package engine

import (
	"context"

	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/app"
	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/core/model"
)

func (c *Core) Install(ctx context.Context, req app.InstallRequest) (model.InstallData, error) {
	return app.InstallRelease(ctx, req)
}

func (c *Core) OneKeyInstall(ctx context.Context, req app.OneKeyInstallRequest) (app.OneKeyInstallResult, error) {
	return app.OneKeyInstall(ctx, req)
}

func (c *Core) Upgrade(ctx context.Context, req app.UpgradeRequest) (app.UpgradeResult, error) {
	return app.Upgrade(ctx, req)
}

func (c *Core) Uninstall(_ context.Context, req app.UninstallRequest) (model.UninstallData, error) {
	return app.Uninstall(req)
}

func (c *Core) WriteEnv(ctx context.Context, req app.EnvWriteRequest) (model.EnvSetData, error) {
	return app.WriteEnv(ctx, req)
}

func (c *Core) RollbackEnv(ctx context.Context, dataRoot, journalID, selfExecutable string, apply bool) (model.EnvSetData, error) {
	return app.RollbackEnvWithSelf(ctx, dataRoot, journalID, selfExecutable, apply)
}

func (c *Core) RollbackJournal(ctx context.Context, dataRoot, journalID string, apply bool) (model.JournalActionData, error) {
	return app.RollbackJournal(ctx, dataRoot, journalID, apply)
}

func (c *Core) ListManaged(_ context.Context, dataRoot string) ([]app.ManagedInstallation, error) {
	return app.ListManagedInstallations(c.resolveDataRoot(dataRoot))
}
