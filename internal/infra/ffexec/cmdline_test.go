package ffexec

import (
	"context"
	"os"
	"path/filepath"
	"runtime"
	"sync"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestFormatCommandPOSIX(t *testing.T) {
	require.Equal(t, "/usr/bin/ffmpeg -hide_banner -encoders",
		formatCommandFor("linux", "/usr/bin/ffmpeg", []string{"-hide_banner", "-encoders"}))
	require.Equal(t, "'/opt/my ffmpeg/ffmpeg' -h encoder=libx264",
		formatCommandFor("linux", "/opt/my ffmpeg/ffmpeg", []string{"-h", "encoder=libx264"}))
	require.Equal(t, `ffmpeg 'it'\''s' ''`,
		formatCommandFor("linux", "ffmpeg", []string{"it's", ""}))
	require.Equal(t, "ffmpeg '$HOME' 'a;b'",
		formatCommandFor("linux", "ffmpeg", []string{"$HOME", "a;b"}))
}

func TestFormatCommandWindows(t *testing.T) {
	require.Equal(t, `C:\ffmpeg\bin\ffmpeg.exe -version`,
		formatCommandFor("windows", `C:\ffmpeg\bin\ffmpeg.exe`, []string{"-version"}))
	require.Equal(t, `"C:\Program Files\ffmpeg\bin\ffmpeg.exe" -L`,
		formatCommandFor("windows", `C:\Program Files\ffmpeg\bin\ffmpeg.exe`, []string{"-L"}))
	require.Equal(t, `ffmpeg "a \"b\"" "" "C:\dir with space\\"`,
		formatCommandFor("windows", "ffmpeg", []string{`a "b"`, "", `C:\dir with space\`}))
}

func TestRunnerReportsCommandBeforeStart(t *testing.T) {
	exe, err := os.Executable()
	require.NoError(t, err)
	var mu sync.Mutex
	var got []string
	ctx := WithCommandReporter(t.Context(), func(executable string, args []string) {
		mu.Lock()
		defer mu.Unlock()
		got = append(got, FormatCommand(executable, args))
	})
	// The test binary itself is a convenient always-present executable; a
	// non-matching -test.run makes it exit quickly.
	_, _ = Runner{}.Run(ctx, exe, "-test.run=^$")
	mu.Lock()
	defer mu.Unlock()
	require.Len(t, got, 1)
	require.Contains(t, got[0], filepath.Base(exe))
	require.Contains(t, got[0], "-test.run=^$")
	if runtime.GOOS != "windows" {
		require.Contains(t, got[0], "'-test.run=^$'")
	}
}

func TestWithCommandReporterNilIsNoop(t *testing.T) {
	ctx := WithCommandReporter(context.Background(), nil)
	require.Nil(t, commandReporterFrom(ctx))
}
