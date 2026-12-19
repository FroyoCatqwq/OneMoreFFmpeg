package cli_test

import (
	"encoding/json"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	appcli "github.com/FroyoCatqwq/OneMoreFFmpeg/internal/cli"
	apperrors "github.com/FroyoCatqwq/OneMoreFFmpeg/internal/core/errors"
	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/core/model"
	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/infra/paths"
	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/testutil"
	"github.com/stretchr/testify/require"
)

func TestOneKeyInstallAndUninstallCommands(t *testing.T) {
	dataRoot := t.TempDir()
	t.Setenv(paths.HomeEnv, dataRoot)
	fake := testutil.NewFakeFFmpeg(t)
	setVersionEnv(t, fake)
	releaseFile, archivePath := buildCLIReleaseAndArchive(t, fake)

	// Dry-run one-key install does not create files.
	opts, stdout, stderr := testOptions("one-key-install-ffmpeg", "--no-env", "--release", releaseFile, "--artifact", archivePath, "--dry-run", "--output-format", "json", "--detail", "full")
	require.Equal(t, 0, appcli.Run(t.Context(), opts), stderr.String())
	var installEnv struct {
		OK      bool              `json:"ok"`
		Command string            `json:"command"`
		Data    model.InstallData `json:"data"`
	}
	require.NoError(t, json.Unmarshal(stdout.Bytes(), &installEnv))
	require.Equal(t, "one-key-install-ffmpeg", installEnv.Command)
	require.True(t, installEnv.Data.DryRun)
	_, statErr := os.Stat(installEnv.Data.RootDir)
	require.ErrorIs(t, statErr, os.ErrNotExist)

	// Real one-key install (applies by default).
	opts, stdout, stderr = testOptions("one-key-install-ffmpeg", "--no-env", "--release", releaseFile, "--artifact", archivePath, "--output-format", "json", "--detail", "full")
	require.Equal(t, 0, appcli.Run(t.Context(), opts), stderr.String())
	require.NoError(t, json.Unmarshal(stdout.Bytes(), &installEnv))
	require.True(t, installEnv.OK)
	require.False(t, installEnv.Data.DryRun)
	require.FileExists(t, filepath.Join(installEnv.Data.RootDir, "install.json"))

	// Dry-run one-key uninstall finds installed root automatically.
	opts, stdout, stderr = testOptions("one-key-uninstall-ffmpeg", "--no-env", "--dry-run", "--output-format", "json", "--detail", "full")
	require.Equal(t, 0, appcli.Run(t.Context(), opts), stderr.String())
	var uninstallEnv struct {
		OK      bool                `json:"ok"`
		Command string              `json:"command"`
		Data    model.UninstallData `json:"data"`
	}
	require.NoError(t, json.Unmarshal(stdout.Bytes(), &uninstallEnv))
	require.Equal(t, "one-key-uninstall-ffmpeg", uninstallEnv.Command)
	require.True(t, uninstallEnv.Data.DryRun)
	require.False(t, uninstallEnv.Data.Applied)
	require.Equal(t, installEnv.Data.RootDir, uninstallEnv.Data.RootDir)

	// Real one-key uninstall removes it.
	opts, stdout, stderr = testOptions("one-key-uninstall-ffmpeg", "--no-env", "--output-format", "json", "--detail", "full")
	require.Equal(t, 0, appcli.Run(t.Context(), opts), stderr.String())
	require.NoError(t, json.Unmarshal(stdout.Bytes(), &uninstallEnv))
	require.True(t, uninstallEnv.OK)
	require.False(t, uninstallEnv.Data.DryRun)
	require.True(t, uninstallEnv.Data.Applied)
	_, statErr = os.Stat(installEnv.Data.RootDir)
	require.ErrorIs(t, statErr, os.ErrNotExist)

	// Running one-key-uninstall-ffmpeg again fails cleanly with E1002.
	opts, stdout, _ = testOptions("one-key-uninstall-ffmpeg", "--no-env", "--output-format", "json", "--detail", "full")
	require.Equal(t, 1, appcli.Run(t.Context(), opts))
	errObj := parseV2Error(t, stdout.Bytes())
	require.False(t, errObj.OK)
	require.Equal(t, string(apperrors.E1002), errObj.Error.Code)
}

