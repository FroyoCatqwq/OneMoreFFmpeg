package completion_test

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"

	apperrors "github.com/FroyoCatqwq/OneMoreFFmpeg/internal/core/errors"
	appcomp "github.com/FroyoCatqwq/OneMoreFFmpeg/internal/feature/completion"
)

func TestSupportedShellsAndNormalize(t *testing.T) {
	require.Equal(t, []string{"bash", "zsh", "fish", "pwsh", "powershell"}, appcomp.SupportedShells())

	valid := map[string]string{
		"bash":               "bash",
		"zsh":                "zsh",
		"fish":               "fish",
		"pwsh":               "pwsh",
		"pwsh.exe":           "pwsh",
		"pwsh7":              "pwsh",
		"powershell7":        "pwsh",
		"powershell":         "powershell",
		"powershell.exe":     "powershell",
		"powershell5":        "powershell",
		"winps":              "powershell",
		"windows-powershell": "powershell",
	}
	for input, want := range valid {
		got, err := appcomp.NormalizeShell(input)
		require.NoError(t, err, input)
		require.Equal(t, want, got, input)
	}

	for _, bad := range []string{"cmd", "cmd.exe", "CMD", "nu", "nushell", "elvish", "xonsh", "sh", "dash", "ash", "-sh", "tcsh"} {
		_, err := appcomp.NormalizeShell(bad)
		require.Error(t, err, bad)
		typed, ok := apperrors.As(err)
		require.True(t, ok, bad)
		require.Equal(t, apperrors.E7005, typed.Code, bad)
		require.Contains(t, typed.Message, "not supported", bad)
	}

	_, err := appcomp.NormalizeShell("   ")
	typed, ok := apperrors.As(err)
	require.True(t, ok)
	require.Equal(t, apperrors.E7001, typed.Code)
}

func TestDetectShellProcessesAndFallback(t *testing.T) {
	cases := []struct {
		name      string
		opts      appcomp.DetectOptions
		wantShell string
		wantErr   bool
	}{
		{
			name:      "linux bash parent",
			opts:      appcomp.DetectOptions{GOOS: "linux", Ancestors: []string{"bash", "sshd"}},
			wantShell: "bash",
		},
		{
			name:      "linux zsh parent",
			opts:      appcomp.DetectOptions{GOOS: "linux", Ancestors: []string{"zsh", "tmux"}},
			wantShell: "zsh",
		},
		{
			name:      "linux fish parent",
			opts:      appcomp.DetectOptions{GOOS: "linux", Ancestors: []string{"fish"}},
			wantShell: "fish",
		},
		{
			name:      "windows pwsh 7 parent",
			opts:      appcomp.DetectOptions{GOOS: "windows", Ancestors: []string{"pwsh.exe", "WindowsTerminal.exe"}},
			wantShell: "pwsh",
		},
		{
			name:      "windows powershell 5 parent",
			opts:      appcomp.DetectOptions{GOOS: "windows", Ancestors: []string{"powershell.exe", "explorer.exe"}},
			wantShell: "powershell",
		},
		{
			name:    "windows cmd.exe inside pwsh 7 is strictly rejected",
			opts:    appcomp.DetectOptions{GOOS: "windows", Ancestors: []string{"cmd.exe", "pwsh.exe"}},
			wantErr: true,
		},
		{
			name:    "windows cmd.exe inside powershell 5 is strictly rejected",
			opts:    appcomp.DetectOptions{GOOS: "windows", Ancestors: []string{"cmd.exe", "powershell.exe"}},
			wantErr: true,
		},
		{
			name:    "windows standalone cmd.exe is rejected",
			opts:    appcomp.DetectOptions{GOOS: "windows", Ancestors: []string{"cmd.exe", "WindowsTerminal.exe"}},
			wantErr: true,
		},
		{
			name:    "linux nushell is rejected even when bash is grandparent",
			opts:    appcomp.DetectOptions{GOOS: "linux", Ancestors: []string{"nu", "bash"}},
			wantErr: true,
		},
		{
			name:    "linux plain sh is rejected",
			opts:    appcomp.DetectOptions{GOOS: "linux", Ancestors: []string{"sh"}},
			wantErr: true,
		},
		{
			name:    "linux sh inside bash is strictly rejected",
			opts:    appcomp.DetectOptions{GOOS: "linux", Ancestors: []string{"sh", "bash"}},
			wantErr: true,
		},
		{
			name:    "linux login -sh is strictly rejected",
			opts:    appcomp.DetectOptions{GOOS: "linux", Ancestors: []string{"-sh", "sshd"}},
			wantErr: true,
		},
		{
			name:      "linux login -bash is accepted",
			opts:      appcomp.DetectOptions{GOOS: "linux", Ancestors: []string{"-bash", "sshd"}},
			wantShell: "bash",
		},
		{
			name:    "env SHELL=/bin/sh is strictly rejected",
			opts:    appcomp.DetectOptions{GOOS: "linux", Ancestors: []string{}, Getenv: mapEnv(map[string]string{"SHELL": "/bin/sh"})},
			wantErr: true,
		},
		{
			name:    "windows system-only PSModulePath with ComSpec cmd.exe is rejected",
			opts:    appcomp.DetectOptions{GOOS: "windows", Ancestors: []string{}, Getenv: mapEnv(map[string]string{"PSModulePath": `C:\Program Files\WindowsPowerShell\Modules;C:\WINDOWS\system32\WindowsPowerShell\v1.0\Modules`, "ComSpec": `C:\Windows\System32\cmd.exe`})},
			wantErr: true,
		},
		{
			name:      "env FISH_VERSION fallback",
			opts:      appcomp.DetectOptions{GOOS: "linux", Ancestors: []string{}, Getenv: mapEnv(map[string]string{"FISH_VERSION": "3.7.1"})},
			wantShell: "fish",
		},
		{
			name:      "env POWERSHELL_DISTRIBUTION_CHANNEL fallback",
			opts:      appcomp.DetectOptions{GOOS: "windows", Ancestors: []string{}, Getenv: mapEnv(map[string]string{"POWERSHELL_DISTRIBUTION_CHANNEL": "MSI:Windows 10 Pro"})},
			wantShell: "pwsh",
		},
		{
			name:      "env PSModulePath WindowsPowerShell v1.0 fallback",
			opts:      appcomp.DetectOptions{GOOS: "windows", Ancestors: []string{}, Getenv: mapEnv(map[string]string{"PSModulePath": `C:\Users\u\Documents\WindowsPowerShell\Modules;C:\WINDOWS\system32\WindowsPowerShell\v1.0\Modules`})},
			wantShell: "powershell",
		},
		{
			name:      "env SHELL zsh fallback",
			opts:      appcomp.DetectOptions{GOOS: "linux", Ancestors: []string{}, Getenv: mapEnv(map[string]string{"SHELL": "/usr/bin/zsh"})},
			wantShell: "zsh",
		},
		{
			name:    "env ComSpec cmd.exe rejected",
			opts:    appcomp.DetectOptions{GOOS: "windows", Ancestors: []string{}, Getenv: mapEnv(map[string]string{"ComSpec": `C:\Windows\System32\cmd.exe`})},
			wantErr: true,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			res, err := appcomp.DetectShell(tc.opts)
			if tc.wantErr {
				require.Error(t, err)
				return
			}
			require.NoError(t, err)
			require.Equal(t, tc.wantShell, res.Shell)
		})
	}
}

