package engine_test

import (
	"os"
	"path/filepath"
	"runtime"
	"testing"

	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/engine"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestDefaultTargetValidationAndPrecedence(t *testing.T) {
	t.Parallel()

	// Valid single selectors & zero value.
	require.NoError(t, (engine.DefaultTarget{}).Validate())
	require.NoError(t, (engine.DefaultTarget{Dir: "/opt/ffmpeg"}).Validate())
	require.NoError(t, (engine.DefaultTarget{FFmpegPath: "/opt/ffmpeg/bin/ffmpeg"}).Validate())
	require.NoError(t, (engine.DefaultTarget{InstallationID: "inst-123"}).Validate())
	require.NoError(t, (engine.DefaultTarget{FromEnv: true}).Validate())

	// Mutual exclusion & control-char rejection.
	require.Error(t, (engine.DefaultTarget{Dir: "/a", FFmpegPath: "/b/ffmpeg"}).Validate())
	require.Error(t, (engine.DefaultTarget{Dir: "/a", FromEnv: true}).Validate())
	require.Error(t, (engine.DefaultTarget{InstallationID: "id", Dir: "/a"}).Validate())
	require.Error(t, (engine.DefaultTarget{Dir: "/bad\npath"}).Validate())

	// Server default applies when per-request spec has no selector.
	dt := engine.DefaultTarget{Dir: "/default/ffmpeg"}
	applied := dt.ApplyTo(engine.TargetSpec{CommandLabel: "capabilities"}, "", nil)
	assert.Equal(t, "/default/ffmpeg", applied.Dir)
	assert.Empty(t, applied.FFmpegPath)
	assert.Empty(t, applied.InstallationID)

	// Per-request explicit selector ALWAYS overrides server default.
	overridden := dt.ApplyTo(engine.TargetSpec{FFmpegPath: "/explicit/ffmpeg"}, "", nil)
	assert.Equal(t, "/explicit/ffmpeg", overridden.FFmpegPath)
	assert.Empty(t, overridden.Dir)
}

func TestDefaultTargetFromEnvResolutionOrder(t *testing.T) {
	t.Parallel()

	dt := engine.DefaultTarget{FromEnv: true}

	// 1. ONE_MORE_FFMPEG_DIR takes priority over FFMPEG_DIR.
	spec1 := dt.ApplyTo(engine.TargetSpec{}, t.TempDir(), []string{
		"FFMPEG_DIR=/legacy/ffmpeg",
		"ONE_MORE_FFMPEG_DIR=/omf/ffmpeg",
	})
	assert.Equal(t, "/omf/ffmpeg", spec1.Dir)

	// 2. FFMPEG_DIR fallback when ONE_MORE_FFMPEG_DIR is unset.
	spec2 := dt.ApplyTo(engine.TargetSpec{}, t.TempDir(), []string{
		"FFMPEG_DIR=/legacy/ffmpeg",
	})
	assert.Equal(t, "/legacy/ffmpeg", spec2.Dir)

	// 3. Managed current.pointer fallback when env vars are unset.
	dataRoot := t.TempDir()
	managedDir := filepath.Join(dataRoot, "apps", "official", "daily", "abc123")
	require.NoError(t, os.MkdirAll(managedDir, 0o755))
	binName := "ffmpeg"
	if runtime.GOOS == "windows" {
		binName = "ffmpeg.exe"
	}
	binPath := filepath.Join(managedDir, binName)
	require.NoError(t, os.WriteFile(binPath, []byte("stub"), 0o755))
	require.NoError(t, os.WriteFile(filepath.Join(dataRoot, "current.pointer"), []byte(managedDir+"\n"), 0o644))

	spec3 := dt.ApplyTo(engine.TargetSpec{}, dataRoot, []string{})
	if spec3.FFmpegPath != "" {
		assert.Equal(t, binPath, spec3.FFmpegPath)
	} else {
		assert.Equal(t, managedDir, spec3.Dir)
	}
	args := dt.ResolveCLIArgs(dataRoot, []string{"ONE_MORE_FFMPEG_DIR=/omf/dir"})
	assert.Equal(t, []string{"--dir", "/omf/dir"}, args)
}
