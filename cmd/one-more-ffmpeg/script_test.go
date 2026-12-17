package main

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/rogpeppe/go-internal/testscript"

	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/cli"
	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/core/buildinfo"
	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/testutil"
)

func runCLIForScript() {
	// testscript isolates HOME/USERPROFILE but not LOCALAPPDATA, which
	// paths.DataRoot prefers on Windows. Redirect it into the script's
	// work directory so scripts never read/write the host's registry.
	if work := os.Getenv("WORK"); work != "" {
		_ = os.Setenv("LOCALAPPDATA", filepath.Join(work, "appdata"))
	}
	code := cli.Run(context.Background(), cli.RunOptions{
		Args:   os.Args, // includes argv[0], matching main.go
		Stdout: os.Stdout,
		Stderr: os.Stderr,
		Version: buildinfo.Info{
			Version: "test", GoVersion: "go1.27", OS: "test", Arch: "test",
		},
	})
	os.Exit(code)
}

// TestMain registers both `omf` and `one-more-ffmpeg` commands for txtar/txt
// CLI scripts. Each script runs in an isolated work directory, exercising the
// real CLI code path through cli.Run (the same entry point as main).
func TestMain(m *testing.M) {
	testscript.Main(m, map[string]func(){
		"omf":             runCLIForScript,
		"one-more-ffmpeg": runCLIForScript,
	})
}

func setupIsolatedScriptEnv(env *testscript.Env) error {
	// Isolate GOCOVERDIR per parallel testscript subtest so concurrent
	// child processes on Windows do not race when emitting covmeta.*
	// and print coverage errors to stderr (which breaks `! stderr .`).
	if env.Getenv("GOCOVERDIR") != "" {
		coverDir := filepath.Join(env.WorkDir, ".gocover")
		if err := os.MkdirAll(coverDir, 0o755); err != nil {
			return err
		}
		env.Setenv("GOCOVERDIR", coverDir)
	}
	return nil
}

func TestCLIScripts(t *testing.T) {
	testscript.Run(t, testscript.Params{
		Dir:   "testdata",
		Setup: setupIsolatedScriptEnv,
	})
}

// TestE2EScripts runs black-box testscript scenarios under test/e2e/testdata/
// with an isolated fake FFmpeg trio pre-wired on PATH.
func TestE2EScripts(t *testing.T) {
	fake := testutil.NewFakeFFmpeg(t)
	testscript.Run(t, testscript.Params{
		Dir: filepath.Join("..", "..", "test", "e2e", "testdata"),
		Setup: func(env *testscript.Env) error {
			if err := setupIsolatedScriptEnv(env); err != nil {
				return err
			}
			homeDir := filepath.Join(env.WorkDir, "omf-home")
			if err := os.MkdirAll(homeDir, 0o755); err != nil {
				return err
			}
			env.Setenv("ONE_MORE_FFMPEG_HOME", homeDir)
			env.Setenv("FAKE_FFMPEG_DIR", fake.Dir)
			env.Setenv("PATH", fake.Dir+string(os.PathListSeparator)+env.Getenv("PATH"))
			env.Setenv("OMF_FAKE_ASSERT_HIDE_BANNER", "1")
			env.Setenv("OMF_FAKE_VERSION_FFMPEG", "8.0-testscript")
			env.Setenv("OMF_FAKE_VERSION_FFPROBE", "8.0-testscript")
			env.Setenv("OMF_FAKE_VERSION_FFPLAY", "8.0-testscript")
			env.Setenv("OMF_FAKE_STDOUT_FORMATS", "File formats:\n D. = Demuxing supported\n .E = Muxing supported\n --\n  E matroska        Matroska\n D  matroska,webm   Matroska / WebM\n DE image2          image2 sequence\n DE mp4             MP4 (MPEG-4 Part 14)\n DE mpegts          MPEG-TS (MPEG-2 Transport Stream)\n")
			env.Setenv("OMF_FAKE_STDOUT_FILTERS", "Filters:\n  T.. = Timeline support\n  .S. = Slice threading\n  ..C = Command support\n --\n TSC scale            V->V       Scale the input video size.\n T.. yadif            V->V       Deinterlace the input image.\n ..C volume           A->A       Change input volume.\n")
			env.Setenv("OMF_FAKE_STDOUT_PIX_FMTS", "Pixel formats:\nI.... = Supported Input  format for conversion\n.O... = Supported Output format for conversion\n..H.. = Hardware accelerated format\nFLAGS NAME            NB_COMPONENTS BITS_PER_PIXEL BIT_DEPTHS\n-----\nIO... yuv420p                3             12      8-8-8\nIO... yuv420p10le            3             15      10-10-10\n..H.. cuda                   0              0      0\n")
			env.Setenv("OMF_FAKE_STDOUT_HWACCELS", "Hardware acceleration methods:\ncuda\nvulkan\n")
			return nil
		},
	})
}
