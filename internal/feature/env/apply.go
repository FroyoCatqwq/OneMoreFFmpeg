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
		planWindowsSelfShim(opts, add, &plan)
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

	ffmpegBin := filepath.Join(opts.DataRoot, "current", "bin")
	entries := []string{ffmpegBin}
	if _, selfDir := normalizedSelfExecutable(opts.SelfExecutable); selfDir != "" && !pathEntryEqual(selfDir, ffmpegBin) {
		entries = append(entries, selfDir)
	}

	updated := previous
	changed := false
	for _, entry := range entries {
		if add {
			next := appendPath(updated, entry)
			if next != updated {
				changed = true
			}
			updated = next
			plan.operations = append(plan.operations, "PATH += "+entry)
		} else {
			next, removed := removePath(updated, entry)
			if removed {
				changed = true
			}
			updated = next
			plan.operations = append(plan.operations, "PATH -= "+entry)
		}
	}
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

// planWindowsSelfShim creates or removes a managed `one-more-ffmpeg.cmd` beside
// a version-suffixed executable (e.g. `one-more-ffmpeg-v1.2.3-windows-amd64.exe`)
// so cmd, Windows PowerShell 5 and PowerShell 7 can invoke `one-more-ffmpeg`
// directly once its directory is on PATH.
func planWindowsSelfShim(opts ApplyOptions, add bool, plan *envPlan) {
	selfExe, selfDir := normalizedSelfExecutable(opts.SelfExecutable)
	if selfExe == "" || selfDir == "" {
		return
	}
	if strings.EqualFold(filepath.Base(selfExe), "one-more-ffmpeg.exe") {
		return
	}
	if _, err := os.Stat(filepath.Join(selfDir, "one-more-ffmpeg.exe")); err == nil {
		return
	}
	desiredBody, ok := formatWindowsShimBody(selfExe)
	if !ok {
		return
	}
	shimPath := filepath.Join(selfDir, "one-more-ffmpeg.cmd")
	info, lstatErr := os.Lstat(shimPath)
	exists := !errors.Is(lstatErr, os.ErrNotExist)
	var body []byte
	managed := false
	if lstatErr == nil && !info.IsDir() && info.Mode()&os.ModeSymlink == 0 && info.Size() <= 4096 {
		if f, openErr := os.Open(shimPath); openErr == nil {
			raw, readErr := io.ReadAll(io.LimitReader(f, 4097))
			_ = f.Close()
			if readErr == nil && len(raw) <= 4096 && validManagedWindowsShimBody(string(raw)) {
				body = raw
				managed = true
			}
		}
	}
	plan.details["win_self_shim_path"] = shimPath
	plan.details["win_self_shim_present"] = boolString(exists)
	plan.details["win_self_shim_managed"] = boolString(managed)
	if managed {
		plan.details["win_self_shim_body"] = string(body)
	}
	if exists && !managed {
		plan.operations = append(plan.operations, "skip shim "+shimPath+" (non-managed)")
		return
	}
	if add {
		plan.operations = append(plan.operations, "shim "+shimPath+" -> "+selfExe)
		plan.actions = append(plan.actions, envAction{
			description: "write windows self shim",
			apply:       func() error { return writeFileAtomic(shimPath, []byte(desiredBody), 0o755) },
			undo: func() error {
				if exists {
					return writeFileAtomic(shimPath, body, 0o755)
				}
				if err := os.Remove(shimPath); err != nil && !errors.Is(err, os.ErrNotExist) {
					return err
				}
				return nil
			},
		})
	} else if exists {
		plan.operations = append(plan.operations, "remove shim "+shimPath)
		plan.actions = append(plan.actions, envAction{
			description: "remove windows self shim",
			apply:       func() error { return os.Remove(shimPath) },
			undo:        func() error { return writeFileAtomic(shimPath, body, 0o755) },
		})
	}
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
		if err := planShellRCs(opts, add, &plan); err != nil {
			return plan, err
		}
	}
	return plan, nil
}

type posixShimSpec struct {
	name   string
	target string
}

func posixShimSpecs(shimDir string, opts ApplyOptions) []posixShimSpec {
	specs := []posixShimSpec{
		{name: "ffmpeg", target: filepath.Join(opts.DataRoot, "current", "bin", "ffmpeg")},
		{name: "ffprobe", target: filepath.Join(opts.DataRoot, "current", "bin", "ffprobe")},
		{name: "ffplay", target: filepath.Join(opts.DataRoot, "current", "bin", "ffplay")},
	}
	if selfExe, _ := normalizedSelfExecutable(opts.SelfExecutable); selfExe != "" {
		selfShim := filepath.Join(shimDir, "one-more-ffmpeg")
		// Avoid creating a shim that execs itself in an infinite loop.
		if !pathEntryEqual(selfExe, selfShim) {
			specs = append(specs, posixShimSpec{name: "one-more-ffmpeg", target: selfExe})
		}
	}
	return specs
}

