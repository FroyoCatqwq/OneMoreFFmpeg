package env

import (
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
)

func buildPosixEnvPlan(opts ApplyOptions, add bool, plan *envPlan) (*envPlan, error) {
	shimDir, err := shimDirectory(opts.System)
	if err != nil {
		return plan, err
	}
	plan.details["shim_dir"] = shimDir
	if !opts.NoPath {
		planPosixShims(shimDir, opts, add, plan)
	}
	if !opts.NoShellRC && (!opts.NoPath || !opts.NoVariables) {
		if err := planShellRCs(opts, add, plan); err != nil {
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
			// #nosec G304 -- inspects existing POSIX shim file to verify managed marker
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
				apply:       func() error { return writeShim(shim, target, opts.System) },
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
		// Unprivileged `--system` dry-run preview must still succeed when an
		// existing system shell RC directory (e.g. root-only /etc/fish/conf.d)
		// denies stat/read to non-root callers.
		hasBlock, body, existed, mode, err := readShellRC(target.path, opts.System && !opts.Apply)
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
				apply: func() error {
					return updateShellRCWithPrefix(p, b, d, journalDirFor(opts), plan.details, pr, opts.System)
				},
				undo: func() error { return restoreShellRCBackupWithPrefix(plan.details, opts.System, pr) },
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
				apply: func() error {
					return updateShellRCWithPrefix(p, b, r, journalDirFor(opts), plan.details, pr, opts.System)
				},
				undo: func() error { return restoreShellRCBackupWithPrefix(plan.details, opts.System, pr) },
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
	}
	if len(lines) == 1 {
		return ""
	}
	lines = append(lines, shellRCMarkerEnd)
	return "\n" + strings.Join(lines, "\n") + "\n"
}
