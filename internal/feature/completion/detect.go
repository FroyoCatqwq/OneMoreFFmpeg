package completion

import (
	"fmt"
	"math"
	"os"
	"path/filepath"
	"runtime"
	"strings"

	"github.com/shirou/gopsutil/v4/process"

	apperrors "github.com/FroyoCatqwq/OneMoreFFmpeg/internal/core/errors"
)

type DetectOptions struct {
	GOOS      string
	Ancestors []string
	Getenv    func(string) string
}

type DetectResult struct {
	Shell  string
	Source string
}

// DetectShell identifies the active shell from ancestor processes first (so
// Windows PowerShell 5 vs PowerShell 7 vs cmd vs Git Bash vs Linux bash/zsh/fish
// are distinguished accurately) and falls back to environment variables.
func DetectShell(opts DetectOptions) (DetectResult, error) {
	goos := opts.GOOS
	if goos == "" {
		goos = runtime.GOOS
	}
	getenv := opts.Getenv
	if getenv == nil {
		getenv = os.Getenv
	}
	ancestors := opts.Ancestors
	if ancestors == nil {
		ancestors = readAncestorProcesses()
	}

	// 1. Strict ancestor process inspection from closest parent upwards.
	// The nearest recognized shell process is authoritative: running inside
	// cmd.exe or POSIX sh (even when launched from pwsh/bash) is strictly
	// rejected rather than silently falling through to a grandparent shell.
	for _, proc := range ancestors {
		if shell, recognized := classifyProcessName(proc); recognized {
			canonical, err := NormalizeShell(shell)
			if err != nil {
				return DetectResult{}, err
			}
			return DetectResult{Shell: canonical, Source: "process:" + proc}, nil
		}
	}

	// 2. Fallback to shell-specific environment variables when ancestor process
	// inspection yields no recognized shell.
	if strings.TrimSpace(getenv("FISH_VERSION")) != "" {
		return DetectResult{Shell: "fish", Source: "env:FISH_VERSION"}, nil
	}
	if strings.TrimSpace(getenv("ZSH_VERSION")) != "" {
		return DetectResult{Shell: "zsh", Source: "env:ZSH_VERSION"}, nil
	}
	if strings.TrimSpace(getenv("BASH_VERSION")) != "" {
		return DetectResult{Shell: "bash", Source: "env:BASH_VERSION"}, nil
	}

	if channel := strings.TrimSpace(getenv("POWERSHELL_DISTRIBUTION_CHANNEL")); channel != "" {
		return DetectResult{Shell: "pwsh", Source: "env:POWERSHELL_DISTRIBUTION_CHANNEL"}, nil
	}
	if psModulePath := strings.TrimSpace(getenv("PSModulePath")); psModulePath != "" {
		lower := strings.ToLower(psModulePath)
		if strings.Contains(lower, `\powershell\7`) || strings.Contains(lower, `\powershell\modules`) || strings.Contains(lower, `/powershell/`) {
			return DetectResult{Shell: "pwsh", Source: "env:PSModulePath"}, nil
		}
		// Require the user-scoped Documents\WindowsPowerShell prefix injected by
		// Windows PowerShell 5.1 at startup; cmd.exe inherits only the system-wide
		// WindowsPowerShell\v1.0 path and must not be misidentified as powershell.
		if goos == "windows" && strings.Contains(lower, `\documents\windowspowershell\`) {
			return DetectResult{Shell: "powershell", Source: "env:PSModulePath"}, nil
		}
	}

	if rawShell := strings.TrimSpace(getenv("SHELL")); rawShell != "" {
		base := filepath.Base(rawShell)
		canonical, err := NormalizeShell(base)
		if err != nil {
			return DetectResult{}, apperrors.New(apperrors.E7005,
				fmt.Sprintf("detected unsupported shell %q from $SHELL; supported shells: bash, zsh, fish, pwsh, powershell (cmd and sh are not supported)", base)).
				WithDetails(map[string]any{"shell": base, "source": "env:SHELL", "supported": SupportedShells()})
		}
		return DetectResult{Shell: canonical, Source: "env:SHELL"}, nil
	}

	if goos == "windows" && strings.TrimSpace(getenv("ComSpec")) != "" && strings.EqualFold(filepath.Base(strings.TrimSpace(getenv("ComSpec"))), "cmd.exe") {
		return DetectResult{}, apperrors.New(apperrors.E7005,
			"detected unsupported shell \"cmd\" (from ComSpec): cmd is not supported; supported shells: bash, zsh, fish, pwsh, powershell").
			WithDetails(map[string]any{"shell": "cmd", "source": "env:ComSpec", "supported": SupportedShells()})
	}

	return DetectResult{}, apperrors.New(apperrors.E7005,
		"could not detect current shell; pass --shell <bash|zsh|fish|pwsh|powershell>").
		WithDetails(map[string]any{"supported": SupportedShells()})
}

func readAncestorProcesses() []string {
	const maxHops = 8
	out := make([]string, 0, maxHops)
	ppid := os.Getppid()
	if ppid <= 0 || ppid > math.MaxInt32 {
		return nil
	}
	pid := int32(ppid)
	seen := make(map[int32]struct{}, maxHops)
	for i := 0; i < maxHops && pid > 0; i++ {
		if _, dup := seen[pid]; dup {
			break
		}
		seen[pid] = struct{}{}
		proc, err := process.NewProcess(pid)
		if err != nil {
			break
		}
		name, err := proc.Name()
		if err != nil || strings.TrimSpace(name) == "" {
			if exe, exeErr := proc.Exe(); exeErr == nil && strings.TrimSpace(exe) != "" {
				name = filepath.Base(exe)
			}
		}
		if trimmed := strings.TrimSpace(name); trimmed != "" {
			out = append(out, trimmed)
		}
		ppid, err := proc.Ppid()
		if err != nil || ppid <= 0 || ppid == pid {
			break
		}
		if runtime.GOOS != "windows" && ppid <= 1 {
			break
		}
		pid = ppid
	}
	return out
}

func classifyProcessName(raw string) (string, bool) {
	base := strings.ToLower(strings.TrimSpace(filepath.Base(raw)))
	base = strings.TrimPrefix(base, "-")
	base = strings.TrimSuffix(base, ".exe")
	switch base {
	case "bash", "zsh", "fish", "pwsh", "powershell",
		"cmd", "nu", "nushell", "elvish", "xonsh", "tcsh", "csh", "dash", "ash", "ksh", "mksh", "sh", "oil", "osh":
		return base, true
	default:
		return "", false
	}
}
