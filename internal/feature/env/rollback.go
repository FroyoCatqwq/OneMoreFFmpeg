package env

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"strings"

	apperrors "github.com/FroyoCatqwq/OneMoreFFmpeg/internal/core/errors"
	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/core/model"
	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/feature/journal"
	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/infra/platform"
)

func undoEnvPlan(plan *envPlan) error {
	return undoAppliedActions(plan, len(plan.actions))
}

func undoAppliedActions(plan *envPlan, count int) error {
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
	return restoreShellRC(backup, profile, existed, mode, systemScope)
}

// RollbackOptions configures an env rollback transaction.
type RollbackOptions struct {
	DataRoot       string
	JournalID      string
	SelfExecutable string
	Store          platform.EnvStore
}

// Rollback restores the values captured before an env-set/env-unset record.
func Rollback(ctx context.Context, dataRoot, journalID string) (model.EnvSetData, error) {
	return RollbackWithOptions(ctx, RollbackOptions{DataRoot: dataRoot, JournalID: journalID})
}

// RollbackWithStore restores an env transaction using an injectable backend.
func RollbackWithStore(ctx context.Context, dataRoot, journalID string, store platform.EnvStore) (model.EnvSetData, error) {
	return RollbackWithOptions(ctx, RollbackOptions{DataRoot: dataRoot, JournalID: journalID, Store: store})
}

// RollbackWithOptions restores an env transaction with optional SelfExecutable
// path pinning and an injectable EnvStore.
func RollbackWithOptions(ctx context.Context, opts RollbackOptions) (model.EnvSetData, error) {
	dataRoot, journalID, store := opts.DataRoot, opts.JournalID, opts.Store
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
	_, expectedSelfDir := normalizedSelfExecutable(opts.SelfExecutable)
	operations := []string{}
	if runtime.GOOS == "windows" {
		for _, name := range []string{"PATH", "ONE_MORE_FFMPEG_DIR", "FFMPEG_DIR"} {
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
		if err := rollbackWindowsSelfShim(record.Details, expectedSelfDir, &operations); err != nil {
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
		if err := restoreShellRC(backup, profile, existed, mode, systemScope); err != nil {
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

func rollbackWindowsSelfShim(details map[string]string, expectedSelfDir string, operations *[]string) error {
	if err := rollbackWindowsSelfAlias(details, expectedSelfDir, operations); err != nil {
		return err
	}
	present, tracked := details["win_self_shim_present"]
	if !tracked || (present == "1" && details["win_self_shim_managed"] == "0") {
		return nil
	}
	shimPath := strings.TrimSpace(details["win_self_shim_path"])
	if !safeWindowsSelfShimPath(shimPath, expectedSelfDir) {
		return apperrors.New(apperrors.E7001, "journal windows shim path is invalid").
			WithDetails(map[string]any{"win_self_shim_path": shimPath})
	}
	if present == "1" {
		body := details["win_self_shim_body"]
		if !validManagedWindowsShimBody(body) {
			return apperrors.New(apperrors.E7001, "journal windows shim body is not a managed shim")
		}
		if _, statErr := os.Lstat(shimPath); statErr == nil {
			if _, managed := readManagedWindowsCmdShim(shimPath); !managed {
				return apperrors.New(apperrors.E6007, "refusing to overwrite non-managed windows shim").
					WithDetails(map[string]any{"win_self_shim_path": shimPath})
			}
		} else if !errors.Is(statErr, os.ErrNotExist) {
			return statErr
		}
		if err := writeFileAtomic(shimPath, []byte(body), 0o755); err != nil {
			return err
		}
		*operations = append(*operations, "restore "+shimPath)
		return nil
	}
	if err := removeManagedWindowsCmdShim(shimPath); err != nil {
		return err
	}
	*operations = append(*operations, "remove "+shimPath)
	return nil
}

func rollbackWindowsSelfAlias(details map[string]string, expectedSelfDir string, operations *[]string) error {
	present, tracked := details["win_self_alias_present"]
	if !tracked || (present == "1" && details["win_self_alias_managed"] == "0") {
		return nil
	}
	aliasPath := strings.TrimSpace(details["win_self_alias_path"])
	if !safeWindowsSelfAliasPath(aliasPath, expectedSelfDir) {
		return apperrors.New(apperrors.E7001, "journal windows alias path is invalid").
			WithDetails(map[string]any{"win_self_alias_path": aliasPath})
	}
	if present == "1" {
		target := strings.TrimSpace(details["win_self_alias_target"])
		if !safeWindowsSelfAliasTarget(aliasPath, target) {
			return apperrors.New(apperrors.E7001, "journal windows alias target is invalid").
				WithDetails(map[string]any{"win_self_alias_target": target})
		}
		if err := linkWindowsExeAliasFn(target, aliasPath); err != nil {
			return err
		}
		*operations = append(*operations, "restore "+aliasPath)
		return nil
	}
	if err := removeManagedWindowsAlias(aliasPath, filepath.Dir(aliasPath), ""); err != nil {
		return err
	}
	*operations = append(*operations, "remove "+aliasPath)
	return nil
}
