// Package testutil builds cross-platform fake FFmpeg executables for tests.
package testutil

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

type FakeFFmpeg struct {
	Dir         string
	FFmpegPath  string
	FFprobePath string
	FFplayPath  string
}

const fakeSource = `package main

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

func main() {
	if s := os.Getenv("OMF_FAKE_GRANDCHILD_MS"); s != "" && os.Getenv("OMF_FAKE_CHILD") == "" {
		child := exec.Command(os.Args[0], os.Args[1:]...)
		child.Env = append(os.Environ(),
			"OMF_FAKE_CHILD=1",
			"OMF_FAKE_SLEEP_MS="+s,
			"OMF_FAKE_GRANDCHILD_MS=",
		)
		child.Stdout = os.Stdout
		child.Stderr = os.Stderr
		_ = child.Start()
		os.Exit(0)
	}
	name := strings.ToLower(filepath.Base(os.Args[0]))
	if ext := filepath.Ext(name); ext != "" {
		name = strings.TrimSuffix(name, ext)
	}
	if v := os.Getenv("OMF_FAKE_VERSION_" + strings.ToUpper(name)); v != "" {
		fmt.Printf("%s version %s\n", name, v)
	}

	args := os.Args[1:]
	hasHideBanner := false
	if len(args) > 0 && args[0] == "-hide_banner" {
		hasHideBanner = true
		args = args[1:]
	}
	arg := ""
	if len(args) > 0 {
		arg = args[0]
	}
	if os.Getenv("OMF_FAKE_ASSERT_HIDE_BANNER") == "1" {
		if arg == "-buildconf" && hasHideBanner {
			fmt.Fprintln(os.Stderr, "unexpected -hide_banner on -buildconf")
			os.Exit(99)
		}
		if arg != "" && arg != "-buildconf" && !hasHideBanner {
			fmt.Fprintf(os.Stderr, "missing -hide_banner on %s\n", arg)
			os.Exit(99)
		}
	}
	argEnv := ""
	switch arg {
	case "-L", "-license":
		argEnv = "OMF_FAKE_STDOUT_LICENSE"
	case "-version":
		argEnv = "OMF_FAKE_STDOUT_VERSION"
	case "-h":
		argEnv = "OMF_FAKE_STDOUT_HELP"
	case "-formats":
		argEnv = "OMF_FAKE_STDOUT_FORMATS"
	case "-muxers":
		argEnv = "OMF_FAKE_STDOUT_MUXERS"
	case "-demuxers":
		argEnv = "OMF_FAKE_STDOUT_DEMUXERS"
	case "-devices":
		argEnv = "OMF_FAKE_STDOUT_DEVICES"
	case "-decoders":
		argEnv = "OMF_FAKE_STDOUT_DECODERS"
	case "-encoders":
		argEnv = "OMF_FAKE_STDOUT_ENCODERS"
	case "-codecs":
		argEnv = "OMF_FAKE_STDOUT_CODECS"
	case "-filters":
		argEnv = "OMF_FAKE_STDOUT_FILTERS"
	case "-hwaccels":
		argEnv = "OMF_FAKE_STDOUT_HWACCELS"
	case "-protocols":
		argEnv = "OMF_FAKE_STDOUT_PROTOCOLS"
	case "-bsfs":
		argEnv = "OMF_FAKE_STDOUT_BSFS"
	case "-pix_fmts":
		argEnv = "OMF_FAKE_STDOUT_PIX_FMTS"
	case "-layouts":
		argEnv = "OMF_FAKE_STDOUT_LAYOUTS"
	case "-sample_fmts":
		argEnv = "OMF_FAKE_STDOUT_SAMPLE_FMTS"
	case "-buildconf":
		argEnv = "OMF_FAKE_STDOUT_BUILDCONF"
	}
	if arg == "-h" && len(args) > 1 {
		topicKey := "OMF_FAKE_STDOUT_HELP_" + strings.ToUpper(strings.NewReplacer("=", "_", "-", "_", ".", "_").Replace(args[1]))
		if s := os.Getenv(topicKey); s != "" {
			fmt.Print(s)
			argEnv = ""
		}
	}
	if argEnv != "" {
		if s := os.Getenv(argEnv); s != "" {
			fmt.Print(s)
		}
	}

	if s := os.Getenv("OMF_FAKE_STDOUT"); s != "" {
		fmt.Print(s)
	}
	if s := os.Getenv("OMF_FAKE_STDERR"); s != "" {
		fmt.Fprint(os.Stderr, s)
	}
	if s := os.Getenv("OMF_FAKE_BYTES"); s != "" {
		if n, err := strconv.Atoi(s); err == nil && n > 0 {
			fmt.Print(strings.Repeat("x", n))
		}
	}
	if s := os.Getenv("OMF_FAKE_ENV"); s != "" {
		fmt.Print(os.Getenv(s))
	}
	if s := os.Getenv("OMF_FAKE_SLEEP_MS"); s != "" {
		if n, err := strconv.Atoi(s); err == nil && n > 0 {
			time.Sleep(time.Duration(n) * time.Millisecond)
		}
	}
	if s := os.Getenv("OMF_FAKE_FAIL_ARGS"); s != "" {
		for candidate := range strings.SplitSeq(s, ",") {
			if strings.TrimSpace(candidate) == arg {
				os.Exit(3)
			}
		}
	}
	if s := os.Getenv("OMF_FAKE_FAIL_CONTAINS"); s != "" {
		joined := strings.Join(os.Args[1:], " ")
		for rule := range strings.SplitSeq(s, ";;") {
			needle, msg, hasMsg := strings.Cut(rule, "=")
			needle = strings.TrimSpace(needle)
			if needle == "" {
				continue
			}
			if strings.Contains(joined, needle) {
				if hasMsg && msg != "" {
					fmt.Fprintln(os.Stderr, msg)
				}
				os.Exit(1)
			}
		}
	}
	if s := os.Getenv("OMF_FAKE_EXIT"); s != "" {
		if n, err := strconv.Atoi(s); err == nil {
			os.Exit(n)
		}
	}
	if name == "ffplay" {
		if s := os.Getenv("OMF_FAKE_FFPLAY_STDERR"); s != "" {
			fmt.Fprintln(os.Stderr, s)
		}
		return
	}
	if name == "ffprobe" {
		if s := os.Getenv("OMF_FAKE_STDOUT_FFPROBE"); s != "" {
			fmt.Print(s)
			return
		}
		if len(args) > 0 {
			target := args[len(args)-1]
			if raw, err := os.ReadFile(target); err == nil && strings.HasPrefix(string(raw), "{") {
				fmt.Print(string(raw))
				return
			}
		}
		return
	}
	if name == "ffmpeg" && len(args) >= 3 {
		joined := strings.Join(args, " ")
		// Soft-subtitle SRT extraction probe (-f srt -)
		if strings.Contains(joined, "-f srt -") {
			fmt.Print("1\n00:00:00,000 --> 00:00:01,500\nOneMoreFFmpeg Preflight Subtitle\n")
			return
		}
		// Burn-in PSNR visual diff probe (-lavfi psnr)
		if strings.Contains(joined, "-lavfi psnr") {
			fmt.Fprintln(os.Stderr, "[Parsed_psnr_0 @ 0x0] PSNR y:32.10 u:40.20 v:40.20 average:34.50 min:30.00 max:38.00")
			return
		}
		// Audio volumedetect probe (-af volumedetect)
		if strings.Contains(joined, "volumedetect") {
			fmt.Fprintln(os.Stderr, "[Parsed_volumedetect_0 @ 0x0] n_samples: 19200")
			fmt.Fprintln(os.Stderr, "[Parsed_volumedetect_0 @ 0x0] mean_volume: -3.0 dB")
			fmt.Fprintln(os.Stderr, "[Parsed_volumedetect_0 @ 0x0] max_volume: -1.0 dB")
		}
		outPath := args[len(args)-1]
		if outPath != "-" && !strings.HasPrefix(outPath, "-") {
			fmtName := "mp4"
			var streams []string
			idx := 0
			for i := 0; i < len(args)-1; i++ {
				switch args[i] {
				case "-f":
					if i+1 < len(args)-1 {
						fmtName = args[i+1]
					}
				case "-c:v":
					if i+1 < len(args)-1 {
						streams = append(streams, fmt.Sprintf("{\"index\":%d,\"codec_type\":\"video\",\"codec_name\":%q,\"width\":256,\"height\":256,\"nb_read_frames\":\"10\"}", idx, fakeCodecFamily(args[i+1])))
						idx++
					}
				case "-c:a":
					if i+1 < len(args)-1 {
						streams = append(streams, fmt.Sprintf("{\"index\":%d,\"codec_type\":\"audio\",\"codec_name\":%q,\"sample_rate\":\"48000\",\"channels\":2,\"nb_read_frames\":\"10\"}", idx, fakeCodecFamily(args[i+1])))
						idx++
					}
				case "-c:s":
					if i+1 < len(args)-1 {
						streams = append(streams, fmt.Sprintf("{\"index\":%d,\"codec_type\":\"subtitle\",\"codec_name\":%q,\"nb_read_frames\":\"1\",\"nb_read_packets\":\"2\"}", idx, fakeCodecFamily(args[i+1])))
						idx++
					}
				}
			}
			if fmtName != "null" && len(streams) > 0 {
				payload := fmt.Sprintf("{\"streams\":[%s],\"format\":{\"format_name\":%q,\"nb_streams\":%d}}\n", strings.Join(streams, ","), fmtName, len(streams))
				_ = os.WriteFile(outPath, []byte(payload), 0o644)
			}
		}
	}
}

func fakeCodecFamily(enc string) string {
	switch enc {
	case "libx264", "h264_nvenc", "libopenh264":
		return "h264"
	case "libx265", "hevc_nvenc":
		return "hevc"
	case "libaom-av1", "libsvtav1", "av1_amf", "av1_nvenc":
		return "av1"
	case "libvvenc":
		return "vvc"
	case "libwebp", "libwebp_anim":
		return "webp"
	case "flv":
		return "flv1"
	case "srt":
		return "subrip"
	case "dvdsub":
		return "dvd_subtitle"
	case "dvbsub":
		return "dvb_subtitle"
	case "copy":
		return "hdmv_pgs_subtitle"
	default:
		return enc
	}
}
`

