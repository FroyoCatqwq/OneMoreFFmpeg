package detect_test

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	apperrors "github.com/FroyoCatqwq/OneMoreFFmpeg/internal/core/errors"
	appdetect "github.com/FroyoCatqwq/OneMoreFFmpeg/internal/feature/detect"
	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/testutil"
)

func normalizeTestPath(p string) string {
	cleaned := filepath.Clean(p)
	if resolved, err := filepath.EvalSymlinks(cleaned); err == nil {
		cleaned = resolved
	} else if abs, err := filepath.Abs(cleaned); err == nil {
		cleaned = abs
	}
	if runtime.GOOS == "windows" {
		return strings.ToLower(cleaned)
	}
	return cleaned
}

func TestValidateDirFindsBinSubdirectory(t *testing.T) {
	root := t.TempDir()
	fake := testutil.NewFakeFFmpegAt(t, filepath.Join(root, "bin"))
	detector := newDetector(t, fake)

	report, err := detector.ValidateDir(t.Context(), root, isolatedOptions())
	require.NoError(t, err)
	require.Equal(t, "healthy", report.Status)

	var ffmpegCheck string
	for _, check := range report.Checks {
		if check.Name == "ffmpeg_exists" {
			ffmpegCheck = check.Detail
		}
	}
	require.Equal(t, normalizeTestPath(fake.FFmpegPath), normalizeTestPath(ffmpegCheck))
}

func TestValidateDirWithoutBinariesFails(t *testing.T) {
	root := t.TempDir()
	require.NoError(t, os.WriteFile(filepath.Join(root, "readme.txt"), []byte("nothing"), 0o644))
	detector := appdetect.New()

	_, err := detector.ValidateDir(t.Context(), root, isolatedOptions())
	typed, ok := apperrors.As(err)
	require.True(t, ok)
	require.Equal(t, apperrors.E1002, typed.Code)
}

func TestDetectDropsCandidatesWithoutBinaries(t *testing.T) {
	empty := t.TempDir()
	t.Setenv("ONE_MORE_FFMPEG_DIR", empty)
	t.Setenv("FFMPEG_DIR", "")
	opts := isolatedOptions()
	opts.NoEnv = false
	opts.NoValidate = true

	result, err := appdetect.New().Detect(t.Context(), opts)
	require.NoError(t, err)
	require.Empty(t, result.Installations)
	require.Empty(t, result.Reports)
}

func TestDetectValidationIsNotCanceledByScanBudget(t *testing.T) {
	fake := testutil.NewFakeFFmpeg(t)
	detector := newDetector(t, fake)
	opts := isolatedOptions()
	opts.Dir = fake.Dir
	// The discovery budget is already exhausted before probing starts; the
	// probe must still run with its own timeout and produce a healthy report.
	opts.Timeout = time.Nanosecond
	opts.ProbeTimeout = 5 * time.Second

	result, err := detector.Detect(t.Context(), opts)
	require.NoError(t, err)
	require.Len(t, result.Installations, 1)
	require.Equal(t, "healthy", result.Installations[0].Status)
	require.Equal(t, "n9.0.2", result.Installations[0].Version)
}

func TestScanMaxFilesIsGlobalAcrossRoots(t *testing.T) {
	first := t.TempDir()
	require.NoError(t, os.WriteFile(filepath.Join(first, "filler.txt"), []byte("x"), 0o644))
	second := t.TempDir()
	testutil.NewFakeFFmpegAt(t, second)

	opts := isolatedOptions()
	opts.Scan = true
	opts.Roots = []string{first, second}
	opts.MaxFiles = 1
	opts.MaxDepth = 4

	result, err := appdetect.New().Detect(t.Context(), opts)
	require.NoError(t, err)
	require.Empty(t, result.Installations)

	foundLimit := false
	for _, item := range result.Errors {
		if item.Code == "OMF-E1008" {
			foundLimit = true
		}
	}
	require.True(t, foundLimit)
}

func TestDetectInstallationIDStableWithoutValidation(t *testing.T) {
	fake := testutil.NewFakeFFmpeg(t)
	detector := newDetector(t, fake)
	opts := isolatedOptions()
	opts.Dir = fake.Dir
	opts.NoValidate = true

	first, err := detector.Detect(t.Context(), opts)
	require.NoError(t, err)
	second, err := detector.Detect(t.Context(), opts)
	require.NoError(t, err)
	require.Len(t, first.Installations, 1)
	require.Len(t, second.Installations, 1)
	require.Equal(t, first.Installations[0].ID, second.Installations[0].ID)
	require.Equal(t, first.Installations[0].Fingerprint, second.Installations[0].Fingerprint)
}

func TestDetectDeduplicatesManagedPosixShim(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("POSIX managed shim deduplication applies on Unix")
	}
	fake := testutil.NewFakeFFmpeg(t)
	shimDir := t.TempDir()
	shim := "#!/bin/sh\n# OneMoreFFmpeg managed shim\nexec '" + fake.FFmpegPath + "' \"$@\"\n"
	require.NoError(t, os.WriteFile(filepath.Join(shimDir, "ffmpeg"), []byte(shim), 0o755))

	t.Setenv("PATH", shimDir)
	t.Setenv("ONE_MORE_FFMPEG_DIR", fake.Dir)
	t.Setenv("FFMPEG_DIR", "")

	opts := isolatedOptions()
	opts.NoPath = false
	opts.NoEnv = false
	opts.NoValidate = true

	result, err := appdetect.New().Detect(t.Context(), opts)
	require.NoError(t, err)
	require.Len(t, result.Installations, 1, "managed shim and underlying binary must deduplicate")
	require.Equal(t, normalizeTestPath(fake.Dir), normalizeTestPath(result.Installations[0].RootDir))
}

func TestDetectFindsThreeLevelManagedAppsDir(t *testing.T) {
	dataRoot := t.TempDir()
	t.Setenv("ONE_MORE_FFMPEG_HOME", dataRoot)
	binDir := filepath.Join(dataRoot, "apps", "official", "latest", "0123456789abcdef", "bin")
	fake := testutil.NewFakeFFmpegAt(t, binDir)

	opts := appdetect.DefaultOptions()
	opts.NoPath = true
	opts.NoEnv = true
	opts.NoCommon = true
	opts.NoManaged = false
	opts.NoValidate = true

	result, err := appdetect.New().Detect(t.Context(), opts)
	require.NoError(t, err)
	found := false
	for _, inst := range result.Installations {
		if normalizeTestPath(inst.RootDir) == normalizeTestPath(fake.Dir) {
			require.Contains(t, inst.Sources, "managed")
			require.NotContains(t, inst.Sources, "common_dir")
			found = true
			break
		}
	}
	require.True(t, found, "detect must discover 3-level managed install at <data-root>/apps/<provider>/<tag>/<sha>/bin")
}
