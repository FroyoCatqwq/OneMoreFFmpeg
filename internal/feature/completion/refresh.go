package completion

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
)

// RefreshOptions configures refreshing existing OneMoreFFmpeg shell completions.
type RefreshOptions struct {
	Shell          string
	Path           string
	HomeDir        string
	SelfExecutable string
	GOOS           string
	DryRun         bool
	Detect         DetectOptions
}

// RefreshOutcome summarizes which installed shell completions were refreshed.
type RefreshOutcome struct {
	Refreshed        []InstallResult
	ActiveShell      string
	ActiveReloadHint string
	Warnings         []string
}

// IsInstalled reports whether the given shell's completion config already
// contains a managed OneMoreFFmpeg completion block (or dedicated fish script).
func IsInstalled(shell, homeDir, customPath, goos string) (bool, string) {
	canonical, err := NormalizeShell(shell)
	if err != nil {
		return false, ""
	}
	targetPath, err := TargetPath(canonical, homeDir, customPath, goos)
	if err != nil {
		return false, ""
	}
	// #nosec G304 -- reads managed completion script to check version marker before refresh
	raw, err := os.ReadFile(targetPath)
	if err != nil {
		return false, targetPath
	}
	content := string(raw)
	if strings.Contains(content, blockMarkerStart) && strings.Contains(content, blockMarkerEnd) {
		return true, targetPath
	}
	if canonical == "fish" && strings.EqualFold(filepath.Base(targetPath), "one-more-ffmpeg.fish") && strings.Contains(content, "one-more-ffmpeg") {
		return true, targetPath
	}
	return false, targetPath
}

// RefreshInstalled scans all supported shells (or the explicit Shell/Path) and
// rewrites every already-installed OneMoreFFmpeg completion hook using the
// current executable and latest startup block template. Shells without an
// existing hook are left untouched.
func RefreshInstalled(opts RefreshOptions) (RefreshOutcome, error) {
	goos := opts.GOOS
	if goos == "" {
		goos = runtime.GOOS
	}

	var outcome RefreshOutcome

	// Explicit shell or path: refresh that target directly.
	if strings.TrimSpace(opts.Shell) != "" || strings.TrimSpace(opts.Path) != "" {
		res, err := Install(InstallOptions{
			Shell:          opts.Shell,
			Path:           opts.Path,
			HomeDir:        opts.HomeDir,
			SelfExecutable: opts.SelfExecutable,
			GOOS:           goos,
			DryRun:         opts.DryRun,
			Detect:         opts.Detect,
		})
		if err != nil {
			return outcome, err
		}
		outcome.Refreshed = append(outcome.Refreshed, res)
		outcome.ActiveShell = res.Shell
		outcome.ActiveReloadHint = res.ReloadHint
		return outcome, nil
	}

	detOpts := opts.Detect
	if detOpts.GOOS == "" {
		detOpts.GOOS = goos
	}
	if det, err := DetectShell(detOpts); err == nil {
		outcome.ActiveShell = det.Shell
	}

	for _, shell := range supportedShells {
		if shell == "powershell" && goos != "windows" {
			continue
		}
		installed, targetPath := IsInstalled(shell, opts.HomeDir, "", goos)
		if !installed {
			continue
		}
		res, err := Install(InstallOptions{
			Shell:          shell,
			Path:           targetPath,
			HomeDir:        opts.HomeDir,
			SelfExecutable: opts.SelfExecutable,
			GOOS:           goos,
			DryRun:         opts.DryRun,
		})
		if err != nil {
			outcome.Warnings = append(outcome.Warnings, shell+": "+err.Error())
			continue
		}
		outcome.Refreshed = append(outcome.Refreshed, res)
		if shell == outcome.ActiveShell {
			outcome.ActiveReloadHint = res.ReloadHint
		}
	}

	if outcome.ActiveReloadHint == "" && len(outcome.Refreshed) == 1 {
		outcome.ActiveReloadHint = outcome.Refreshed[0].ReloadHint
	}
	return outcome, nil
}
