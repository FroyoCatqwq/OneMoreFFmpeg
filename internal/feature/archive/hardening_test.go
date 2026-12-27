package archive_test

import (
	"archive/zip"
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"

	apperrors "github.com/FroyoCatqwq/OneMoreFFmpeg/internal/core/errors"
	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/feature/archive"
)

// Malicious entry names must be rejected end-to-end for every archive format,
// not just by the unit-level path guard.
func TestExtractRejectsUnsafeEntryNames(t *testing.T) {
	names := []string{
		"ffmpeg.exe:evil",   // NTFS alternate data stream
		"ffmpeg.exe::$DATA", // NTFS ADS
		"NUL",               // reserved device name
		"bin/ffmpeg.",       // trailing dot alias
	}
	for _, name := range names {
		t.Run("zip/"+name, func(t *testing.T) {
			dir := t.TempDir()
			path := filepath.Join(dir, "a.zip")
			writeZip(t, path, map[string]string{name: "payload"})
			assertRejected(t, path, dir)
		})
		t.Run("tarxz/"+name, func(t *testing.T) {
			dir := t.TempDir()
			path := filepath.Join(dir, "a.tar.xz")
			writeTarXZ(t, path, map[string]string{name: "payload"})
			assertRejected(t, path, dir)
		})
	}
}

func assertRejected(t *testing.T, archivePath, dir string) {
	t.Helper()
	dest := filepath.Join(dir, "out")
	require.NoError(t, os.Mkdir(dest, 0o755))
	err := archive.Extract(t.Context(), archivePath, dest)
	require.Error(t, err)
	typed, ok := apperrors.As(err)
	require.True(t, ok)
	require.Equal(t, apperrors.E5002, typed.Code)
	entries, readErr := os.ReadDir(dest)
	require.NoError(t, readErr)
	require.Empty(t, entries, "nothing may be written when an entry is rejected")
}

func TestExtractZipRejectsDuplicateAndCaseCollidingEntries(t *testing.T) {
	cases := []struct {
		name  string
		paths []string
	}{
		{"exact duplicate", []string{"bin/ffmpeg", "bin/ffmpeg"}},
		{"case collision", []string{"bin/ffmpeg.exe", "bin/FFMPEG.EXE"}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			zipPath := filepath.Join(dir, "dup.zip")
			f, err := os.Create(zipPath)
			require.NoError(t, err)
			zw := zip.NewWriter(f)
			for i, p := range tc.paths {
				w, werr := zw.Create(p)
				require.NoError(t, werr)
				_, werr = fmt.Fprintf(w, "payload-%d", i)
				require.NoError(t, werr)
			}
			require.NoError(t, zw.Close())
			require.NoError(t, f.Close())

			assertRejected(t, zipPath, dir)
		})
	}
}

func TestExtractZipConcurrentStressAndMonotonicProgress(t *testing.T) {
	dir := t.TempDir()
	zipPath := filepath.Join(dir, "stress.zip")
	f, err := os.Create(zipPath)
	require.NoError(t, err)
	zw := zip.NewWriter(f)

	const fileCount = 32
	expected := make(map[string][]byte, fileCount)
	for i := range fileCount {
		rel := fmt.Sprintf("sub/file-%02d.bin", i)
		payload := bytes.Repeat([]byte{byte('a' + (i % 26))}, 32*1024+i*137)
		expected[rel] = payload
		w, werr := zw.Create(rel)
		require.NoError(t, werr)
		_, werr = w.Write(payload)
		require.NoError(t, werr)
	}
	require.NoError(t, zw.Close())
	require.NoError(t, f.Close())

	dest := filepath.Join(dir, "out")
	require.NoError(t, os.Mkdir(dest, 0o755))

	var lastDone int64
	var calls int
	err = archive.ExtractWithProgress(t.Context(), zipPath, dest, func(done, total int64) {
		require.GreaterOrEqual(t, done, lastDone, "progress must be strictly monotonic under concurrency")
		require.Positive(t, total)
		lastDone = done
		calls++
	})
	require.NoError(t, err)
	require.Positive(t, calls)

	for rel, want := range expected {
		got, rerr := os.ReadFile(filepath.Join(dest, filepath.FromSlash(rel)))
		require.NoError(t, rerr)
		require.Equal(t, want, got)
	}
}
