package env

import (
	"context"
	"errors"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	apperrors "github.com/FroyoCatqwq/OneMoreFFmpeg/internal/core/errors"
	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/core/model"
	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/feature/journal"
	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/infra/platform"
)

type ApplyOptions struct {
	DataRoot       string
	SelfExecutable string
	Apply          bool
	NoPath         bool
	NoVariables    bool
	NoShellRC      bool
	LAECompat      bool
	System         bool
	Store          platform.EnvStore
	Now            func() time.Time
}

const (
	shellRCMarkerStart = "# >>> OneMoreFFmpeg >>>"
	shellRCMarkerEnd   = "# <<< OneMoreFFmpeg <<<"
	shimMarker         = "# OneMoreFFmpeg managed shim"
	winShimMarker      = "rem OneMoreFFmpeg managed shim"
)

type envAction struct {
	description string
	apply       func() error
	undo        func() error
}

type envPlan struct {
	operations []string
	warnings   []model.Warning
	details    map[string]string
	actions    []envAction
	store      platform.EnvStore
}

// Apply manages the user/system PATH, variables, shims and shell profiles.
func Apply(ctx context.Context, opts ApplyOptions) (model.EnvSetData, error) {
	return runEnvTransaction(ctx, opts, "env-set", true)
}

// Unset removes managed PATH entries, variables, shims and shell profile blocks.
func Unset(ctx context.Context, opts ApplyOptions) (model.EnvSetData, error) {
	return runEnvTransaction(ctx, opts, "env-unset", false)
}

func runEnvTransaction(ctx context.Context, opts ApplyOptions, action string, add bool) (model.EnvSetData, error) {
	// v0.6.x: the transaction writes files and shells out; a cancelled context
	// must stop it before the first mutation instead of being ignored.
	if err := ctx.Err(); err != nil {
		return model.EnvSetData{}, err
	}
	if !filepath.IsAbs(opts.DataRoot) {
		return model.EnvSetData{}, apperrors.New(apperrors.E7001, "data root must be absolute")
	}
	if opts.System && opts.Apply && !platform.IsElevated() {
		return model.EnvSetData{}, apperrors.New(apperrors.E6003,
			"system scope requires elevation; run as Administrator/root (e.g. sudo)").
			WithDetails(map[string]any{"elevated": false})
	}
	plan, err := buildEnvPlan(opts, add)
	if err != nil {
		return model.EnvSetData{}, err
	}
	result := model.EnvSetData{
		Schema:            model.EnvSetSchema,
		DryRun:            !opts.Apply,
		Operations:        plan.operations,
		RollbackSupported: opts.Apply,
	}
	if !opts.Apply {
		return result, nil
	}

	journalDir := filepath.Join(opts.DataRoot, "journal")
	id := journal.NewID()
	record := journal.Record{
		ID: id, Action: action, Status: journal.StatusPending,
		Target: opts.DataRoot, Details: copyDetails(plan.details),
	}
	if err := journal.Write(journalDir, record); err != nil {
		return result, err
	}
	// Keep the original error FIRST (so Code, exit code and Details do not move),
	// while surfacing any undo failure in the journal, Cause and error chain.
	fail := func(cause, undoErr error) (model.EnvSetData, error) {
		record.Status = journal.StatusFailed
		record.Details = copyDetails(plan.details)
		record.Details["error"] = cause.Error()
		if undoErr != nil {
			record.Details["undo_error"] = undoErr.Error()
		}
		if writeErr := journal.Write(journalDir, record); writeErr != nil {
			undoErr = errors.Join(undoErr, writeErr)
		}
		if undoErr == nil {
			return result, cause
		}
		if typed, ok := apperrors.As(cause); ok {
			typed.Cause = strings.TrimSpace(typed.Cause + "; rollback failed: " + undoErr.Error())
		}
		return result, errors.Join(cause, undoErr)
	}

	for index, step := range plan.actions {
		if err := step.apply(); err != nil {
			return fail(err, undoAppliedActions(plan, index))
		}
		record.Details = copyDetails(plan.details)
		if err := journal.Write(journalDir, record); err != nil {
			return fail(err, undoAppliedActions(plan, index+1))
		}
	}
	if runtime.GOOS == "windows" {
		if err := platform.NotifyEnvChange(); err != nil {
			return fail(err, undoEnvPlan(plan))
		}
	}
	record.Status = journal.StatusCommitted
	record.Details = copyDetails(plan.details)
	if err := journal.Write(journalDir, record); err != nil {
		return fail(err, undoEnvPlan(plan))
	}
	result.Applied = true
	result.JournalID = id
	result.Operations = plan.operations
	result.Warnings = plan.warnings
	return result, nil
}

func buildEnvPlan(opts ApplyOptions, add bool) (*envPlan, error) {
	plan := &envPlan{details: map[string]string{}, operations: []string{}}
	plan.details["scope"] = map[bool]string{true: "system", false: "user"}[opts.System]
	if runtime.GOOS == "windows" {
		return buildWindowsEnvPlan(opts, add, plan)
	}
	return buildPosixEnvPlan(opts, add, plan)
}

func normalizedSelfExecutable(raw string) (exe string, dir string) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" || !filepath.IsAbs(trimmed) {
		return "", ""
	}
	clean := filepath.Clean(trimmed)
	if real, err := filepath.EvalSymlinks(clean); err == nil && filepath.IsAbs(real) {
		clean = filepath.Clean(real)
	}
	return clean, filepath.Dir(clean)
}

func managedVariables(lae bool) []string {
	names := []string{"ONE_MORE_FFMPEG_DIR", "FFMPEG_DIR"}
	if lae {
		names = append(names, "LAE_FFMPEG_DIR")
	}
	return names
}

func journalDirFor(opts ApplyOptions) string { return filepath.Join(opts.DataRoot, "journal") }
