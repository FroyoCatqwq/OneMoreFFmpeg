package env

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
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
	DataRoot    string
	Apply       bool
	NoPath      bool
	NoVariables bool
	NoShellRC   bool
	LAECompat   bool
	System      bool
	Store       platform.EnvStore
	Now         func() time.Time
}

const (
	shellRCMarkerStart = "# >>> OneMoreFFmpeg >>>"
	shellRCMarkerEnd   = "# <<< OneMoreFFmpeg <<<"
	shimMarker         = "# OneMoreFFmpeg managed shim"
)

type envAction struct {
	description string
	apply       func() error
	undo        func() error
}

type envPlan struct {
	operations []string
	details    map[string]string
	actions    []envAction
	store      platform.EnvStore
}

// Apply manages the user PATH/variables (Windows) or shims (Linux).
func Apply(ctx context.Context, opts ApplyOptions) (model.EnvSetData, error) {
	return runEnvTransaction(ctx, opts, "env-set", true)
}

// Unset removes managed PATH entries, variables and shims.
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
	// A rollback failure used to be dropped entirely: the CLI reported the
	// original error and the user never learned that PATH / shims / .profile
	// were left half-changed. Keep the original error FIRST (so Code, exit code
	// and Details do not move), but surface the undo failure in the journal,
	// in Cause and in the error chain.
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
	return result, nil
}

func buildEnvPlan(opts ApplyOptions, add bool) (envPlan, error) {
	plan := envPlan{details: map[string]string{}, operations: []string{}}
	plan.details["scope"] = map[bool]string{true: "system", false: "user"}[opts.System]
	if runtime.GOOS == "windows" {
		return buildWindowsEnvPlan(opts, add, plan)
	}
	return buildPosixEnvPlan(opts, add, plan)
}

func buildWindowsEnvPlan(opts ApplyOptions, add bool, plan envPlan) (envPlan, error) {
	store := opts.Store
	if store == nil {
		if opts.System {
			store = platform.NewSystemEnvStore()
		} else {
			store = platform.NewEnvStore()
		}
	}
	plan.store = store
	if !opts.NoPath {
		if err := planWindowsPath(store, opts, add, &plan); err != nil {
			return plan, err
		}
	}
	if !opts.NoVariables {
		if err := planWindowsVars(store, opts, add, &plan); err != nil {
			return plan, err
		}
	}
	return plan, nil
}

func planWindowsPath(store platform.EnvStore, opts ApplyOptions, add bool, plan *envPlan) error {
	previous, exists, err := store.Get("PATH")
	if err != nil {
		return err
	}
	plan.details["path_previous"] = previous
	plan.details["path_existed"] = boolString(exists)
	entry := filepath.Join(opts.DataRoot, "current", "bin")
	updated := appendPath(previous, entry)
	changed := updated != previous
	if !add {
		updated, changed = removePath(previous, entry)
	}
	plan.operations = append(plan.operations, fmt.Sprintf("PATH %s %s", map[bool]string{true: "+=", false: "-="}[add], entry))
	if changed {
		plan.actions = append(plan.actions, envAction{
			description: "write PATH",
			apply:       func() error { return store.Set("PATH", updated) },
			undo: func() error {
				if !exists {
					return store.Remove("PATH")
				}
				return store.Set("PATH", previous)
			},
		})
	}
	return nil
}

func planWindowsVars(store platform.EnvStore, opts ApplyOptions, add bool, plan *envPlan) error {
	for _, name := range managedVariables(opts.LAECompat) {
		previous, exists, err := store.Get(name)
		if err != nil {
			return err
		}
		key := strings.ToLower(name)
		plan.details[key+"_previous"] = previous
		plan.details[key+"_existed"] = boolString(exists)
		if !add && !exists {
			continue
		}
		value := filepath.Join(opts.DataRoot, "current")
		plan.operations = append(plan.operations, fmt.Sprintf("%s %s", name, map[bool]string{true: "=", false: "unset"}[add]))
		plan.actions = append(plan.actions, envAction{
			description: "write " + name,
			apply: func() error {
				if add {
					return store.Set(name, value)
				}
				return store.Remove(name)
			},
			undo: func() error {
				if !exists {
					return store.Remove(name)
				}
				return store.Set(name, previous)
			},
		})
	}
	return nil
}

