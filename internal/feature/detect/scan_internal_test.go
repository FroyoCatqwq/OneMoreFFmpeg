package detect

import (
	"context"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/core/model"
)

func normalizeInternalPath(p string) string {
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

func TestScanExplicitRootUnderTmpIsNotExcluded(t *testing.T) {
	root := t.TempDir()
	binDir := filepath.Join(root, "ffmpeg-build", "bin")
	require.NoError(t, os.MkdirAll(binDir, 0o755))
	require.NoError(t, os.WriteFile(filepath.Join(binDir, "ffmpeg"), []byte("#!/bin/sh\n"), 0o755))
	require.NoError(t, os.WriteFile(filepath.Join(binDir, "ffprobe"), []byte("#!/bin/sh\n"), 0o755))

	found := []string{}
	files := 0
	opts := Options{MaxDepth: 8, MaxFiles: 1000, Timeout: time.Second, ProbeTimeout: time.Second}
	err := scanOne(context.Background(), root, opts,
		func(dir, source string) { found = append(found, dir) },
		func(model.DetectError) {}, &files)
	require.NoError(t, err)
	want := normalizeInternalPath(binDir)
	normalized := make([]string, 0, len(found))
	for _, item := range found {
		normalized = append(normalized, normalizeInternalPath(item))
	}
	require.Contains(t, normalized, want)
}
