package capabilities_test

import (
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/rogpeppe/go-internal/testscript"

	"github.com/FroyoCatqwq/OneMoreFFmpeg/internal/core/model"
	appcaps "github.com/FroyoCatqwq/OneMoreFFmpeg/internal/feature/capabilities"
)

func TestMain(m *testing.M) {
	testscript.Main(m, map[string]func(){
		"cap-list": runCapListCommand,
	})
}

func runCapListCommand() {
	fs := flag.NewFlagSet("cap-list", flag.ContinueOnError)
	kind := fs.String("kind", "formats", "capability kind")
	match := fs.String("match", "", "match filter")
	flagsFilter := fs.String("flags", "", "flags filter")
	if err := fs.Parse(os.Args[1:]); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(2)
	}
	if err := appcaps.ValidateFlagsFilter(*kind, *flagsFilter); err != nil {
		fmt.Fprintln(os.Stderr, err.Error())
		os.Exit(2)
	}
	filtered := appcaps.FilterList(fixtureCapabilityList(*kind), *match, *flagsFilter)
	names := make([]string, 0, len(filtered.Entries))
	for _, e := range filtered.Entries {
		names = append(names, e.Name)
	}
	fmt.Printf("kind=%s count=%d entries=%s\n", filtered.Kind, len(filtered.Entries), strings.Join(names, ","))
	for _, h := range filtered.MatchHints {
		fmt.Printf("hint=%s\n", h)
	}
}

func fixtureCapabilityList(kind string) model.CapabilityListData {
	canonical, ok := appcaps.ResolveCapabilityKind(kind)
	if ok {
		kind = canonical
	}
	base := model.CapabilityListData{
		Schema:         model.CapabilityListSchema,
		InstallationID: "inst-script",
		Fingerprint:    strings.Repeat("a", 64),
		Kind:           kind,
	}
	switch kind {
	case "formats", "muxers", "demuxers":
		base.Entries = []model.CapabilityEntry{
			{Name: "apng", Flags: "Demuxing supported, Muxing supported", Description: "Animated PNG"},
			{Name: "asf", Flags: "Demuxing supported, Muxing supported", Description: "ASF"},
			{Name: "image2", Flags: "Demuxing supported, Muxing supported", Description: "image2 sequence"},
			{Name: "image2pipe", Flags: "Demuxing supported, Muxing supported", Description: "piped image2 sequence"},
			{Name: "jpeg_pipe", Flags: "Demuxing supported", Description: "piped jpeg sequence"},
			{Name: "jpegxl_anim", Flags: "Demuxing supported", Description: "Animated JPEG XL"},
			{Name: "jpegxl_pipe", Flags: "Demuxing supported", Description: "piped jpegxl sequence"},
			{Name: "matroska", Flags: "Muxing supported", Description: "Matroska"},
			{Name: "matroska,webm", Flags: "Demuxing supported", Description: "Matroska / WebM"},
			{Name: "mjpeg", Flags: "Demuxing supported, Muxing supported", Description: "raw MJPEG video"},
			{Name: "mp4", Flags: "Muxing supported", Description: "MP4"},
			{Name: "mpegts", Flags: "Demuxing supported, Muxing supported", Description: "MPEG-TS"},
			{Name: "png_pipe", Flags: "Demuxing supported", Description: "piped png sequence"},
			{Name: "rm", Flags: "Demuxing supported, Muxing supported", Description: "RealMedia"},
			{Name: "sup", Flags: "Demuxing supported, Muxing supported", Description: "raw HDMV PGS subtitles"},
			{Name: "webvtt", Flags: "Demuxing supported, Muxing supported", Description: "WebVTT subtitle"},
			{Name: "yuv4mpegpipe", Flags: "Demuxing supported, Muxing supported", Description: "YUV4MPEG pipe"},
		}
	case "filters":
		base.Entries = []model.CapabilityEntry{
			{Name: "scale", Flags: "Timeline support, Slice threading, Command support", Description: "(Video -> Video) Scale input video"},
			{Name: "yadif", Flags: "Timeline support", Description: "(Video -> Video) Deinterlace video"},
			{Name: "volume", Flags: "Command support", Description: "(Audio -> Audio) Change audio volume"},
			{Name: "testsrc2", Flags: "Timeline support", Description: "(Source -> Video) Generate test pattern"},
		}
	case "pixel_formats":
		base.Entries = []model.CapabilityEntry{
			{Name: "yuv420p", Flags: "Supported input, Supported output", Description: "3 12 8-8-8"},
			{Name: "yuv420p10le", Flags: "Supported input, Supported output", Description: "3 15 10-10-10"},
			{Name: "cuda", Flags: "Hardware accelerated", Description: "0 0 0"},
		}
	case "encoders":
		base.Entries = []model.CapabilityEntry{
			{Name: "libx264", Flags: "Video, Frame-level multithreading, Direct rendering", Description: "H.264 encoder"},
			{Name: "aac", Flags: "Audio, Direct rendering", Description: "AAC encoder"},
			{Name: "vorbis", Flags: "Audio, Experimental, Direct rendering", Description: "Vorbis encoder"},
		}
	}
	return base
}

func TestCapabilitiesTestscripts(t *testing.T) {
	testscript.Run(t, testscript.Params{
		Dir: filepath.Join("testdata", "scripts"),
		Setup: func(env *testscript.Env) error {
			if env.Getenv("GOCOVERDIR") != "" {
				coverDir := filepath.Join(env.WorkDir, ".gocover")
				if err := os.MkdirAll(coverDir, 0o755); err != nil {
					return err
				}
				env.Setenv("GOCOVERDIR", coverDir)
			}
			return nil
		},
	})
}