func buildPosixEnvPlan(opts ApplyOptions, add bool, plan envPlan) (envPlan, error) {
	shimDir, err := shimDirectory(opts.System)
	if err != nil {
		return plan, err
	}
	plan.details["shim_dir"] = shimDir
	if !opts.NoPath {
		planPosixShims(shimDir, opts, add, &plan)
	}
	if !opts.NoShellRC && (!opts.NoPath || !opts.NoVariables) {
		if err := planShellRC(opts, add, &plan); err != nil {
			return plan, err
		}
	}
	return plan, nil
}

func planPosixShims(shimDir string, opts ApplyOptions, add bool, plan *envPlan) {
	for _, name := range []string{"ffmpeg", "ffprobe", "ffplay"} {
		shim := filepath.Join(shimDir, name)
		info, lstatErr := os.Lstat(shim)
		exists := !errors.Is(lstatErr, os.ErrNotExist)
		var body []byte
		managed := false
		if lstatErr == nil && !info.IsDir() && info.Mode()&os.ModeSymlink == 0 && info.Size() <= 4096 {
			if f, openErr := os.Open(shim); openErr == nil {
				raw, readErr := io.ReadAll(io.LimitReader(f, 4097))
				_ = f.Close()
				if readErr == nil && len(raw) <= 4096 && validManagedShimBody(string(raw)) {
					body = raw
					managed = true
				}
			}
		}
		plan.details["shim_"+name+"_present"] = boolString(exists)
		plan.details["shim_"+name+"_managed"] = boolString(managed)
		if managed {
			plan.details["shim_"+name+"_body"] = string(body)
		}
		target := filepath.Join(opts.DataRoot, "current", "bin", name)
		if exists && !managed {
			plan.operations = append(plan.operations, "skip shim "+shim+" (non-managed)")
			continue
		}
		if add {
			plan.operations = append(plan.operations, "shim "+shim+" -> "+target)
			plan.actions = append(plan.actions, envAction{
				description: "write shim " + name,
				apply:       func() error { return writeShim(shim, target) },
				undo: func() error {
					if exists {
						return writeFileAtomic(shim, body, 0o755)
					}
					if err := os.Remove(shim); err != nil && !errors.Is(err, os.ErrNotExist) {
						return err
					}
					return nil
				},
			})
		} else if exists {
			plan.operations = append(plan.operations, "remove shim "+shim)
			plan.actions = append(plan.actions, envAction{
				description: "remove shim " + name,
				apply:       func() error { return os.Remove(shim) },
				undo:        func() error { return writeFileAtomic(shim, body, 0o755) },
			})
		}
	}
}

func planShellRC(opts ApplyOptions, add bool, plan *envPlan) error {
	profile, err := shellProfile(opts.System)
	if err != nil {
		return err
	}
	plan.details["shell_rc_path"] = profile
	desired := shellRCBlock(opts)
	hasBlock, body, existed, mode, err := readShellRC(profile)
	if err != nil {
		return err
	}
	plan.details["shell_rc_block_present"] = boolString(hasBlock)
	plan.details["shell_rc_existed"] = boolString(existed)
	plan.details["shell_rc_mode"] = fmt.Sprintf("%04o", mode)
	plan.details["shell_rc_previous"] = body
	if add && desired != "" && currentShellRCBlock(body) != strings.Trim(desired, "\n") {
		plan.operations = append(plan.operations, "shell rc += OneMoreFFmpeg block ("+profile+")")
		plan.actions = append(plan.actions, envAction{
			description: "write shell rc",
			apply:       func() error { return updateShellRC(profile, body, desired, journalDirFor(opts), plan.details) },
			undo:        func() error { return restoreShellRCBackup(plan.details, opts.System) },
		})
	} else if !add && hasBlock {
		remaining := filterUnsetShellRCBlock(currentShellRCBlock(body), opts)
		if remaining == "" {
			plan.operations = append(plan.operations, "shell rc -= OneMoreFFmpeg block ("+profile+")")
		} else {
			plan.operations = append(plan.operations, "shell rc update OneMoreFFmpeg block ("+profile+")")
		}
		plan.actions = append(plan.actions, envAction{
			description: "remove shell rc block",
			apply:       func() error { return updateShellRC(profile, body, remaining, journalDirFor(opts), plan.details) },
			undo:        func() error { return restoreShellRCBackup(plan.details, opts.System) },
		})
	} else if !opts.Apply {
		plan.operations = append(plan.operations, "shell rc (dry-run): "+profile)
	}
	return nil
}