func NewFakeFFmpeg(t testing.TB) *FakeFFmpeg {
	return NewFakeFFmpegAt(t, "")
}

// NewFakeFFmpegAt places the fake trio in dir (created when needed). An empty
// dir uses a fresh temporary directory.
func NewFakeFFmpegAt(t testing.TB, dir string) *FakeFFmpeg {
	t.Helper()
	if _, err := exec.LookPath("go"); err != nil {
		t.Skip("go toolchain not found in PATH")
	}
	if dir == "" {
		dir = t.TempDir()
	} else if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatalf("create fake dir: %v", err)
	}
	buildDir := t.TempDir()
	src := filepath.Join(buildDir, "fake_main.go")
	if err := os.WriteFile(src, []byte(fakeSource), 0o644); err != nil {
		t.Fatalf("write fake source: %v", err)
	}
	ext := ""
	if runtime.GOOS == "windows" {
		ext = ".exe"
	}
	buildPath := filepath.Join(buildDir, "fake-ffmpeg"+ext)
	build := exec.Command("go", "build", "-o", buildPath, src)
	build.Dir = buildDir
	build.Env = buildEnv()
	if out, err := build.CombinedOutput(); err != nil {
		t.Fatalf("build fake ffmpeg: %v\n%s", err, string(out))
	}
	data, err := os.ReadFile(buildPath)
	if err != nil {
		t.Fatalf("read fake binary: %v", err)
	}
	paths := make([]string, 0, 3)
	for _, name := range []string{"ffmpeg", "ffprobe", "ffplay"} {
		path := filepath.Join(dir, name+ext)
		if err := os.WriteFile(path, data, 0o755); err != nil {
			t.Fatalf("write %s: %v", name, err)
		}
		paths = append(paths, path)
	}
	return &FakeFFmpeg{
		Dir:         dir,
		FFmpegPath:  paths[0],
		FFprobePath: paths[1],
		FFplayPath:  paths[2],
	}
}

