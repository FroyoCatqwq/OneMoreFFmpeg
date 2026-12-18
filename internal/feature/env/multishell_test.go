package env

import (
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"testing"

	"github.com/stretchr/testify/require"

	apperrors "github.com/FroyoCatqwq/OneMoreFFmpeg/internal/core/errors"
	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/infra/platform"
)

type memEnvStore struct {
	values map[string]string
}

func (m *memEnvStore) Get(name string) (string, bool, error) {
	v, ok := m.values[name]
	return v, ok, nil
}
func (m *memEnvStore) Set(name, value string) error {
	m.values[name] = value
	return nil
}
func (m *memEnvStore) Remove(name string) error {
	delete(m.values, name)
	return nil
}

func TestFishQuoteEscapesQuotesAndBackslashes(t *testing.T) {
	require.Equal(t, `'plain'`, fishQuote("plain"))
	require.Equal(t, `'a\'b'`, fishQuote("a'b"))
	require.Equal(t, `'a\\b'`, fishQuote(`a\b`))
	require.Equal(t, `'$PATH'`, fishQuote("$PATH"))
	require.Equal(t, `'(rm -rf /)'`, fishQuote("(rm -rf /)"))
}

func TestWindowsShimValidationRejectsMetacharacters(t *testing.T) {
	validTarget := filepath.Join(t.TempDir(), "one-more-ffmpeg-v1.2.3-windows-amd64.exe")
	body, ok := formatWindowsShimBody(validTarget)
	require.True(t, ok)
	require.True(t, validManagedWindowsShimBody(body))

	_, ok = formatWindowsShimBody(`C:\tools\omf.exe & calc.exe`)
	require.False(t, ok)
	require.False(t, validManagedWindowsShimBody("@echo off\r\nrem OneMoreFFmpeg managed shim\r\n\"C:\\a.exe\" & calc %*\r\n"))
	require.False(t, validManagedWindowsShimBody("@echo off\r\ncalc.exe\r\n"))
}

func TestWindowsApplyAddsBothFFmpegAndSelfDirAndShim(t *testing.T) {
	if runtime.GOOS != "windows" {
		t.Skip("windows-specific PATH and .cmd shim test")
	}
	root := t.TempDir()
	selfDir := t.TempDir()
	selfExe := filepath.Join(selfDir, "one-more-ffmpeg-v1.2.3-windows-amd64.exe")
	require.NoError(t, os.WriteFile(selfExe, []byte("stub"), 0o755))

	store := &memEnvStore{values: map[string]string{"PATH": `C:\Windows\System32`}}
	res, err := Apply(t.Context(), ApplyOptions{
		DataRoot:       root,
		SelfExecutable: selfExe,
		Apply:          true,
		Store:          store,
	})
	require.NoError(t, err)
	require.True(t, res.Applied)

	pathVal := store.values["PATH"]
	require.Contains(t, pathVal, filepath.Join(root, "current", "bin"))
	require.Contains(t, pathVal, selfDir)

	exeAlias := filepath.Join(selfDir, "one-more-ffmpeg.exe")
	cmdShim := filepath.Join(selfDir, "one-more-ffmpeg.cmd")
	// On NTFS, Apply creates a native hardlink alias `one-more-ffmpeg.exe` so
	// PowerShell 5.1 / PowerShell 7 never pass arguments through cmd.exe.
	exeInfo, statErr := os.Stat(exeAlias)
	require.NoError(t, statErr)
	selfInfo, selfStatErr := os.Stat(selfExe)
	require.NoError(t, selfStatErr)
	require.True(t, os.SameFile(exeInfo, selfInfo), "expected one-more-ffmpeg.exe to hardlink to versioned exe")
	require.NoFileExists(t, cmdShim)

	// Unset removes both PATH entries and the managed hardlink alias.
	unsetRes, err := Unset(t.Context(), ApplyOptions{
		DataRoot:       root,
		SelfExecutable: selfExe,
		Apply:          true,
		Store:          store,
	})
	require.NoError(t, err)
	require.True(t, unsetRes.Applied)
	require.Equal(t, `C:\Windows\System32`, store.values["PATH"])
	require.NoFileExists(t, exeAlias)

	// Rollback of unset restores both PATH entries and the managed hardlink alias.
	rbRes, err := RollbackWithStore(t.Context(), root, unsetRes.JournalID, store)
	require.NoError(t, err)
	require.True(t, rbRes.Applied)
	require.Contains(t, store.values["PATH"], selfDir)
	require.FileExists(t, exeAlias)
	restoredInfo, err := os.Stat(exeAlias)
	require.NoError(t, err)
	require.True(t, os.SameFile(restoredInfo, selfInfo))
}

