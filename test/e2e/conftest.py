from __future__ import annotations

import asyncio
import json
import os
import shutil
import subprocess
from dataclasses import dataclass
from pathlib import Path

import anyio
import pytest

ROOT = Path(__file__).resolve().parents[2]
FAKE_GO = r'''package main
import (
    "fmt"
    "os"
    "path/filepath"
    "strings"
)
func main() {
    name := strings.TrimSuffix(strings.ToLower(filepath.Base(os.Args[0])), filepath.Ext(os.Args[0]))
    args := os.Args[1:]
    hasHideBanner := false
    if len(args) > 0 && args[0] == "-hide_banner" {
        hasHideBanner = true
        args = args[1:]
    }
    arg := ""
    if len(args) > 0 { arg = args[0] }
    if arg == "-buildconf" && hasHideBanner {
        fmt.Fprintln(os.Stderr, "unexpected -hide_banner on -buildconf")
        os.Exit(99)
    }
    if arg != "" && arg != "-buildconf" && !hasHideBanner {
        fmt.Fprintf(os.Stderr, "missing -hide_banner on %s\n", arg)
        os.Exit(99)
    }
    switch arg {
    case "-version":
        fmt.Printf("%s version 9.9.9\nconfiguration: --enable-gpl\n", name)
    case "-L", "-license":
        fmt.Println("GPL version 3 or later")
    case "-h":
        topic := ""
        if len(args) > 1 { topic = args[1] }
        switch topic {
        case "encoder=libx264":
            fmt.Println("Encoder libx264 [libx264 H.264 / AVC]:\n    General capabilities: dr1 delay\nlibx264 AVOptions:\n  -preset            <string>     E..V....... Set the encoding preset\n  -crf               <float>      E..V.....T. Select the quality for constant quality mode")
        case "decoder=wmv3":
            fmt.Println("Decoder wmv3 [Windows Media Video 9]:\n    General capabilities: dr1 delay")
        case "filter=yadif":
            fmt.Println("Filter yadif\n  Deinterlace the input image.\nyadif AVOptions:\n  mode               <int>        ..FV....... set the interlacing mode (from 0 to 3) (default send_frame)\n     send_frame       0            ..FV....... send one frame for each frame")
        case "filter=crop":
            fmt.Println("Filter crop\n  Crop the input video.\ncrop AVOptions:\n  out_w              <string>     ..FV.....T. set the width crop area expression (default \"iw\")\n  w                  <string>     ..FV.....T. set the width crop area expression (default \"iw\")\n  out_h              <string>     ..FV.....T. set the height crop area expression (default \"ih\")\n  h                  <string>     ..FV.....T. set the height crop area expression (default \"ih\")")
        case "filter=fps":
            fmt.Println("Filter fps\n  Force constant framerate.\nfps AVOptions:\n  fps                <string>     ..FV....... A string describing desired output framerate (default \"25\")\n  round              <int>        ..FV....... set rounding method for timestamps (from 0 to 5) (default near)\n     down             2            ..FV....... round towards -infty")
        case "filter=round":
            fmt.Println("Unknown filter 'round'.")
        case "bsf=h264_mp4toannexb":
            fmt.Println("Bit stream filter h264_mp4toannexb")
        case "muxer=mp4":
            fmt.Println("Muxer mp4 [MP4 (MPEG-4 Part 14)]:\n    Common extensions: mp4.\n    Mime type: video/mp4.\n    Default video codec: h264.\n    Default audio codec: aac.\nmov/mp4 muxer AVOptions:\n  -brand             <string>     E.......... Override major brand")
        case "muxer=image2":
            fmt.Println("Muxer image2 [image2 sequence]:\n    Common extensions: bmp,jpg,jpeg,png,tiff.\n    Default video codec: mjpeg.")
        case "muxer=webp":
            fmt.Println("Muxer webp [WebP]:\n    Common extensions: webp.\n    Default video codec: webp.")
        case "muxer=mp3":
            fmt.Println("Muxer mp3 [MP3 (MPEG audio layer 3)]:\n    Common extensions: mp3.\n    Mime type: audio/mpeg.\n    Default video codec: png.\n    Default audio codec: mp3.")
        case "muxer=srt":
            fmt.Println("Muxer srt [SubRip subtitle]:\n    Common extensions: srt.\n    Mime type: application/x-subrip.\n    Default subtitle codec: subrip.")
        case "demuxer=mp4":
            fmt.Println("Demuxer mov,mp4 [QuickTime / MOV]:\n    Common extensions: mov,mp4.\nmov,mp4 AVOptions:\n  -ignore_editlist   <boolean>    .D.V....... Ignore the edit list atom")
        case "muxer=missing", "demuxer=missing":
            fmt.Println("Unknown format 'missing'.")
        case "long":
            fmt.Println("ffmpeg version 9.9.9\nGlobal options:\n-y                  overwrite output files\nPer-stream options:\n-c[:<stream_spec>] <codec>  select encoder/decoder ('copy' to copy stream without reencoding)\nVideo options:\n-vf <filter_graph>  alias for -filter:v (apply filters to video streams)\n-b <bitrate>        video bitrate (please use -b:v)\nAudio options:\n-ac[:<stream_spec>] <channels>  set number of audio channels")
        default:
            fmt.Println("ffmpeg version 9.9.9\nGlobal options:\n-y                  overwrite output files\nPer-stream options:\n-c[:<stream_spec>] <codec>  select encoder/decoder ('copy' to copy stream without reencoding)\nVideo options:\n-vf <filter_graph>  alias for -filter:v (apply filters to video streams)\n-b <bitrate>        video bitrate (please use -b:v)\nAudio options:\n-ac[:<stream_spec>] <channels>  set number of audio channels\nAVCodecContext AVOptions:\n  -b                 <int64>      E..VA...... set bitrate (in bits/s) (from 0 to I64_MAX) (default 200000)\n  -bufsize           <int>        E..VA...... set ratecontrol buffer size (in bits) (from INT_MIN to INT_MAX) (default 0)\nAVFormatContext AVOptions:\n  -probesize         <int64>      .D......... set probing size (from 32 to I64_MAX) (default 5000000)\nlibx264 AVOptions:\n  -preset            <string>     E..V....... Set the encoding preset\n  -crf               <float>      E..V.....T. Select the quality for constant quality mode\nbandpass AVOptions:\n  b                  <int>        ..F.A...... set the block size (default 0)\navectorscope AVOptions:\n  ac                 <int>        ..FV.....T. set alpha contrast (default 255)")
        }
    case "-decoders":
        fmt.Println("decoders:\n V..... = Video\n ------\n V....D h264 H.264 / AVC")
    case "-encoders":
        fmt.Println("encoders:\n V..... = Video\n ------\n V....D h264 H.264 / AVC\n V..... libx264 libx264 H.264 (codec h264)\n V..... libx265 libx265 HEVC (codec hevc)\n V..... libsvtav1 SVT-AV1 (codec av1)\n V..... h261 H.261\n V..... mpeg1video MPEG-1 video\n V..... h264_nvenc NVIDIA NVENC H.264 (codec h264)\n V..... av1_amf AMD AMF AV1 (codec av1)\n V..... flv FLV1 (codec flv1)\n V..... mjpeg MJPEG (Motion JPEG)\n V..... png PNG (Portable Network Graphics) image\n V..... libwebp libwebp WebP image (codec webp)\n A..... aac AAC\n S..... mov_text 3GPP Timed Text subtitle\n S..... dvdsub DVD subtitles")
    case "-codecs":
        fmt.Println("Codecs:\n D..... = Decoding supported\n ------\n DEV.LS h264 H.264 / AVC")
    case "-formats":
        fmt.Println("Formats:\n D.. = Demuxing supported\n .E. = Muxing supported\n ..d = Is a device\n ---\n DE  mp4             MP4 (MPEG-4 Part 14)\n D d dshow           DirectShow capture")
    case "-muxers", "-demuxers", "-devices":
        fmt.Printf("%s:\n D. = Demuxing supported\n .E = Muxing supported\n --\n E mp4 MP4 (MPEG-4 Part 14)\n E image2 image2 sequence\n E webp WebP\n E mp3 MP3\n E srt SubRip subtitle\n", strings.TrimPrefix(arg, "-"))
    case "-filters":
        fmt.Println("Filters:\n T.. = Timeline support\n ... scale V->V Scale the input video\n ... noise V->V Add noise\n ... blackdetect V->V Detect video intervals that are black\n ... volumedetect A->A Detect audio volume\n ... overlay VV->V Overlay a video source on top of the input\n ... subtitles V->V Render text subtitles onto input video\n ... ass V->V Render ASS subtitles onto input video\n ... psnr VV->V Calculate PSNR")
    case "-hwaccels":
        fmt.Println("Hardware acceleration methods:\ncuda\nvulkan")
    case "-protocols":
        fmt.Println("Supported file protocols:\nInput:\n  file\nOutput:\n  file")
    case "-bsfs":
        fmt.Println("Bitstream filters:\nh264_mp4toannexb")
    case "-pix_fmts":
        fmt.Println("Pixel formats:\nFLAGS NAME NB_COMPONENTS BITS_PER_PIXEL BIT_DEPTHS\n-----\nIO... yuv420p 3 12 8-8-8")
    case "-layouts":
        fmt.Println("Individual channels:\nNAME DESCRIPTION\nFL front left\n\nStandard channel layouts:\nNAME DECOMPOSITION\nmono FC\nstereo FL+FR")
    case "-sample_fmts":
        fmt.Println("name depth\n u8 8\n s16 16")
    case "-buildconf":
        fmt.Println("  configuration:\n    --pkg-config=pkg-config --cross-prefix=x86_64-ffbuild-linux-gnu-\n    --enable-gpl\n    --enable-cuda-nvcc\n    --extra-libs='-lgomp -ldl'")
    default:
        if rules := os.Getenv("OMF_FAKE_FAIL_CONTAINS"); rules != "" {
            joined := strings.Join(os.Args[1:], " ")
            for _, rule := range strings.Split(rules, ";;") {
                needle, msg, _ := strings.Cut(rule, "=")
                needle = strings.TrimSpace(needle)
                if needle != "" && strings.Contains(joined, needle) {
                    if msg != "" {
                        fmt.Fprintln(os.Stderr, msg)
                    }
                    os.Exit(1)
                }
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
                if raw, err := os.ReadFile(args[len(args)-1]); err == nil && strings.HasPrefix(string(raw), "{") {
                    fmt.Print(string(raw))
                    return
                }
            }
            return
        }
        if name == "ffmpeg" && len(args) >= 3 {
            joined := strings.Join(args, " ")
            if strings.Contains(joined, "-f srt -") {
                fmt.Print("1\n00:00:00,000 --> 00:00:01,500\nOneMoreFFmpeg Preflight Subtitle\n")
                return
            }
            if strings.Contains(joined, "-lavfi psnr") {
                fmt.Fprintln(os.Stderr, "[Parsed_psnr_0 @ 0x0] PSNR y:32.10 u:40.20 v:40.20 average:34.50 min:30.00 max:38.00")
                return
            }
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
                        if i+1 < len(args)-1 { fmtName = args[i+1] }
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
                            streams = append(streams, fmt.Sprintf("{\"index\":%d,\"codec_type\":\"subtitle\",\"codec_name\":%q,\"nb_read_frames\":\"10\"}", idx, fakeCodecFamily(args[i+1])))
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
        fmt.Printf("%s %s\n", name, arg)
    }
}
func fakeCodecFamily(enc string) string {
    switch enc {
    case "libx264", "h264_nvenc", "libopenh264": return "h264"
    case "libx265", "hevc_nvenc": return "hevc"
    case "libaom-av1", "libsvtav1", "av1_amf", "av1_nvenc": return "av1"
    case "libvvenc": return "vvc"
    case "libwebp", "libwebp_anim": return "webp"
    case "flv": return "flv1"
    case "srt": return "subrip"
    case "dvdsub": return "dvd_subtitle"
    case "dvbsub": return "dvb_subtitle"
    case "copy": return "hdmv_pgs_subtitle"
    default: return enc
    }
}
'''