func TestTargetPathsAndInstallUninstallIdempotent(t *testing.T) {
	home := t.TempDir()

	pBash, err := appcomp.TargetPath("bash", home, "", "linux")
	require.NoError(t, err)
	require.Equal(t, filepath.Join(home, ".bashrc"), pBash)

	pFish, err := appcomp.TargetPath("fish", home, "", "linux")
	require.NoError(t, err)
	require.Equal(t, filepath.Join(home, ".config", "fish", "completions", "one-more-ffmpeg.fish"), pFish)

	pPwshWin, err := appcomp.TargetPath("pwsh", home, "", "windows")
	require.NoError(t, err)
	require.Equal(t, filepath.Join(home, "Documents", "PowerShell", "Microsoft.PowerShell_profile.ps1"), pPwshWin)

	pPs5Win, err := appcomp.TargetPath("powershell", home, "", "windows")
	require.NoError(t, err)
	require.Equal(t, filepath.Join(home, "Documents", "WindowsPowerShell", "Microsoft.PowerShell_profile.ps1"), pPs5Win)

	_, err = appcomp.TargetPath("powershell", home, "", "linux")
	require.Error(t, err)

	// Install on bash with existing content: dry-run leaves untouched, apply writes idempotently.
	require.NoError(t, os.WriteFile(pBash, []byte("export FOO=bar\n"), 0o644))
	dry, err := appcomp.Install(appcomp.InstallOptions{
		Shell:   "bash",
		HomeDir: home,
		GOOS:    "linux",
		DryRun:  true,
	})
	require.NoError(t, err)
	require.True(t, dry.DryRun)
	require.False(t, dry.Applied)
	require.True(t, dry.Changed)
	rawBefore, err := os.ReadFile(pBash)
	require.NoError(t, err)
	require.Equal(t, "export FOO=bar\n", string(rawBefore))

	first, err := appcomp.Install(appcomp.InstallOptions{
		Shell:          "bash",
		HomeDir:        home,
		GOOS:           "linux",
		SelfExecutable: "/opt/bin/one-more-ffmpeg-v1.2.10-linux-amd64",
	})
	require.NoError(t, err)
	require.True(t, first.Applied)
	require.True(t, first.Changed)
	rawAfter1, err := os.ReadFile(pBash)
	require.NoError(t, err)
	require.Contains(t, string(rawAfter1), "export FOO=bar")
	require.Contains(t, string(rawAfter1), "# >>> OneMoreFFmpeg completion >>>")
	require.Contains(t, string(rawAfter1), "one-more-ffmpeg completion bash")
	require.Contains(t, string(rawAfter1), "/opt/bin/one-more-ffmpeg-v1.2.10-linux-amd64")

	// Second install is idempotent.
	second, err := appcomp.Install(appcomp.InstallOptions{
		Shell:          "bash",
		HomeDir:        home,
		GOOS:           "linux",
		SelfExecutable: "/opt/bin/one-more-ffmpeg-v1.2.10-linux-amd64",
	})
	require.NoError(t, err)
	require.False(t, second.Changed)
	rawAfter2, err := os.ReadFile(pBash)
	require.NoError(t, err)
	require.Equal(t, string(rawAfter1), string(rawAfter2))

	// Uninstall preserves user config and removes only managed block.
	uninstalled, err := appcomp.Uninstall(appcomp.InstallOptions{
		Shell:   "bash",
		HomeDir: home,
		GOOS:    "linux",
	})
	require.NoError(t, err)
	require.True(t, uninstalled.Applied)
	require.True(t, uninstalled.Removed)
	rawFinal, err := os.ReadFile(pBash)
	require.NoError(t, err)
	require.Equal(t, "export FOO=bar\n", string(rawFinal))

	// Dedicated fish completion file is removed completely on uninstall.
	_, err = appcomp.Install(appcomp.InstallOptions{Shell: "fish", HomeDir: home, GOOS: "linux"})
	require.NoError(t, err)
	_, err = os.Stat(pFish)
	require.NoError(t, err)
	_, err = appcomp.Uninstall(appcomp.InstallOptions{Shell: "fish", HomeDir: home, GOOS: "linux"})
	require.NoError(t, err)
	_, err = os.Stat(pFish)
	require.True(t, os.IsNotExist(err))
}