func TestWindowsApplyMigratesLegacyCmdShimAndPreservesStandaloneExe(t *testing.T) {
	if runtime.GOOS != "windows" {
		t.Skip("windows-specific alias migration test")
	}
	root := t.TempDir()
	selfDir := t.TempDir()
	selfExe := filepath.Join(selfDir, "one-more-ffmpeg-v1.3.3-windows-amd64.exe")
	require.NoError(t, os.WriteFile(selfExe, []byte("stub-v133"), 0o755))

	// Pre-populate a legacy managed .cmd shim from v1.3.2.
	cmdShim := filepath.Join(selfDir, "one-more-ffmpeg.cmd")
	legacyBody, ok := formatWindowsShimBody(selfExe)
	require.True(t, ok)
	require.NoError(t, os.WriteFile(cmdShim, []byte(legacyBody), 0o755))

	require.True(t, HasManagedWindowsSelfAliasOrShim(selfExe))

	store := &memEnvStore{values: map[string]string{"PATH": `C:\Windows\System32`}}
	res, err := Apply(t.Context(), ApplyOptions{
		DataRoot:       root,
		SelfExecutable: selfExe,
		Apply:          true,
		Store:          store,
	})
	require.NoError(t, err)
	require.True(t, res.Applied)

	exeAlias := filepath.Join(selfDir, "one-more-ffmpeg.exe")
	require.FileExists(t, exeAlias)
	require.NoFileExists(t, cmdShim)

	// Rollback restores the legacy .cmd shim and removes the newly created .exe alias.
	rbRes, err := RollbackWithStore(t.Context(), root, res.JournalID, store)
	require.NoError(t, err)
	require.True(t, rbRes.Applied)
	require.NoFileExists(t, exeAlias)
	require.FileExists(t, cmdShim)

	// SyncWindowsSelfAlias also migrates legacy .cmd shim -> native .exe hardlink.
	op, err := SyncWindowsSelfAlias(selfExe)
	require.NoError(t, err)
	require.Contains(t, op, "one-more-ffmpeg.exe")
	require.FileExists(t, exeAlias)
	require.NoFileExists(t, cmdShim)

	// A standalone user-owned `one-more-ffmpeg.exe` (link count == 1) must never be overwritten or removed.
	standaloneDir := t.TempDir()
	standaloneVersioned := filepath.Join(standaloneDir, "one-more-ffmpeg-v1.3.3-windows-amd64.exe")
	standaloneExe := filepath.Join(standaloneDir, "one-more-ffmpeg.exe")
	require.NoError(t, os.WriteFile(standaloneVersioned, []byte("versioned"), 0o755))
	require.NoError(t, os.WriteFile(standaloneExe, []byte("user-owned-standalone"), 0o755))
	require.False(t, HasManagedWindowsSelfAliasOrShim(standaloneVersioned))

	standaloneStore := &memEnvStore{values: map[string]string{"PATH": `C:\Windows\System32`}}
	_, err = Apply(t.Context(), ApplyOptions{
		DataRoot:       t.TempDir(),
		SelfExecutable: standaloneVersioned,
		Apply:          true,
		Store:          standaloneStore,
	})
	require.NoError(t, err)
	raw, err := os.ReadFile(standaloneExe)
	require.NoError(t, err)
	require.Equal(t, "user-owned-standalone", string(raw))

	// Direct linkWindowsExeAlias must also refuse to clobber a standalone exe (P3-1).
	err = linkWindowsExeAlias(standaloneVersioned, standaloneExe)
	require.Error(t, err)
	typed, ok := apperrors.As(err)
	require.True(t, ok)
	require.Equal(t, apperrors.E6007, typed.Code)
	raw, err = os.ReadFile(standaloneExe)
	require.NoError(t, err)
	require.Equal(t, "user-owned-standalone", string(raw))
}

