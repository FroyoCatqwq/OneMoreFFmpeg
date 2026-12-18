package env

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	apperrors "github.com/FroyoCatqwq/OneMoreFFmpeg/internal/core/errors"
	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/core/model"
	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/infra/platform"
)

// linkWindowsExeAliasFn is overridden in unit tests to simulate non-NTFS
// volumes (FAT32/exFAT) where hardlinks return errors.ErrUnsupported.
var linkWindowsExeAliasFn = linkWindowsExeAlias

func buildWindowsEnvPlan(opts ApplyOptions, add bool, plan *envPlan) (*envPlan, error) {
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
		if err := planWindowsPath(store, opts, add, plan); err != nil {
			return plan, err
		}
		planWindowsSelfShim(opts, add, plan)
	}
	if !opts.NoVariables {
		if err := planWindowsVars(store, opts, add, plan); err != nil {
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

// planWindowsSelfShim creates or removes a managed `one-more-ffmpeg.exe` NTFS
// hardlink alias beside a version-suffixed executable (e.g.
// `one-more-ffmpeg-v1.3.3-windows-amd64.exe`) so cmd, Windows PowerShell 5,
// PowerShell 7, and Git Bash invoke the native binary directly without cmd.exe
// metacharacter mangling (such as `|` inside quoted args). Legacy managed
// `one-more-ffmpeg.cmd` shims are cleaned up automatically once the native
// alias is created; on non-NTFS filesystems where hardlinks are unsupported,
// it falls back gracefully to the managed `.cmd` shim and emits a warning.
func planWindowsSelfShim(opts ApplyOptions, add bool, plan *envPlan) {
	selfExe, selfDir := normalizedSelfExecutable(opts.SelfExecutable)
	if selfExe == "" || selfDir == "" {
		return
	}
	if strings.EqualFold(filepath.Base(selfExe), "one-more-ffmpeg.exe") {
		return
	}

	aliasPath := filepath.Join(selfDir, "one-more-ffmpeg.exe")
	_, aliasLstatErr := os.Lstat(aliasPath)
	aliasExists := !errors.Is(aliasLstatErr, os.ErrNotExist)
	aliasTarget, aliasManaged := findManagedWindowsAliasTarget(aliasPath, selfDir, selfExe)

	shimPath := filepath.Join(selfDir, "one-more-ffmpeg.cmd")
	_, shimLstatErr := os.Lstat(shimPath)
	shimExists := !errors.Is(shimLstatErr, os.ErrNotExist)
	shimBody, shimManaged := readManagedWindowsCmdShim(shimPath)

	plan.details["win_self_alias_path"] = aliasPath
	plan.details["win_self_alias_present"] = boolString(aliasExists)
	plan.details["win_self_alias_managed"] = boolString(aliasManaged)
	if aliasManaged && aliasTarget != "" {
		plan.details["win_self_alias_target"] = aliasTarget
	}

	plan.details["win_self_shim_path"] = shimPath
	plan.details["win_self_shim_present"] = boolString(shimExists)
	plan.details["win_self_shim_managed"] = boolString(shimManaged)
	if shimManaged {
		plan.details["win_self_shim_body"] = string(shimBody)
	}

	if add {
		if aliasExists && !aliasManaged {
			// User placed a standalone `one-more-ffmpeg.exe` in selfDir; do not overwrite it.
			plan.operations = append(plan.operations, "skip alias "+aliasPath+" (non-managed)")
			if shimExists && shimManaged {
				plan.operations = append(plan.operations, "remove legacy shim "+shimPath)
				plan.actions = append(plan.actions, envAction{
					description: "remove legacy windows self shim",
					apply:       func() error { return removeManagedWindowsCmdShim(shimPath) },
					undo:        func() error { return writeFileAtomic(shimPath, shimBody, 0o755) },
				})
			}
			return
		}

		desiredCmdBody, cmdValid := formatWindowsShimBody(selfExe)
		aliasOpIdx := len(plan.operations)
		plan.operations = append(plan.operations, "alias "+aliasPath+" -> "+selfExe)
		if shimExists && shimManaged {
			plan.operations = append(plan.operations, "remove legacy shim "+shimPath)
		}

		usedHardlink := false
		wroteFallbackCmd := false
		removedLegacyCmd := false
		plan.actions = append(plan.actions, envAction{
			description: "write windows self alias",
			apply: func() error {
				linkErr := linkWindowsExeAliasFn(selfExe, aliasPath)
				if linkErr == nil {
					usedHardlink = true
					if shimExists && shimManaged {
						if rmErr := removeManagedWindowsCmdShim(shimPath); rmErr != nil {
							return rmErr
						}
						removedLegacyCmd = true
					}
					return nil
				}
				// If a standalone user-owned `one-more-ffmpeg.exe` raced into place
				// between plan and apply, preserve it without falling back to `.cmd`.
				if typed, ok := apperrors.As(linkErr); ok && typed.Code == apperrors.E6007 {
					plan.operations[aliasOpIdx] = "skip alias " + aliasPath + " (non-managed)"
					return nil
				}
				// Fallback to managed .cmd shim on non-NTFS volumes (FAT32/exFAT).
				if !cmdValid {
					return nil
				}
				if _, curManaged := readManagedWindowsCmdShim(shimPath); !curManaged {
					if _, statErr := os.Lstat(shimPath); !errors.Is(statErr, os.ErrNotExist) {
						return nil
					}
				}
				if err := writeFileAtomic(shimPath, []byte(desiredCmdBody), 0o755); err != nil {
					return err
				}
				wroteFallbackCmd = true
				plan.operations[aliasOpIdx] = "shim " + shimPath + " -> " + selfExe + " (non-NTFS .cmd fallback)"
				plan.warnings = append(plan.warnings, model.Warning{
					Code:    string(apperrors.W1005),
					Message: "hardlink alias unsupported on this volume; fell back to one-more-ffmpeg.cmd (in PowerShell, use comma-separated lists like [-bufsize,-crf] instead of |)",
				})
				return nil
			},
			undo: func() error {
				var all error
				if usedHardlink {
					if aliasExists && aliasManaged && aliasTarget != "" {
						all = errors.Join(all, linkWindowsExeAliasFn(aliasTarget, aliasPath))
					} else if err := removeManagedWindowsAlias(aliasPath, selfDir, selfExe); err != nil {
						all = errors.Join(all, err)
					}
					if removedLegacyCmd {
						all = errors.Join(all, writeFileAtomic(shimPath, shimBody, 0o755))
					}
				}
				if wroteFallbackCmd {
					if shimExists && shimManaged {
						all = errors.Join(all, writeFileAtomic(shimPath, shimBody, 0o755))
					} else if err := removeManagedWindowsCmdShim(shimPath); err != nil {
						all = errors.Join(all, err)
					}
				}
				return all
			},
		})
		return
	}

	// Unset: remove managed alias and/or legacy managed .cmd shim.
	if aliasExists {
		if !aliasManaged {
			plan.operations = append(plan.operations, "skip alias "+aliasPath+" (non-managed)")
		} else {
			plan.operations = append(plan.operations, "remove alias "+aliasPath)
			plan.actions = append(plan.actions, envAction{
				description: "remove windows self alias",
				apply:       func() error { return removeManagedWindowsAlias(aliasPath, selfDir, selfExe) },
				undo: func() error {
					if aliasTarget == "" {
						return nil
					}
					return linkWindowsExeAliasFn(aliasTarget, aliasPath)
				},
			})
		}
	}
	if shimExists {
		if !shimManaged {
			plan.operations = append(plan.operations, "skip shim "+shimPath+" (non-managed)")
		} else {
			plan.operations = append(plan.operations, "remove shim "+shimPath)
			plan.actions = append(plan.actions, envAction{
				description: "remove windows self shim",
				apply:       func() error { return removeManagedWindowsCmdShim(shimPath) },
				undo:        func() error { return writeFileAtomic(shimPath, shimBody, 0o755) },
			})
		}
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