def pytest_configure(config):
    config.addinivalue_line("markers", "e2e: end-to-end CLI tests")


@dataclass
class CLIResult:
    returncode: int
    stdout: str
    stderr: str

    def json(self):
        return json.loads(self.stdout)

    def data(self):
        return self.json()["data"]


async def _run(binary: Path, args: tuple[str, ...], env: dict[str, str], timeout: int) -> CLIResult:
    process = await asyncio.create_subprocess_exec(
        str(binary), *args,
        stdout=asyncio.subprocess.PIPE,
        stderr=asyncio.subprocess.PIPE,
        env=env,
    )
    try:
        stdout, stderr = await asyncio.wait_for(process.communicate(), timeout=timeout)
    except asyncio.TimeoutError:
        process.kill()
        await process.communicate()
        raise AssertionError(f"CLI timed out: {args}")
    return CLIResult(process.returncode, stdout.decode("utf-8", "replace"), stderr.decode("utf-8", "replace"))


@pytest.fixture(scope="session")
def binary() -> Path:
    value = os.environ.get("OMF_BINARY")
    if value:
        path = Path(value).resolve()
    elif os.name == "nt":
        path = ROOT / "dist" / "one-more-ffmpeg-windows-amd64.exe"
    else:
        path = ROOT / "dist" / "one-more-ffmpeg-linux-amd64"
    assert path.exists(), f"build the CLI first: {path}"
    return path