func TestWindowsRollbackRejectsWrongSelfDirAndUnmanagedFiles(t *testing.T) {
	if runtime.GOOS != "windows" {
		t.Skip("windows-specific rollback guard test")
	}
	root := t.TempDir()
	selfDir := t.TempDir()
	otherDir := t.TempDir()
	selfExe := filepath.Join(selfDir, "one-more-ffmpeg-v1.3.4-windows-amd64.exe")
	otherExe := filepath.Join(otherDir, "one-more-ffmpeg-v1.3.4-windows-amd64.exe")
	require.NoError(t, os.WriteFile(selfExe, []byte("stub"), 0o755))
	require.NoError(t, os.WriteFile(otherExe, []byte("other"), 0o755))

	store := &memEnvStore{values: map[string]string{"PATH": `C:\Windows\System32`}}
	res, err := Apply(t.Context(), ApplyOptions{
		DataRoot:       root,
		SelfExecutable: selfExe,
		Apply:          true,
		Store:          store,
	})
	require.NoError(t, err)

	// Rollback pinned to a different SelfExecutable directory must reject the journal path (P2-1).
	_, err = RollbackWithOptions(t.Context(), RollbackOptions{
		DataRoot:       root,
		JournalID:      res.JournalID,
		SelfExecutable: otherExe,
		Store:          store,
	})
	require.Error(t, err)
	typed, ok := apperrors.As(err)
	require.True(t, ok)
	require.Equal(t, apperrors.E7001, typed.Code)

	// If the managed hardlink is replaced by a standalone user-owned exe before rollback,
	// rollback must refuse to delete it with OMF-E6007.
	aliasPath := filepath.Join(selfDir, "one-more-ffmpeg.exe")
	require.NoError(t, os.Remove(aliasPath))
	require.NoError(t, os.WriteFile(aliasPath, []byte("user-replaced-standalone"), 0o755))

	_, err = RollbackWithOptions(t.Context(), RollbackOptions{
		DataRoot:       root,
		JournalID:      res.JournalID,
		SelfExecutable: selfExe,
		Store:          store,
	})
	require.Error(t, err)
	typed, ok = apperrors.As(err)
	require.True(t, ok)
	require.Equal(t, apperrors.E6007, typed.Code)
	raw, readErr := os.ReadFile(aliasPath)
	require.NoError(t, readErr)
	require.Equal(t, "user-replaced-standalone", string(raw))
}

func TestWindowsNonNTFSFallbackEmitsWarningAndRollsBack(t *testing.T) {
	if runtime.GOOS != "windows" {
		t.Skip("windows-specific non-NTFS fallback test")
	}
	origLink := linkWindowsExeAliasFn
	linkWindowsExeAliasFn = func(_, _ string) error { return errors.ErrUnsupported }
	t.Cleanup(func() { linkWindowsExeAliasFn = origLink })

	root := t.TempDir()
	selfDir := t.TempDir()
	selfExe := filepath.Join(selfDir, "one-more-ffmpeg-v1.3.4-windows-amd64.exe")
	require.NoError(t, os.WriteFile(selfExe, []byte("stub"), 0o755))

	store := &memEnvStore{values: map[string]string{"PATH": `C:\Windows\System32`}}
	res, err := Apply(t.Context(), ApplyOptions{
		DataRoot:       root,
		SelfExecutable: selfExe,
		Apply:          true,
		Store:          store,
	})
	require.NoError(t, err)
	require.True(t, res.Applied)

	cmdShim := filepath.Join(selfDir, "one-more-ffmpeg.cmd")
	require.FileExists(t, cmdShim)
	require.NoFileExists(t, filepath.Join(selfDir, "one-more-ffmpeg.exe"))
	require.NotEmpty(t, res.Warnings)
	require.Equal(t, string(apperrors.W1005), res.Warnings[0].Code)
	require.Contains(t, res.Warnings[0].Message, "[-bufsize,-crf]")

	// Rollback cleanly removes the managed fallback .cmd shim.
	rbRes, err := RollbackWithOptions(t.Context(), RollbackOptions{
		DataRoot:       root,
		JournalID:      res.JournalID,
		SelfExecutable: selfExe,
		Store:          store,
	})
	require.NoError(t, err)
	require.True(t, rbRes.Applied)
	require.NoFileExists(t, cmdShim)
}