func TestOneKeyInstallAndUninstallWithUnixEnv(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("POSIX shim test runs on Unix")
	}
	t.Setenv("HOME", t.TempDir())
	dataRoot := t.TempDir()
	t.Setenv(paths.HomeEnv, dataRoot)
	fake := testutil.NewFakeFFmpeg(t)
	setVersionEnv(t, fake)
	releaseFile, archivePath := buildCLIReleaseAndArchive(t, fake)

	opts, _, stderr := testOptions("one-key-install-ffmpeg", "--release", releaseFile, "--artifact", archivePath, "--no-shell-rc", "--output-format", "json", "--detail", "full")
	require.Equal(t, 0, appcli.Run(t.Context(), opts), stderr.String())
	shim := filepath.Join(os.Getenv("HOME"), ".local", "bin", "ffmpeg")
	require.FileExists(t, shim)

	opts, _, stderr = testOptions("one-key-uninstall-ffmpeg", "--no-shell-rc", "--output-format", "json", "--detail", "full")
	require.Equal(t, 0, appcli.Run(t.Context(), opts), stderr.String())
	_, err := os.Stat(shim)
	require.ErrorIs(t, err, os.ErrNotExist)
	require.True(t, strings.HasPrefix(shim, os.Getenv("HOME")))
}

func TestOneKeyFlagValidationAndHumanOutput(t *testing.T) {
	dataRoot := t.TempDir()
	t.Setenv(paths.HomeEnv, dataRoot)
	fake := testutil.NewFakeFFmpeg(t)
	setVersionEnv(t, fake)
	releaseFile, archivePath := buildCLIReleaseAndArchive(t, fake)

	// Extra positional arguments rejected on both one-key commands.
	for _, cmdName := range []string{"one-key-install-ffmpeg", "one-key-uninstall-ffmpeg"} {
		opts, stdout, _ := testOptions(cmdName, "unexpected-arg", "--output-format", "json", "--detail", "full")
		require.Equal(t, 2, appcli.Run(t.Context(), opts), cmdName)
		errObj := parseV2Error(t, stdout.Bytes())
		require.Equal(t, string(apperrors.E7001), errObj.Error.Code)

		// --help exits 0 and no longer labels the command itself [experimental]
		// (global flags such as --where may carry their own [EXPERIMENTAL] tag).
		opts, outBuf, _ := testOptions(cmdName, "--help")
		require.Equal(t, 0, appcli.Run(t.Context(), opts), cmdName)
		cmdHelp, _, _ := strings.Cut(outBuf.String(), "GLOBAL OPTIONS:")
		require.NotContains(t, strings.ToLower(cmdHelp), "[experimental]")
	}

	// Conflicting --release + --provider -> E1001.
	opts, stdout, _ := testOptions("one-key-install-ffmpeg", "--release", releaseFile, "--provider", "official", "--output-format", "json", "--detail", "full")
	require.Equal(t, 1, appcli.Run(t.Context(), opts))
	errObj := parseV2Error(t, stdout.Bytes())
	require.Equal(t, string(apperrors.E1001), errObj.Error.Code)

	// Invalid --proxy and --github-mirror rejected with E7005.
	opts, stdout, _ = testOptions("one-install", "--proxy", "ftp://127.0.0.1:21", "--release", releaseFile, "--artifact", archivePath, "--dry-run", "--output-format", "json", "--detail", "full")
	require.Equal(t, 2, appcli.Run(t.Context(), opts))
	require.NoError(t, json.Unmarshal(stdout.Bytes(), &errObj))
	require.Equal(t, string(apperrors.E7005), errObj.Error.Code)

	opts, stdout, _ = testOptions("one-install", "--github-mirror", "http://bad.example", "--release", releaseFile, "--artifact", archivePath, "--dry-run", "--output-format", "json", "--detail", "full")
	require.Equal(t, 2, appcli.Run(t.Context(), opts))
	require.NoError(t, json.Unmarshal(stdout.Bytes(), &errObj))
	require.Equal(t, string(apperrors.E7005), errObj.Error.Code)

	// Conflicting --root + --installation-id on one-key-uninstall-ffmpeg -> E7001.
	opts, stdout, _ = testOptions("one-uninstall", "--root", dataRoot, "--installation-id", "inst-0000000000000000", "--no-env", "--output-format", "json", "--detail", "full")
	require.Equal(t, 2, appcli.Run(t.Context(), opts))
	require.NoError(t, json.Unmarshal(stdout.Bytes(), &errObj))
	require.Equal(t, string(apperrors.E7001), errObj.Error.Code)

	// Conflicting uninstall locators -> E7001.
	opts, stdout, _ = testOptions("uninstall", "--current", "--root", dataRoot, "--output-format", "json", "--detail", "full")
	require.Equal(t, 2, appcli.Run(t.Context(), opts))
	require.NoError(t, json.Unmarshal(stdout.Bytes(), &errObj))
	require.Equal(t, string(apperrors.E7001), errObj.Error.Code)

	// Human-mode output check (no --json) for one-key install & uninstall, including --emit-trio-lock.
	opts, humanOut, humanErr := testOptions("one-key-install-ffmpeg", "--no-env", "--emit-trio-lock", "--release", releaseFile, "--artifact", archivePath)
	require.Equal(t, 0, appcli.Run(t.Context(), opts), humanErr.String())
	require.NotContains(t, strings.ToLower(humanOut.String()), "experimental")
	require.Contains(t, humanOut.String(), "installation: inst-")
	require.Contains(t, humanOut.String(), "env: skipped (--no-env)")

	opts, humanOut, humanErr = testOptions("one-key-uninstall-ffmpeg", "--no-env")
	require.Equal(t, 0, appcli.Run(t.Context(), opts), humanErr.String())
	require.NotContains(t, strings.ToLower(humanOut.String()), "experimental")
	require.Contains(t, humanOut.String(), "quarantined ")

	// Aliases `one-install` and `one-uninstall` work and emit canonical JSON command names.
	opts, aliasOut, aliasErr := testOptions("one-install", "--no-env", "--emit-trio-lock", "--release", releaseFile, "--artifact", archivePath, "--output-format", "json", "--detail", "full")
	require.Equal(t, 0, appcli.Run(t.Context(), opts), aliasErr.String())
	var installEnv struct {
		OK      bool              `json:"ok"`
		Command string            `json:"command"`
		Data    model.InstallData `json:"data"`
	}
	require.NoError(t, json.Unmarshal(aliasOut.Bytes(), &installEnv))
	require.True(t, installEnv.OK)
	require.Equal(t, "one-key-install-ffmpeg", installEnv.Command)
	require.NotEmpty(t, installEnv.Data.LockPath)
	require.FileExists(t, installEnv.Data.LockPath)

	opts, aliasOut, aliasErr = testOptions("one-uninstall", "--installation-id", installEnv.Data.InstallationID, "--no-env", "--output-format", "json", "--detail", "full")
	require.Equal(t, 0, appcli.Run(t.Context(), opts), aliasErr.String())
	var uninstallEnv struct {
		OK      bool                `json:"ok"`
		Command string              `json:"command"`
		Data    model.UninstallData `json:"data"`
	}
	require.NoError(t, json.Unmarshal(aliasOut.Bytes(), &uninstallEnv))
	require.True(t, uninstallEnv.OK)
	require.Equal(t, "one-key-uninstall-ffmpeg", uninstallEnv.Command)
	require.True(t, uninstallEnv.Data.Applied)
}

