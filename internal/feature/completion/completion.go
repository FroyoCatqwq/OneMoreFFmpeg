package completion

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"

	apperrors "github.com/FroyoCatqwq/OneMoreFFmpeg/internal/core/errors"
	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/infra/fsatomic"
)

const (
	blockMarkerStart = "# >>> OneMoreFFmpeg completion >>>"
	blockMarkerEnd   = "# <<< OneMoreFFmpeg completion <<<"
)

var supportedShells = []string{"bash", "zsh", "fish", "pwsh", "powershell"}

// SupportedShells returns the canonical shell identifiers supported by completion.
func SupportedShells() []string {
	return slices.Clone(supportedShells)
}

// NormalizeShell validates and maps a shell name or alias to one of the 5
// supported shells (bash, zsh, fish, pwsh, powershell). Other shells such as
// cmd, nu, elvish, xonsh, or sh are strictly rejected.
func NormalizeShell(raw string) (string, error) {
	key := strings.ToLower(strings.TrimSpace(raw))
	key = strings.TrimPrefix(key, "-")
	key = strings.TrimSuffix(key, ".exe")
	switch key {
	case "":
		return "", apperrors.New(apperrors.E7001,
			"shell is required; supported shells: bash, zsh, fish, pwsh, powershell (cmd and sh are not supported)")
	case "bash":
		return "bash", nil
	case "zsh":
		return "zsh", nil
	case "fish":
		return "fish", nil
	case "pwsh", "pwsh7", "powershell7", "powershell-7", "pwsh-7":
		return "pwsh", nil
	case "powershell", "powershell5", "powershell-5", "winps", "windows-powershell":
		return "powershell", nil
	case "cmd":
		return "", apperrors.New(apperrors.E7005,
			"unsupported shell \"cmd\": cmd is not supported (no native completion or rc profile mechanism); supported shells: bash, zsh, fish, pwsh, powershell").
			WithDetails(map[string]any{"shell": raw, "supported": supportedShells})
	case "sh", "dash", "ash":
		return "", apperrors.New(apperrors.E7005,
			fmt.Sprintf("unsupported shell %q: POSIX sh is not supported (no programmable completion API or reliable interactive rc loading); supported shells: bash, zsh, fish, pwsh, powershell", key)).
			WithDetails(map[string]any{"shell": raw, "supported": supportedShells})
	default:
		return "", apperrors.New(apperrors.E7005,
			fmt.Sprintf("unsupported shell %q; supported shells: bash, zsh, fish, pwsh, powershell (cmd and sh are not supported)", raw)).
			WithDetails(map[string]any{"shell": raw, "supported": supportedShells})
	}
}

// TargetPath returns the default user rc/profile/completion file path for shell.
func TargetPath(shell, homeDir, customPath, goos string) (string, error) {
	canonical, err := NormalizeShell(shell)
	if err != nil {
		return "", err
	}
	if trimmed := strings.TrimSpace(customPath); trimmed != "" {
		return filepath.Clean(trimmed), nil
	}
	if goos == "" {
		goos = runtime.GOOS
	}
	if strings.TrimSpace(homeDir) == "" {
		var homeErr error
		homeDir, homeErr = os.UserHomeDir()
		if homeErr != nil {
			return "", apperrors.New(apperrors.E9003, "home directory cannot be determined").WithCause(homeErr.Error())
		}
	}
	switch canonical {
	case "bash":
		return filepath.Join(homeDir, ".bashrc"), nil
	case "zsh":
		return filepath.Join(homeDir, ".zshrc"), nil
	case "fish":
		return filepath.Join(homeDir, ".config", "fish", "completions", "one-more-ffmpeg.fish"), nil
	case "pwsh":
		if goos == "windows" {
			return filepath.Join(homeDir, "Documents", "PowerShell", "Microsoft.PowerShell_profile.ps1"), nil
		}
		return filepath.Join(homeDir, ".config", "powershell", "Microsoft.PowerShell_profile.ps1"), nil
	case "powershell":
		if goos != "windows" {
			return "", apperrors.New(apperrors.E7005,
				"Windows PowerShell 5 (powershell) is only supported on Windows; use --shell pwsh for PowerShell 7").
				WithDetails(map[string]any{"shell": canonical, "os": goos})
		}
		return filepath.Join(homeDir, "Documents", "WindowsPowerShell", "Microsoft.PowerShell_profile.ps1"), nil
	default:
		return "", apperrors.New(apperrors.E7005, "unsupported shell")
	}
}