func buildEnv() []string {
	env := os.Environ()
	out := make([]string, 0, len(env)+4)
	for _, pair := range env {
		key, _, _ := strings.Cut(pair, "=")
		switch strings.ToUpper(key) {
		case "GOOS", "GOARCH", "GOFLAGS", "CGO_ENABLED":
			continue
		}
		out = append(out, pair)
	}
	out = append(out,
		"GOOS="+runtime.GOOS,
		"GOARCH="+runtime.GOARCH,
		"CGO_ENABLED=0",
		"GO111MODULE=off",
	)
	return out
}

func (f *FakeFFmpeg) Env(stdout, stderr string, exitCode int) []string {
	return []string{
		"OMF_FAKE_STDOUT=" + stdout,
		"OMF_FAKE_STDERR=" + stderr,
		fmt.Sprintf("OMF_FAKE_EXIT=%d", exitCode),
	}
}

func (f *FakeFFmpeg) VersionEnv(ffmpeg, ffprobe, ffplay string) []string {
	return append(f.Env("", "", 0),
		"OMF_FAKE_VERSION_FFMPEG="+ffmpeg,
		"OMF_FAKE_VERSION_FFPROBE="+ffprobe,
		"OMF_FAKE_VERSION_FFPLAY="+ffplay,
	)
}