func undoEnvPlan(plan envPlan) error {
	return undoAppliedActions(plan, len(plan.actions))
}

func undoAppliedActions(plan envPlan, count int) error {
	// Keep undoing after a failure and report ALL of them: dropping every error
	// after the first hid a partially restored PATH/shim/profile state.
	var all error
	if count > len(plan.actions) {
		count = len(plan.actions)
	}
	for index := count - 1; index >= 0; index-- {
		undo := plan.actions[index].undo
		if undo == nil {
			continue
		}
		if err := undo(); err != nil {
			all = errors.Join(all, err)
		}
	}
	return all
}

func restoreShellRCBackup(details map[string]string, systemScope bool) error {
	backup := details["shell_rc_backup"]
	if backup == "" {
		return nil
	}
	profile := details["shell_rc_path"]
	if profile != "" && !safeShellProfileForScope(profile, systemScope) {
		return apperrors.New(apperrors.E7001,
			"journal shell profile is not a known profile path").
			WithDetails(map[string]any{"shell_rc_path": profile})
	}
	if profile == "" {
		var err error
		profile, err = shellProfile(systemScope)
		if err != nil {
			return err
		}
	}
	existed := details["shell_rc_existed"] != "0"
	mode := parseShellRCMode(details["shell_rc_mode"])
	return restoreShellRC(backup, profile, existed, mode)
}

// Rollback restores the values captured before an env-set/env-unset record.
func Rollback(ctx context.Context, dataRoot, journalID string) (model.EnvSetData, error) {
	return RollbackWithStore(ctx, dataRoot, journalID, nil)
}