type InstallOptions struct {
	Shell          string
	Path           string
	HomeDir        string
	SelfExecutable string
	GOOS           string
	DryRun         bool
	Detect         DetectOptions
}

type InstallResult struct {
	Shell        string
	DetectSource string
	TargetPath   string
	Applied      bool
	DryRun       bool
	Removed      bool
	Changed      bool
	ReloadHint   string
}

// Install detects the active shell (unless Shell is explicitly specified) and
// installs an idempotent dynamic completion hook into the user's shell config.
func Install(opts InstallOptions) (InstallResult, error) {
	return applyCompletionConfig(opts, true)
}

// Uninstall removes the managed OneMoreFFmpeg completion hook for the active or
// specified shell.
func Uninstall(opts InstallOptions) (InstallResult, error) {
	return applyCompletionConfig(opts, false)
}

func applyCompletionConfig(opts InstallOptions, add bool) (InstallResult, error) {
	goos := opts.GOOS
	if goos == "" {
		goos = runtime.GOOS
	}
	var shell string
	detectSource := "explicit"
	if strings.TrimSpace(opts.Shell) != "" {
		var err error
		shell, err = NormalizeShell(opts.Shell)
		if err != nil {
			return InstallResult{}, err
		}
	} else {
		detOpts := opts.Detect
		if detOpts.GOOS == "" {
			detOpts.GOOS = goos
		}
		detected, err := DetectShell(detOpts)
		if err != nil {
			return InstallResult{}, err
		}
		shell = detected.Shell
		detectSource = detected.Source
	}

	targetPath, err := TargetPath(shell, opts.HomeDir, opts.Path, goos)
	if err != nil {
		return InstallResult{}, err
	}

	res := InstallResult{
		Shell:        shell,
		DetectSource: detectSource,
		TargetPath:   targetPath,
		DryRun:       opts.DryRun,
		ReloadHint:   reloadHint(shell, targetPath),
	}

	// #nosec G304 -- reads user shell completion profile resolved by shell detector
	existingBytes, readErr := os.ReadFile(targetPath)
	existed := true
	mode := os.FileMode(0o644)
	if readErr != nil {
		if errors.Is(readErr, os.ErrNotExist) {
			existed = false
		} else {
			return InstallResult{}, apperrors.New(apperrors.E5009, "completion config cannot be read").WithCause(readErr.Error())
		}
	} else if info, statErr := os.Stat(targetPath); statErr == nil && info.Mode().Perm() != 0 {
		mode = info.Mode().Perm()
	}

	raw := string(existingBytes)
	lineEnding := "\n"
	if goos == "windows" || strings.Contains(raw, "\r\n") {
		lineEnding = "\r\n"
	}
	normalized := strings.ReplaceAll(raw, "\r\n", "\n")
	stripped := stripManagedBlock(normalized)

	var updated string
	if add {
		block := renderStartupBlock(shell, opts.SelfExecutable)
		base := strings.TrimRight(stripped, "\n")
		if base != "" {
			updated = base + "\n\n" + block + "\n"
		} else {
			updated = block + "\n"
		}
	} else {
		res.Removed = stripped != normalized
		updated = strings.TrimRight(stripped, "\n")
		if updated != "" {
			updated += "\n"
		}
	}

	res.Changed = !existed && add || (existed && updated != normalized)
	if lineEnding == "\r\n" && updated != "" {
		updated = strings.ReplaceAll(updated, "\n", "\r\n")
	}

	if opts.DryRun {
		return res, nil
	}

	isDedicatedFishFile := shell == "fish" && strings.EqualFold(filepath.Base(targetPath), "one-more-ffmpeg.fish")
	if !add && (strings.TrimSpace(updated) == "" && isDedicatedFishFile) {
		if err := os.Remove(targetPath); err != nil && !errors.Is(err, os.ErrNotExist) {
			return InstallResult{}, apperrors.New(apperrors.E5009, "fish completion file cannot be removed").WithCause(err.Error())
		}
		res.Applied = true
		return res, nil
	}
	if !add && !existed {
		res.Applied = true
		return res, nil
	}

	if err := fsatomic.WriteFile(targetPath, []byte(updated), mode); err != nil {
		return InstallResult{}, apperrors.New(apperrors.E5009, "completion config cannot be written").WithCause(err.Error())
	}
	res.Applied = true
	return res, nil
}