func (f *FakeFFmpeg) CapabilityEnv() []string {
	return append(f.Env("", "", 0),
		"OMF_FAKE_VERSION_FFMPEG=",
		"OMF_FAKE_VERSION_FFPROBE=",
		"OMF_FAKE_VERSION_FFPLAY=",
		"OMF_FAKE_STDOUT_VERSION=ffmpeg version n9.0.2\nconfiguration: --enable-gpl --enable-version3\n",
		"OMF_FAKE_STDOUT_LICENSE=GPL version 3 or later\nThis program is free software.\n",
		"OMF_FAKE_STDOUT_HELP=Universal media converter\nusage: ffmpeg [options] [[infile options] -i infile]... {[outfile options] outfile}...\n\nGlobal options (affect whole program instead of just one file):\n-v <loglevel>       set logging level\n-y                  overwrite output files\n\nPer-file options (input and output):\n-f <fmt>            force container format (auto-detected otherwise)\n\nVideo options:\n-b <bitrate>        video bitrate (please use -b:v)\n",
		"OMF_FAKE_STDOUT_HELP_LONG=Universal media converter\nusage: ffmpeg [options] [[infile options] -i infile]... {[outfile options] outfile}...\n\nGlobal options (affect whole program instead of just one file):\n-v <loglevel>       set logging level\n-y                  overwrite output files\n\nAdvanced Video options:\n-pix_fmt[:<stream_spec>] <format>  set pixel format\n-vframes <number>   set the number of video frames to output\n",
		"OMF_FAKE_STDOUT_HELP_FULL=Universal media converter\nusage: ffmpeg [options] [[infile options] -i infile]... {[outfile options] outfile}...\n\nGlobal options (affect whole program instead of just one file):\n-y                  overwrite output files\n\nAVCodecContext AVOptions:\n  -b                 <int64>      E..VA...... set bitrate (in bits/s) (default 200000)\n",
		"OMF_FAKE_STDOUT_FORMATS=Formats:\n D.. = Demuxing supported\n .E. = Muxing supported\n ..d = Is a device\n ---\n DE  mp4             MP4 (MPEG-4 Part 14)\n D d dshow           DirectShow capture\n",
		"OMF_FAKE_STDOUT_MUXERS=File formats:\n D. = Demuxing supported\n .E = Muxing supported\n --\n E mp4 MP4 (MPEG-4 Part 14)\n",
		"OMF_FAKE_STDOUT_DEMUXERS=File formats:\n D. = Demuxing supported\n .E = Muxing supported\n --\n D mov,mp4 QuickTime / MOV\n",
		"OMF_FAKE_STDOUT_DEVICES=Devices:\n D. = Demuxing supported\n .E = Muxing supported\n --\n D dshow DirectShow capture\n",
		"OMF_FAKE_STDOUT_DECODERS=Decoders:\n V..... = Video\n A..... = Audio\n ------\n V....D h264 H.264 / AVC\n A....D aac AAC (Advanced Audio Coding)\n",
		"OMF_FAKE_STDOUT_ENCODERS=Encoders:\n V..... = Video\n ------\n V....D libx264 H.264 encoder\n",
		"OMF_FAKE_STDOUT_CODECS=Codecs:\n D..... = Decoding supported\n .E.... = Encoding supported\n ------\n DEV.LS h264 H.264 / AVC / MPEG-4 AVC / MPEG-4 part 10\n",
		"OMF_FAKE_STDOUT_FILTERS=Filters:\n T.. = Timeline support\n ... scale V->V Scale the input video\n",
		"OMF_FAKE_STDOUT_HWACCELS=Hardware acceleration methods:\ncuda\nvulkan\n",
		"OMF_FAKE_STDOUT_PROTOCOLS=Supported file protocols:\nInput:\n  file\n  http\nOutput:\n  file\n  pipe\n",
		"OMF_FAKE_STDOUT_BSFS=Bitstream filters:\nh264_mp4toannexb\naac_adtstoasc\n",
		"OMF_FAKE_STDOUT_PIX_FMTS=Pixel formats:\nI.... = Supported Input  format for conversion\n.O... = Supported Output format for conversion\n..H.. = Hardware accelerated format\n...P. = Paletted format\n....B = Bitstream format\nFLAGS NAME            NB_COMPONENTS BITS_PER_PIXEL BIT_DEPTHS\n-----\nIO... yuv420p                3             12      8-8-8\n..H.. cuda                   0              0\n",
		"OMF_FAKE_STDOUT_LAYOUTS=Individual channels:\n NAME DESCRIPTION\n FL front left\n FR front right\n\nStandard channel layouts:\n NAME DECOMPOSITION\n stereo FL+FR\n",
		"OMF_FAKE_STDOUT_SAMPLE_FMTS=name depth\n u8 8\n s16 16\n",
		"OMF_FAKE_STDOUT_BUILDCONF=  configuration:\n    --enable-gpl\n    --enable-version3\n    --enable-cuda-nvcc\n",
		"OMF_FAKE_STDOUT_HELP_ENCODER_LIBX264=Encoder libx264 [libx264 H.264 / AVC]:\n    General capabilities: dr1 delay threads\n    Supported pixel formats: yuv420p nv12\nlibx264 AVOptions:\n  -preset            <string>     E..V....... Set the encoding preset (default \"medium\")\n  -crf               <float>      E..V....... Select the quality for constant quality mode (default -1)\n",
		"OMF_FAKE_STDOUT_HELP_ENCODER_LIBOPENH264=Encoder libopenh264 [OpenH264 H.264 / AVC]:\n    General capabilities: dr1 threads reorderedopaque\n    Supported pixel formats: yuv420p yuvj420p\nlibopenh264 AVOptions:\n  -rc_mode           <int>        E..V....... Select rate control mode (from -1 to 3) (default quality)\n     off             -1           E..V....... bit rate control off\n     quality         0            E..V....... quality mode\n     bitrate         1            E..V....... bitrate mode\n",
	)
}