// RollbackWithStore restores an env transaction using an injectable backend.
func RollbackWithStore(ctx context.Context, dataRoot, journalID string, store platform.EnvStore) (model.EnvSetData, error) {
	// v0.6.x: the transaction writes files and shells out; a cancelled context
	// must stop it before the first mutation instead of being ignored.
	if err := ctx.Err(); err != nil {
		return model.EnvSetData{}, err
	}
	if !filepath.IsAbs(dataRoot) {
		return model.EnvSetData{}, apperrors.New(apperrors.E7001, "data root must be absolute")
	}
	journalDir := filepath.Join(dataRoot, "journal")
	record, err := journal.Read(journalDir, journalID)
	if err != nil {
		return model.EnvSetData{}, err
	}
	if record.Action != "env-set" && record.Action != "env-unset" {
		return model.EnvSetData{}, apperrors.New(apperrors.E7001, "journal is not an env transaction").WithDetails(map[string]any{"action": record.Action})
	}
	if record.Status == journal.StatusRolledBack {
		return model.EnvSetData{}, apperrors.New(apperrors.E7001, "journal was already rolled back")
	}
	systemScope := record.Details["scope"] == "system"
	if systemScope {
		// A forged journal must not silently turn an ordinary rollback into a
		// privileged system-scope write. Mirror the set/unset gate: system
		// rollback requires an elevated process.
		if !platform.IsElevated() {
			return model.EnvSetData{}, apperrors.New(apperrors.E6003,
				"system-scope rollback requires elevation; run as Administrator/root").
				WithDetails(map[string]any{"elevated": false})
		}
	}
	if store == nil {
		if systemScope {
			store = platform.NewSystemEnvStore()
		} else {
			store = platform.NewEnvStore()
		}
	}
	operations := []string{}
	if runtime.GOOS == "windows" {
		for _, name := range []string{"PATH", "ONE_MORE_FFMPEG_DIR", "FFMPEG_DIR", "LAE_FFMPEG_DIR"} {
			key := strings.ToLower(name)
			previous, ok := record.Details[key+"_previous"]
			if !ok {
				continue
			}
			if record.Details[key+"_existed"] == "0" {
				if err := store.Remove(name); err != nil {
					return model.EnvSetData{}, err
				}
				operations = append(operations, "unset "+name)
			} else {
				if err := store.Set(name, previous); err != nil {
					return model.EnvSetData{}, err
				}
				operations = append(operations, "restore "+name)
			}
		}
		if err := platform.NotifyEnvChange(); err != nil {
			return model.EnvSetData{}, err
		}
	} else {
		for _, name := range []string{"ffmpeg", "ffprobe", "ffplay"} {
			present, tracked := record.Details["shim_"+name+"_present"]
			if !tracked || (present == "1" && record.Details["shim_"+name+"_managed"] == "0") {
				continue
			}
			shimDir := record.Details["shim_dir"]
			if !safeShimDirForScope(shimDir, systemScope) {
				return model.EnvSetData{}, apperrors.New(apperrors.E7001,
					"journal shim directory is not a managed shim location").
					WithDetails(map[string]any{"shim_dir": shimDir})
			}
			shim := filepath.Join(shimDir, name)
			if present == "1" {
				body := record.Details["shim_"+name+"_body"]
				if !validManagedShimBody(body) {
					return model.EnvSetData{}, apperrors.New(apperrors.E7001,
						"journal shim body is not a managed shim").
						WithDetails(map[string]any{"shim": name})
				}
				if err := writeFileAtomic(shim, []byte(body), 0o755); err != nil {
					return model.EnvSetData{}, err
				}
				operations = append(operations, "restore "+shim)
			} else {
				if err := os.Remove(shim); err != nil && !errors.Is(err, os.ErrNotExist) {
					return model.EnvSetData{}, err
				}
				operations = append(operations, "remove "+shim)
			}
		}
	}
	if backup := record.Details["shell_rc_backup"]; backup != "" {
		// A journal is an ordinary file: never let a forged backup path make us
		// read an arbitrary file and write it into a shell profile. Backups are
		// always created under <data-root>/journal by updateShellRC.
		if !safeBackupPath(backup, dataRoot) {
			return model.EnvSetData{}, apperrors.New(apperrors.E7001,
				"journal shell rc backup is not inside the journal directory").
				WithDetails(map[string]any{"shell_rc_backup": backup})
		}
		profile := record.Details["shell_rc_path"]
		if profile != "" && !safeShellProfileForScope(profile, systemScope) {
			return model.EnvSetData{}, apperrors.New(apperrors.E7001,
				"journal shell profile is not a known profile path").
				WithDetails(map[string]any{"shell_rc_path": profile})
		}
		if profile == "" {
			profile, err = shellProfile(systemScope)
			if err != nil {
				return model.EnvSetData{}, err
			}
		}
		existed := record.Details["shell_rc_existed"] != "0"
		mode := parseShellRCMode(record.Details["shell_rc_mode"])
		if err := restoreShellRC(backup, profile, existed, mode); err != nil {
			return model.EnvSetData{}, err
		}
		operations = append(operations, "restore shell rc")
	}
	record.Status = journal.StatusRolledBack
	if err := journal.Write(journalDir, record); err != nil {
		return model.EnvSetData{}, err
	}
	return model.EnvSetData{Schema: model.EnvSetSchema, Applied: true, Operations: operations, JournalID: journalID, RollbackSupported: false}, nil
}

func managedVariables(lae bool) []string {
	names := []string{"ONE_MORE_FFMPEG_DIR", "FFMPEG_DIR"}
	if lae {
		names = append(names, "LAE_FFMPEG_DIR")
	}
	return names
}

func journalDirFor(opts ApplyOptions) string { return filepath.Join(opts.DataRoot, "journal") }

func shellRCBlock(opts ApplyOptions) string {
	lines := []string{shellRCMarkerStart}
	if !opts.NoPath {
		if opts.System {
			lines = append(lines, `export PATH="/usr/local/bin:$PATH"`)
		} else {
			lines = append(lines, `export PATH="$HOME/.local/bin:$PATH"`)
		}
	}
	if !opts.NoVariables {
		current := shellQuote(filepath.Join(opts.DataRoot, "current"))
		lines = append(lines, `export ONE_MORE_FFMPEG_DIR=`+current)
		lines = append(lines, `export FFMPEG_DIR=`+current)
		if opts.LAECompat {
			lines = append(lines, `export LAE_FFMPEG_DIR=`+current)
		}
	}
	if len(lines) == 1 {
		return ""
	}
	lines = append(lines, shellRCMarkerEnd)
	return "\n" + strings.Join(lines, "\n") + "\n"
}