func TestPosixApplyUpdatesAllShellProfilesAndSelfShim(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("POSIX multi-shell test")
	}
	home := t.TempDir()
	t.Setenv("HOME", home)
	root := t.TempDir()
	selfDir := t.TempDir()
	selfExe := filepath.Join(selfDir, "one-more-ffmpeg-v1.2.3-linux-amd64")
	require.NoError(t, os.WriteFile(selfExe, []byte("#!/bin/sh\necho ok\n"), 0o755))

	// Pre-populate .bashrc so we verify user content is preserved on apply/unset/rollback.
	bashrc := filepath.Join(home, ".bashrc")
	require.NoError(t, os.WriteFile(bashrc, []byte("# existing user bashrc\nexport FOO=bar\n"), 0o644))

	res, err := Apply(t.Context(), ApplyOptions{
		DataRoot:       root,
		SelfExecutable: selfExe,
		Apply:          true,
	})
	require.NoError(t, err)
	require.True(t, res.Applied)

	// All 4 shims including one-more-ffmpeg must be created.
	for _, name := range []string{"ffmpeg", "ffprobe", "ffplay", "one-more-ffmpeg"} {
		shimPath := filepath.Join(home, ".local", "bin", name)
		raw, readErr := os.ReadFile(shimPath)
		require.NoError(t, readErr, name)
		require.True(t, validManagedShimBody(string(raw)), name)
	}
	selfShimRaw, err := os.ReadFile(filepath.Join(home, ".local", "bin", "one-more-ffmpeg"))
	require.NoError(t, err)
	require.Contains(t, string(selfShimRaw), selfExe)

	// POSIX profiles (.profile, .bashrc, .zshrc) and fish conf.d drop-in must be updated.
	for _, p := range []string{
		filepath.Join(home, ".profile"),
		bashrc,
		filepath.Join(home, ".zshrc"),
	} {
		raw, readErr := os.ReadFile(p)
		require.NoError(t, readErr, p)
		require.Contains(t, string(raw), shellRCMarkerStart, p)
		require.Contains(t, string(raw), filepath.Join(root, "current", "bin"), p)
		require.Contains(t, string(raw), selfDir, p)
	}
	fishConf := filepath.Join(home, ".config", "fish", "conf.d", "onemoreffmpeg.fish")
	fishRaw, err := os.ReadFile(fishConf)
	require.NoError(t, err)
	require.Contains(t, string(fishRaw), "set -gx PATH")
	require.Contains(t, string(fishRaw), filepath.Join(root, "current", "bin"))
	require.Contains(t, string(fishRaw), selfDir)

	// Unset cleans shims, strips blocks while keeping user .bashrc, and removes fish drop-in.
	unsetRes, err := Unset(t.Context(), ApplyOptions{
		DataRoot:       root,
		SelfExecutable: selfExe,
		Apply:          true,
	})
	require.NoError(t, err)
	require.True(t, unsetRes.Applied)
	require.NoFileExists(t, filepath.Join(home, ".local", "bin", "one-more-ffmpeg"))
	require.NoFileExists(t, fishConf)
	bashrcAfterUnset, err := os.ReadFile(bashrc)
	require.NoError(t, err)
	require.Contains(t, string(bashrcAfterUnset), "export FOO=bar")
	require.NotContains(t, string(bashrcAfterUnset), shellRCMarkerStart)

	// Rollback of original apply cleanly removes all managed files and restores .bashrc.
	rbApply, err := Rollback(t.Context(), root, res.JournalID)
	require.NoError(t, err)
	require.True(t, rbApply.Applied)
	require.NoFileExists(t, filepath.Join(home, ".zshrc"))
	require.NoFileExists(t, fishConf)
	bashrcRestored, err := os.ReadFile(bashrc)
	require.NoError(t, err)
	require.Equal(t, "# existing user bashrc\nexport FOO=bar\n", string(bashrcRestored))
}

func TestSystemApplyRequiresElevation(t *testing.T) {
	if platform.IsElevated() {
		t.Skip("test requires non-elevated process")
	}
	_, err := Apply(t.Context(), ApplyOptions{
		DataRoot: t.TempDir(),
		System:   true,
		Apply:    true,
	})
	typed, ok := apperrors.As(err)
	require.True(t, ok)
	require.Equal(t, apperrors.E6003, typed.Code)
}