@pytest.fixture
def cli(binary: Path, tmp_path: Path):
    home = tmp_path / "data-root"
    home.mkdir()

    def base_env() -> dict[str, str]:
        env = dict(os.environ)
        env["ONE_MORE_FFMPEG_HOME"] = str(home)
        env.pop("OMF_FAKE_EXIT", None)
        return env

    class Runner:
        data_root = home

        def env(self, **extra: str) -> dict[str, str]:
            env = base_env()
            env.update(extra)
            return env

        def run(self, *args: str, env: dict[str, str] | None = None, timeout: int = 40) -> CLIResult:
            return asyncio.run(_run(binary, args, env or base_env(), timeout))

        async def arun(self, *args: str, env: dict[str, str] | None = None, timeout: int = 40) -> CLIResult:
            return await _run(binary, args, env or base_env(), timeout)

        async def arun_many(
            self,
            invocations: list[tuple[str, ...]],
            *,
            env: dict[str, str] | None = None,
            timeout: int = 40,
            max_concurrency: int = 4,
        ) -> list[CLIResult]:
            """Run multiple CLI invocations concurrently using AnyIO structured concurrency."""
            results: list[CLIResult | None] = [None] * len(invocations)
            limiter = anyio.CapacityLimiter(max(1, max_concurrency))
            effective_env = env or base_env()

            async def _worker(idx: int, cmd_args: tuple[str, ...]) -> None:
                async with limiter:
                    results[idx] = await _run(binary, cmd_args, effective_env, timeout)

            async with anyio.create_task_group() as tg:
                for idx, cmd_args in enumerate(invocations):
                    tg.start_soon(_worker, idx, cmd_args)
            return [r for r in results if r is not None]

    return Runner()


@pytest.fixture(scope="session")
def fake_trio(tmp_path_factory, worker_id: str) -> Path:
    directory = tmp_path_factory.mktemp(f"fake-trio-{worker_id}")
    source = directory / "main.go"
    source.write_text(FAKE_GO, encoding="utf-8")
    extension = ".exe" if os.name == "nt" else ""
    executable = directory / ("ffmpeg" + extension)
    # Build for the *host* platform/architecture, not a hardcoded amd64: on
    # macOS or ARM runners an amd64 Linux binary cannot be executed by the
    # detect/capabilities tests that invoke it directly.
    host_arch = {"x86_64": "amd64", "aarch64": "arm64", "arm64": "arm64"}.get(
        os.uname().machine if hasattr(os, "uname") else "", "amd64")
    env = dict(os.environ, GO111MODULE="off", CGO_ENABLED="0",
               GOOS="windows" if os.name == "nt" else "linux", GOARCH=host_arch)
    subprocess.run(["go", "build", "-o", str(executable), str(source)], check=True, env=env, timeout=180)
    for name in ("ffprobe", "ffplay"):
        shutil.copy2(executable, directory / (name + extension))
    return directory