func TestUninstallUnsetEnvAndDryRun(t *testing.T) {
	dataRoot := t.TempDir()
	t.Setenv(paths.HomeEnv, dataRoot)
	fake := testutil.NewFakeFFmpeg(t)
	setVersionEnv(t, fake)
	releaseFile, archivePath := buildCLIReleaseAndArchive(t, fake)

	opts, _, stderr := testOptions("one-key-install-ffmpeg", "--no-env", "--release", releaseFile, "--artifact", archivePath, "--output-format", "json", "--detail", "full")
	require.Equal(t, 0, appcli.Run(t.Context(), opts), stderr.String())

	// Cross-platform dry-run preview with --unset-env in human mode and JSON mode.
	opts, humanOut, humanErr := testOptions("uninstall", "--unset-env")
	require.Equal(t, 0, appcli.Run(t.Context(), opts), humanErr.String())
	require.Contains(t, humanOut.String(), "env: will also unset managed entries (--unset-env)")

	opts, jsonOut, jsonErr := testOptions("uninstall", "--unset-env", "--output-format", "json", "--detail", "full")
	require.Equal(t, 0, appcli.Run(t.Context(), opts), jsonErr.String())
	var dryEnv struct {
		OK   bool                `json:"ok"`
		Data model.UninstallData `json:"data"`
	}
	require.NoError(t, json.Unmarshal(jsonOut.Bytes(), &dryEnv))
	require.True(t, dryEnv.OK)
	require.True(t, dryEnv.Data.DryRun)
	require.False(t, dryEnv.Data.Applied)
	require.DirExists(t, dryEnv.Data.RootDir)

	if runtime.GOOS != "windows" {
		homeDir := t.TempDir()
		t.Setenv("HOME", homeDir)
		t.Setenv("SHELL", "/bin/bash")
		opts, _, errBuf := testOptions("env", "set", "--apply", "--output-format", "json", "--detail", "full")
		require.Equal(t, 0, appcli.Run(t.Context(), opts), errBuf.String())

		opts, outBuf, errBuf := testOptions("uninstall", "--unset-env", "--apply")
		require.Equal(t, 0, appcli.Run(t.Context(), opts), errBuf.String())
		require.Contains(t, outBuf.String(), "env: unset managed PATH/variables/shims")
		_, statErr := os.Stat(dryEnv.Data.RootDir)
		require.ErrorIs(t, statErr, os.ErrNotExist)
	}
}
