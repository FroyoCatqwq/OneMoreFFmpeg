package preflight_test

import (
	"context"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/rogpeppe/go-internal/testscript"

	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/core/model"
	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/feature/preflight"
	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/testutil"
)

func TestMain(m *testing.M) {
	testscript.Main(m, map[string]func(){
		"preflight-run": runPreflightCommand,
	})
}

func runPreflightCommand() {
	fs := flag.NewFlagSet("preflight-run", flag.ContinueOnError)
	codec := fs.String("codec", "", "single encoder")
	codecs := fs.String("codecs", "", "comma-separated encoders")
	format := fs.String("format", "", "output format")
	cacheDir := fs.String("cache-dir", "", "cache directory")
	noCache := fs.Bool("no-cache", false, "disable cache")
	if err := fs.Parse(os.Args[1:]); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(2)
	}

	var codecList []string
	if strings.TrimSpace(*codecs) != "" {
		for part := range strings.SplitSeq(*codecs, ",") {
			if p := strings.TrimSpace(part); p != "" {
				codecList = append(codecList, p)
			}
		}
	}

	opts := preflight.Options{
		Installation: model.Installation{
			ID:                  "inst-preflight-script",
			Fingerprint:         strings.Repeat("b", 64),
			VersionStdoutSHA256: strings.Repeat("c", 64),
			RootDir:             os.Getenv("FAKE_FFMPEG_DIR"),
			FFmpeg:              os.Getenv("FAKE_FFMPEG_BIN"),
			FFprobe:             os.Getenv("FAKE_FFPROBE_BIN"),
			FFplay:              os.Getenv("FAKE_FFPLAY_BIN"),
		},
		Codec:       *codec,
		Codecs:      codecList,
		Format:      *format,
		CacheDir:    *cacheDir,
		NoCache:     *noCache,
		MaxParallel: 2,
		Timeout:     5 * time.Second,
		HardwareOverride: &model.HardwareData{
			Schema: model.HardwareSchema,
		},
	}

	if err := preflight.ValidateOptions(opts); err != nil {
		fmt.Fprintln(os.Stderr, err.Error())
		os.Exit(2)
	}
	res, err := preflight.New().Run(context.Background(), opts)
	if err != nil {
		fmt.Fprintln(os.Stderr, err.Error())
		os.Exit(1)
	}
	fmt.Printf("scope=%s cache_hit=%t total=%d supported=%d failed=%d\n",
		res.Scope, res.CacheHit, res.Summary.Total, res.Summary.Supported, res.Summary.DeclaredButFailed)
	for _, c := range res.Checks {
		fmt.Printf("check %s=%s\n", c.Name, c.Status)
	}
	for _, fp := range res.FormatProbes {
		fmt.Printf("format %s:%s=%s\n", fp.Format, strings.Join(fp.Encoders, "+"), fp.Status)
	}
}

func TestPreflightTestscripts(t *testing.T) {
	fake := testutil.NewFakeFFmpeg(t)
	testscript.Run(t, testscript.Params{
		Dir: "testdata",
		Setup: func(env *testscript.Env) error {
			if env.Getenv("GOCOVERDIR") != "" {
				coverDir := filepath.Join(env.WorkDir, ".gocover")
				if err := os.MkdirAll(coverDir, 0o755); err != nil {
					return err
				}
				env.Setenv("GOCOVERDIR", coverDir)
			}
			env.Setenv("FAKE_FFMPEG_DIR", fake.Dir)
			env.Setenv("FAKE_FFMPEG_BIN", fake.FFmpegPath)
			env.Setenv("FAKE_FFPROBE_BIN", fake.FFprobePath)
			env.Setenv("FAKE_FFPLAY_BIN", fake.FFplayPath)
			env.Setenv("OMF_FAKE_STDOUT_ENCODERS", "Encoders:\n V..... = Video\n A..... = Audio\n ------\n VFS..D libx264              libx264 H.264 / AVC (codec h264)\n A....D aac                  AAC (Advanced Audio Coding)\n")
			env.Setenv("OMF_FAKE_STDOUT_FORMATS", "File formats:\n D. = Demuxing supported\n .E = Muxing supported\n --\n  E mp4             MP4 (MPEG-4 Part 14)\n")
			env.Setenv("OMF_FAKE_STDOUT_MUXERS", "File formats:\n .E = Muxing supported\n --\n  E mp4             MP4 (MPEG-4 Part 14)\n")
			return nil
		},
	})
}