func TestRenderScriptDynamic(t *testing.T) {
	for _, shell := range appcomp.SupportedShells() {
		script, err := appcomp.RenderScript(shell, "/tmp/one-more-ffmpeg-v1.2.10")
		require.NoError(t, err, shell)
		require.Contains(t, script, "--generate-shell-completion", shell)
		require.Contains(t, script, "one-more-ffmpeg", shell)
	}
}

func TestRefreshInstalledOnlyTouchesInstalledShells(t *testing.T) {
	home := t.TempDir()

	// Install bash and fish with an old executable path; leave zsh untouched with user content.
	pZsh := filepath.Join(home, ".zshrc")
	require.NoError(t, os.WriteFile(pZsh, []byte("# user zshrc\n"), 0o644))

	_, err := appcomp.Install(appcomp.InstallOptions{
		Shell:          "bash",
		HomeDir:        home,
		GOOS:           "linux",
		SelfExecutable: "/opt/omf-old/one-more-ffmpeg",
	})
	require.NoError(t, err)
	_, err = appcomp.Install(appcomp.InstallOptions{
		Shell:          "fish",
		HomeDir:        home,
		GOOS:           "linux",
		SelfExecutable: "/opt/omf-old/one-more-ffmpeg",
	})
	require.NoError(t, err)

	outcome, err := appcomp.RefreshInstalled(appcomp.RefreshOptions{
		HomeDir:        home,
		GOOS:           "linux",
		SelfExecutable: "/opt/omf-new/one-more-ffmpeg",
		Detect:         appcomp.DetectOptions{GOOS: "linux", Ancestors: []string{"fish"}},
	})
	require.NoError(t, err)
	require.Len(t, outcome.Refreshed, 2)
	require.Equal(t, "fish", outcome.ActiveShell)
	require.Contains(t, outcome.ActiveReloadHint, "one-more-ffmpeg.fish")

	rawBash, err := os.ReadFile(filepath.Join(home, ".bashrc"))
	require.NoError(t, err)
	require.Contains(t, string(rawBash), "/opt/omf-new/one-more-ffmpeg")
	require.NotContains(t, string(rawBash), "/opt/omf-old/one-more-ffmpeg")

	rawFish, err := os.ReadFile(filepath.Join(home, ".config", "fish", "completions", "one-more-ffmpeg.fish"))
	require.NoError(t, err)
	require.Contains(t, string(rawFish), "/opt/omf-new/one-more-ffmpeg")

	rawZsh, err := os.ReadFile(pZsh)
	require.NoError(t, err)
	require.Equal(t, "# user zshrc\n", string(rawZsh))
}

func mapEnv(values map[string]string) func(string) string {
	return func(key string) string {
		return values[key]
	}
}