func planPosixShims(shimDir string, opts ApplyOptions, add bool, plan *envPlan) {
	specs := posixShimSpecs(shimDir, opts)
	// On unset, also remove a previously created managed `one-more-ffmpeg` shim
	// even if SelfExecutable was omitted.
	if !add {
		hasSelf := false
		for _, spec := range specs {
			if spec.name == "one-more-ffmpeg" {
				hasSelf = true
				break
			}
		}
		if !hasSelf {
			specs = append(specs, posixShimSpec{name: "one-more-ffmpeg"})
		}
	}
	for _, spec := range specs {
		name := spec.name
		target := spec.target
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
		if !add && name == "one-more-ffmpeg" && !exists {
			continue
		}
		plan.details["shim_"+name+"_present"] = boolString(exists)
		plan.details["shim_"+name+"_managed"] = boolString(managed)
		if managed {
			plan.details["shim_"+name+"_body"] = string(body)
		}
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

func planShellRCs(opts ApplyOptions, add bool, plan *envPlan) error {
	targets, err := shellProfiles(opts.System)
	if err != nil {
		return err
	}
	extraKeys := make([]string, 0, len(targets))
	for _, target := range targets {
		prefix := shellRCDetailPrefix(target.key)
		if target.key != "" {
			extraKeys = append(extraKeys, target.key)
		}
		plan.details[prefix+"path"] = target.path
		desired := shellRCBlockForSyntax(opts, target.syntax)
		hasBlock, body, existed, mode, err := readShellRC(target.path)
		if err != nil {
			return err
		}
		plan.details[prefix+"block_present"] = boolString(hasBlock)
		plan.details[prefix+"existed"] = boolString(existed)
		plan.details[prefix+"mode"] = fmt.Sprintf("%04o", mode)
		plan.details[prefix+"previous"] = body
		if add && desired != "" && currentShellRCBlock(body) != strings.Trim(desired, "\n") {
			plan.operations = append(plan.operations, "shell rc += OneMoreFFmpeg block ("+target.path+")")
			p, b, d, pr := target.path, body, desired, prefix
			plan.actions = append(plan.actions, envAction{
				description: "write shell rc " + p,
				apply:       func() error { return updateShellRCWithPrefix(p, b, d, journalDirFor(opts), plan.details, pr) },
				undo:        func() error { return restoreShellRCBackupWithPrefix(plan.details, opts.System, pr) },
			})
		} else if !add && hasBlock {
			remaining := filterUnsetShellRCBlock(currentShellRCBlock(body), opts, target.syntax)
			if remaining == "" {
				plan.operations = append(plan.operations, "shell rc -= OneMoreFFmpeg block ("+target.path+")")
			} else {
				plan.operations = append(plan.operations, "shell rc update OneMoreFFmpeg block ("+target.path+")")
			}
			p, b, r, pr := target.path, body, remaining, prefix
			plan.actions = append(plan.actions, envAction{
				description: "remove shell rc block " + p,
				apply:       func() error { return updateShellRCWithPrefix(p, b, r, journalDirFor(opts), plan.details, pr) },
				undo:        func() error { return restoreShellRCBackupWithPrefix(plan.details, opts.System, pr) },
			})
		} else if !opts.Apply && target.key == "" {
			plan.operations = append(plan.operations, "shell rc (dry-run): "+target.path)
		}
	}
	if len(extraKeys) > 0 {
		plan.details["shell_rc_extra_keys"] = strings.Join(extraKeys, ",")
	}
	return nil
}

func shellRCDetailPrefix(key string) string {
	if key == "" {
		return "shell_rc_"
	}
	return "shell_rc_" + key + "_"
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

func restoreShellRCBackupWithPrefix(details map[string]string, systemScope bool, prefix string) error {
	backup := details[prefix+"backup"]
	if backup == "" {
		return nil
	}
	profile := details[prefix+"path"]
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
	existed := details[prefix+"existed"] != "0"
	mode := parseShellRCMode(details[prefix+"mode"])
	return restoreShellRC(backup, profile, existed, mode)
}

// Rollback restores the values captured before an env-set/env-unset record.
func Rollback(ctx context.Context, dataRoot, journalID string) (model.EnvSetData, error) {
	return RollbackWithStore(ctx, dataRoot, journalID, nil)
}

// RollbackWithStore restores an env transaction using an injectable backend.
func RollbackWithStore(ctx context.Context, dataRoot, journalID string, store platform.EnvStore) (model.EnvSetData, error) {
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
		if err := rollbackWindowsSelfShim(record.Details, &operations); err != nil {
			return model.EnvSetData{}, err
		}
		if err := platform.NotifyEnvChange(); err != nil {
			return model.EnvSetData{}, err
		}
	} else {
		for _, name := range []string{"ffmpeg", "ffprobe", "ffplay", "one-more-ffmpeg"} {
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

	prefixes := []string{"shell_rc_"}
	if extra := strings.TrimSpace(record.Details["shell_rc_extra_keys"]); extra != "" {
		for key := range strings.SplitSeq(extra, ",") {
			if key = strings.TrimSpace(key); key != "" {
				prefixes = append(prefixes, shellRCDetailPrefix(key))
			}
		}
	}
	for _, prefix := range prefixes {
		backup := record.Details[prefix+"backup"]
		if backup == "" {
			continue
		}
		if !safeBackupPath(backup, dataRoot) {
			return model.EnvSetData{}, apperrors.New(apperrors.E7001,
				"journal shell rc backup is not inside the journal directory").
				WithDetails(map[string]any{"shell_rc_backup": backup})
		}
		profile := record.Details[prefix+"path"]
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
		existed := record.Details[prefix+"existed"] != "0"
		mode := parseShellRCMode(record.Details[prefix+"mode"])
		if err := restoreShellRC(backup, profile, existed, mode); err != nil {
			return model.EnvSetData{}, err
		}
		operations = append(operations, "restore shell rc ("+profile+")")
	}

	record.Status = journal.StatusRolledBack
	if err := journal.Write(journalDir, record); err != nil {
		return model.EnvSetData{}, err
	}
	return model.EnvSetData{Schema: model.EnvSetSchema, Applied: true, Operations: operations, JournalID: journalID, RollbackSupported: false}, nil
}

func rollbackWindowsSelfShim(details map[string]string, operations *[]string) error {
	present, tracked := details["win_self_shim_present"]
	if !tracked || (present == "1" && details["win_self_shim_managed"] == "0") {
		return nil
	}
	shimPath := strings.TrimSpace(details["win_self_shim_path"])
	if !safeWindowsSelfShimPath(shimPath) {
		return apperrors.New(apperrors.E7001, "journal windows shim path is invalid").
			WithDetails(map[string]any{"win_self_shim_path": shimPath})
	}
	if present == "1" {
		body := details["win_self_shim_body"]
		if !validManagedWindowsShimBody(body) {
			return apperrors.New(apperrors.E7001, "journal windows shim body is not a managed shim")
		}
		if err := writeFileAtomic(shimPath, []byte(body), 0o755); err != nil {
			return err
		}
		*operations = append(*operations, "restore "+shimPath)
		return nil
	}
	if err := os.Remove(shimPath); err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	*operations = append(*operations, "remove "+shimPath)
	return nil
}

func managedVariables(lae bool) []string {
	names := []string{"ONE_MORE_FFMPEG_DIR", "FFMPEG_DIR"}
	if lae {
		names = append(names, "LAE_FFMPEG_DIR")
	}
	return names
}

func journalDirFor(opts ApplyOptions) string { return filepath.Join(opts.DataRoot, "journal") }

func managedPosixPathDirs(opts ApplyOptions) []string {
	var dirs []string
	addUnique := func(dir string) {
		if strings.TrimSpace(dir) == "" {
			return
		}
		for _, existing := range dirs {
			if pathEntryEqual(existing, dir) {
				return
			}
		}
		dirs = append(dirs, dir)
	}
	if shimDir, err := shimDirectory(opts.System); err == nil {
		addUnique(shimDir)
	}
	addUnique(filepath.Join(opts.DataRoot, "current", "bin"))
	if _, selfDir := normalizedSelfExecutable(opts.SelfExecutable); selfDir != "" {
		addUnique(selfDir)
	}
	return dirs
}

func shellRCBlockForSyntax(opts ApplyOptions, syntax string) string {
	if syntax == "fish" {
		return fishRCBlock(opts)
	}
	return posixRCBlock(opts)
}

func posixRCBlock(opts ApplyOptions) string {
	lines := []string{shellRCMarkerStart}
	if !opts.NoPath {
		for _, dir := range managedPosixPathDirs(opts) {
			quoted := shellQuote(dir)
			lines = append(lines, fmt.Sprintf(`case ":$PATH:" in *:%s:*) ;; *) export PATH=%s:"$PATH" ;; esac`, quoted, quoted))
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

func fishRCBlock(opts ApplyOptions) string {
	lines := []string{shellRCMarkerStart}
	if !opts.NoPath {
		for _, dir := range managedPosixPathDirs(opts) {
			quoted := fishQuote(dir)
			lines = append(lines, fmt.Sprintf(`contains -- %s $PATH; or set -gx PATH %s $PATH`, quoted, quoted))
		}
	}
	if !opts.NoVariables {
		current := fishQuote(filepath.Join(opts.DataRoot, "current"))
		lines = append(lines, `set -gx ONE_MORE_FFMPEG_DIR `+current)
		lines = append(lines, `set -gx FFMPEG_DIR `+current)
		if opts.LAECompat {
			lines = append(lines, `set -gx LAE_FFMPEG_DIR `+current)
		}
	}
	if len(lines) == 1 {
		return ""
	}
	lines = append(lines, shellRCMarkerEnd)
	return "\n" + strings.Join(lines, "\n") + "\n"
}