func renderStartupBlock(shell, selfExe string) string {
	exe := strings.TrimSpace(selfExe)
	if exe != "" && !filepath.IsAbs(exe) && !strings.HasPrefix(exe, "/") {
		exe = ""
	}
	var body string
	switch shell {
	case "bash", "zsh":
		lines := []string{
			blockMarkerStart,
			"if command -v one-more-ffmpeg >/dev/null 2>&1; then",
			fmt.Sprintf(`  eval "$(one-more-ffmpeg completion %s)"`, shell),
		}
		if exe != "" && !strings.ContainsAny(exe, "\r\n\x00") {
			lines = append(lines,
				fmt.Sprintf("elif [ -x %s ]; then", posixSingleQuote(exe)),
				fmt.Sprintf(`  eval "$(%s completion %s)"`, posixSingleQuote(exe), shell),
			)
		}
		lines = append(lines, "fi", blockMarkerEnd)
		body = strings.Join(lines, "\n")
	case "fish":
		lines := []string{
			blockMarkerStart,
			"if type -q one-more-ffmpeg",
			"  one-more-ffmpeg completion fish | source",
		}
		if exe != "" && !strings.ContainsAny(exe, "\r\n\x00") {
			lines = append(lines,
				fmt.Sprintf("else if test -x %s", fishSingleQuote(exe)),
				fmt.Sprintf("  %s completion fish | source", fishSingleQuote(exe)),
			)
		}
		lines = append(lines, "end", blockMarkerEnd)
		body = strings.Join(lines, "\n")
	case "pwsh", "powershell":
		lines := []string{
			blockMarkerStart,
			"if (Get-Command one-more-ffmpeg -ErrorAction SilentlyContinue) {",
			fmt.Sprintf("  one-more-ffmpeg completion %s | Out-String | Invoke-Expression", shell),
		}
		if exe != "" && !strings.ContainsAny(exe, "\r\n\x00") {
			lines = append(lines,
				fmt.Sprintf("} elseif (Test-Path -LiteralPath %s) {", psSingleQuote(exe)),
				fmt.Sprintf("  & %s completion %s | Out-String | Invoke-Expression", psSingleQuote(exe), shell),
			)
		}
		lines = append(lines, "}", blockMarkerEnd)
		body = strings.Join(lines, "\n")
	}
	return body
}

func stripManagedBlock(body string) string {
	start := strings.Index(body, blockMarkerStart)
	if start < 0 {
		return body
	}
	afterStart := start + len(blockMarkerStart)
	relEnd := strings.Index(body[afterStart:], blockMarkerEnd)
	if relEnd < 0 {
		return body
	}
	end := afterStart + relEnd + len(blockMarkerEnd)
	before := strings.TrimRight(body[:start], "\n")
	after := strings.TrimLeft(body[end:], "\n")
	switch {
	case before == "" && after == "":
		return ""
	case before == "":
		return after + "\n"
	case after == "":
		return before + "\n"
	default:
		return before + "\n\n" + after + "\n"
	}
}

func reloadHint(shell, targetPath string) string {
	switch shell {
	case "bash", "zsh":
		return "source " + posixSingleQuote(targetPath)
	case "fish":
		return "source " + fishSingleQuote(targetPath)
	case "pwsh", "powershell":
		return ". " + psSingleQuote(targetPath)
	default:
		return targetPath
	}
}

func posixSingleQuote(value string) string {
	return "'" + strings.ReplaceAll(value, "'", `'\''`) + "'"
}

func fishSingleQuote(value string) string {
	escaped := strings.ReplaceAll(value, `\`, `\\`)
	escaped = strings.ReplaceAll(escaped, `'`, `\'`)
	return "'" + escaped + "'"
}

func psSingleQuote(value string) string {
	return "'" + strings.ReplaceAll(value, "'", "''") + "'"
}
