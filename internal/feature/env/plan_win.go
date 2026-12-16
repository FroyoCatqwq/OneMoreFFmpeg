package env

import (
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/infra/platform"
)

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
