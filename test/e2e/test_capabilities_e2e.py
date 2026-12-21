"""E2E tests for capabilities full probe, single lists, topics, caching, and common-args."""
from __future__ import annotations

from pathlib import Path

import pytest
from helpers import assert_error, assert_result

pytestmark = pytest.mark.e2e

ALL_KINDS = [
    "formats", "muxers", "demuxers", "devices", "decoders", "encoders", "codecs",
    "filters", "hwaccels", "protocols", "bsfs",
    "pixel_formats", "channel_layouts", "sample_formats", "buildconf",
]
EXPECTED_ENTRIES = {
    "decoders": "h264", "encoders": "h264", "codecs": "h264",
    "formats": "mp4", "muxers": "mp4", "demuxers": "mp4", "devices": "mp4",
    "filters": "scale", "hwaccels": "cuda", "protocols": "file",
    "bsfs": "h264_mp4toannexb", "pixel_formats": "yuv420p",
    "buildconf": "--enable-gpl",
}


def test_capabilities_full_fields_and_topics(cli, fake_trio: Path):
    data = assert_result(
        cli.run("capabilities", "--dir", str(fake_trio), "--no-cache", "--output-format", "json", "--detail", "full"),
        "capabilities", "onemoreffmpeg.capabilities/v1",
    )
    assert len(data["commands"]) == 19
    for key in ("-L", "-license", "-version", "-formats", "-muxers", "-decoders", "-filters", "-hwaccels", "-buildconf", "-h full"):
        assert key in data["commands"], key
        assert data["commands"][key]["ok"] is True
        assert len(data["commands"][key]["stdout_sha256"]) == 64
        if key == "-buildconf":
            assert "-hide_banner" not in data["commands"][key]["command_line"]
        else:
            assert "-hide_banner" in data["commands"][key]["command_line"]

    assert data["version"]["version"] == "9.9.9", data["version"]
    assert "raw" not in data["version"]
    assert "GPL" in data["license"]["summary"]
    assert data["help"]["full"]["found"] is True

    for kind in ALL_KINDS:
        assert isinstance(data[kind], list), kind
    for kind, name in EXPECTED_ENTRIES.items():
        names = [entry["name"] for entry in data[kind]]
        assert name in names, (kind, names)
        assert all("raw" not in entry for entry in data[kind])
    assert any(entry["name"] in ("mono", "stereo") for entry in data["channel_layouts"])
    assert {entry["name"] for entry in data["sample_formats"]} >= {"u8", "s16"}
    assert isinstance(data["warnings"], list)

    raw_data = assert_result(
        cli.run("capabilities", "--dir", str(fake_trio), "--no-cache", "--raw", "--output-format", "json", "--detail", "full"),
        "capabilities", "onemoreffmpeg.capabilities/v1",
    )
    assert raw_data["version"].get("raw")
    assert all("raw" in entry for entry in raw_data["decoders"])

    help_data = assert_result(
        cli.run("capabilities", "--dir", str(fake_trio), "--help-topic", "encoder=libx264", "--no-cache", "--output-format", "json", "--detail", "full"),
        "capabilities", "onemoreffmpeg.capability-help/v1",
    )
    assert help_data["topic"] == "encoder=libx264"
    assert help_data["found"] is True
    assert "raw" not in help_data
    assert "encoders" not in help_data
    assert any(opt["name"] == "-preset" for opt in help_data["options"])

    # `topic formats` extracts AVFormatContext common format options from -h full.
    fmt_overview = assert_result(
        cli.run("capabilities", "topic", "formats", "--dir", str(fake_trio), "--no-cache", "--output-format", "json", "--detail", "full"),
        "capabilities", "onemoreffmpeg.capability-help/v1",
    )
    assert fmt_overview["topic"] == "formats"
    assert fmt_overview["found"] is True
    assert fmt_overview["docs_url"] == "https://ffmpeg.org/ffmpeg-formats.html#Format-Options"
    assert any(opt["name"] == "-probesize" for opt in fmt_overview["options"])

    # `--help-topic format=mp4` merges muxer=mp4 + demuxer=mp4.
    fmt_mp4 = assert_result(
        cli.run("capabilities", "--dir", str(fake_trio), "--help-topic", "format=mp4", "--no-cache", "--output-format", "json", "--detail", "full"),
        "capabilities", "onemoreffmpeg.capability-help/v1",
    )
    assert fmt_mp4["topic"] == "format=mp4"
    assert fmt_mp4["found"] is True
    assert fmt_mp4["docs_url"] == "https://ffmpeg.org/ffmpeg-formats.html#mp4"
    opt_names = {opt["name"] for opt in fmt_mp4["options"]}
    assert "-brand" in opt_names and "-ignore_editlist" in opt_names

    # Missing format returns found=False without failing.
    fmt_missing = assert_result(
        cli.run("capabilities", "topic", "formats=missing", "--dir", str(fake_trio), "--no-cache", "--output-format", "json", "--detail", "full"),
        "capabilities", "onemoreffmpeg.capability-help/v1",
    )
    assert fmt_missing["topic"] == "format=missing"
    assert fmt_missing["found"] is False


@pytest.mark.parametrize("kind", ALL_KINDS)
def test_capabilities_only_each_kind(cli, fake_trio: Path, kind: str):
    data = assert_result(
        cli.run("capabilities", "--dir", str(fake_trio), "--only", kind, "--no-cache", "--output-format", "json", "--detail", "full"),
        "capabilities", "onemoreffmpeg.capability-list/v1",
    )
    assert data["kind"] == kind
    assert data["items"]
    assert "commands" not in data
    for entry in data["items"]:
        assert entry["name"]
    if kind in EXPECTED_ENTRIES:
        assert EXPECTED_ENTRIES[kind] in [entry["name"] for entry in data["items"]]
    if kind == "buildconf":
        assert "-hide_banner" not in data["command_line"]
        by_name = {entry["name"]: entry for entry in data["items"]}
        assert "-ldl'" not in by_name
        assert by_name["--extra-libs"]["description"] == "-lgomp -ldl"
        assert by_name["--cross-prefix"]["description"] == "x86_64-ffbuild-linux-gnu-"
        raw_res = cli.run("capabilities", "buildconf", "--raw", "--dir", str(fake_trio), "--no-cache")
        assert raw_res.returncode == 0, raw_res.stderr
        assert raw_res.stdout.count("--pkg-config=pkg-config") == 1
        assert raw_res.stdout.count("--cross-prefix=x86_64-ffbuild-linux-gnu-") == 1
        assert raw_res.stdout.count("--extra-libs='-lgomp -ldl'") == 1
    else:
        assert "-hide_banner" in data["command_line"]


def test_capabilities_only_rejects_help_topic(cli, fake_trio: Path):
    result = cli.run("capabilities", "--dir", str(fake_trio), "--only", "encoders",
                     "--help-topic", "full", "--output-format", "json", "--detail", "full")
    assert_error(result, "OMF-E1001", 1)


def test_capabilities_cache_then_refresh(cli, fake_trio: Path):
    first = cli.run("capabilities", "--dir", str(fake_trio), "--output-format", "json", "--detail", "full")
    data = assert_result(first, "capabilities", "onemoreffmpeg.capabilities/v1")
    assert data.get("cache_hit", False) is False
    cache_files = list((cli.data_root / "cache").rglob("*.json.zst"))
    assert cache_files, "capabilities run must write a zstd-compressed .json.zst cache entry"
    assert cache_files[0].read_bytes()[:4] == b"\x28\xb5\x2f\xfd", "cache entry must start with Zstandard frame magic"

    second = cli.run("capabilities", "--dir", str(fake_trio), "--output-format", "json", "--detail", "full")
    cached = assert_result(second, "capabilities", "onemoreffmpeg.capabilities/v1")
    assert cached["cache_hit"] is True

    refreshed = cli.run("capabilities", "--dir", str(fake_trio), "--refresh", "--output-format", "json", "--detail", "full")
    assert assert_result(refreshed, "capabilities", "onemoreffmpeg.capabilities/v1").get("cache_hit", False) is False


def test_capabilities_legacy_json_cache_compatible(cli, fake_trio: Path):
    zstd_mod = pytest.importorskip("compression.zstd")

    first = cli.run("capabilities", "--dir", str(fake_trio), "--output-format", "json", "--detail", "full")
    assert assert_result(first, "capabilities", "onemoreffmpeg.capabilities/v1").get("cache_hit", False) is False

    zst_files = list((cli.data_root / "cache" / "capabilities").rglob("*.json.zst"))
    assert len(zst_files) == 1
    zst_path = zst_files[0]
    plain_json = zstd_mod.decompress(zst_path.read_bytes())

    # Replace .json.zst with legacy plain .json file.
    legacy_path = zst_path.with_suffix("")
    assert legacy_path.suffix == ".json"
    legacy_path.write_bytes(plain_json)
    zst_path.unlink()

    # Must transparently hit legacy .json cache.
    second = cli.run("capabilities", "--dir", str(fake_trio), "--output-format", "json", "--detail", "full")
    cached = assert_result(second, "capabilities", "onemoreffmpeg.capabilities/v1")
    assert cached["cache_hit"] is True

    # Refresh upgrades back to .json.zst and removes the legacy .json file.
    refreshed = cli.run("capabilities", "--dir", str(fake_trio), "--refresh", "--output-format", "json", "--detail", "full")
    assert assert_result(refreshed, "capabilities", "onemoreffmpeg.capabilities/v1").get("cache_hit", False) is False
    assert not legacy_path.exists(), "refresh must clean up superseded legacy .json cache file"
    assert zst_path.exists(), "refresh must write upgraded .json.zst cache file"


def test_capabilities_no_cache_writes_nothing(cli, fake_trio: Path):
    cli.run("capabilities", "--dir", str(fake_trio), "--no-cache", "--output-format", "json", "--detail", "full")
    cache_dir = cli.data_root / "cache"
    assert not cache_dir.exists() or (
        not list(cache_dir.rglob("*.json")) and not list(cache_dir.rglob("*.json.zst"))
    )


def test_capabilities_common_args_queries(cli, fake_trio: Path):
    buf = assert_result(
        cli.run("capabilities", "common-args", "-bufsize", "--dir", str(fake_trio), "--output-format", "json", "--detail", "full"),
        "capabilities", "onemoreffmpeg.capability-help/v1",
    )
    assert buf["found"] is True
    assert buf["topic"] == "common-args=-bufsize"
    assert buf["query"] == "-bufsize"
    assert buf["docs_url"] == "https://ffmpeg.org/ffmpeg-codecs.html#Codec-Options"
    assert buf["options"][0]["section"] == "AVCodecContext AVOptions"
    assert buf["options"][0]["name"] == "-bufsize"

    buf_human = cli.run("capabilities", "common-args", "-bufsize", "--dir", str(fake_trio))
    assert buf_human.returncode == 0, buf_human.stderr
    assert "[AVCodecContext AVOptions]" in buf_human.stdout
    assert "cache=true" in buf_human.stdout

    crf = assert_result(
        cli.run("capabilities", "common-args", "-crf", "--dir", str(fake_trio), "--no-cache", "--output-format", "json", "--detail", "full"),
        "capabilities", "onemoreffmpeg.capability-help/v1",
    )
    assert crf["found"] is True
    assert any(opt["section"] == "libx264 AVOptions" and opt["name"] == "-crf" for opt in crf["options"])

    cv = assert_result(
        cli.run("capabilities", "common-args", "-c:v", "--dir", str(fake_trio), "--no-cache", "--output-format", "json", "--detail", "full"),
        "capabilities", "onemoreffmpeg.capability-help/v1",
    )
    assert cv["found"] is True
    assert cv["query"] == "-c:v"
    assert cv["normalized_arg"] == "-c"
    assert cv["stream_specifier"] == "v"
    assert cv["stream_target"] == "video streams"
    assert "-vcodec" in cv["aliases"]

    bv = assert_result(
        cli.run("capabilities", "common-args", "-b:v", "--dir", str(fake_trio), "--no-cache", "--output-format", "json", "--detail", "full"),
        "capabilities", "onemoreffmpeg.capability-help/v1",
    )
    assert bv["found"] is True
    assert all(opt.get("section") != "bandpass AVOptions" for opt in bv["options"])

    ac = assert_result(
        cli.run("capabilities", "common-args", "-ac", "--dir", str(fake_trio), "--no-cache", "--output-format", "json", "--detail", "full"),
        "capabilities", "onemoreffmpeg.capability-help/v1",
    )
    assert ac["found"] is True
    assert all(opt.get("section") != "avectorscope AVOptions" for opt in ac["options"])

    c_only = assert_result(
        cli.run("capabilities", "common-args", "-c", "--dir", str(fake_trio), "--no-cache", "--output-format", "json", "--detail", "full"),
        "capabilities", "onemoreffmpeg.capability-help/v1",
    )
    assert c_only["found"] is True
    assert c_only["query"] == "-c"

    scoped = assert_result(
        cli.run("capabilities", "common-args", "-crf", "--help-topic", "encoder=libx264",
                "--dir", str(fake_trio), "--no-cache", "--output-format", "json", "--detail", "full"),
        "capabilities", "onemoreffmpeg.capability-help/v1",
    )
    assert scoped["found"] is True
    assert scoped["docs_url"] == "https://ffmpeg.org/ffmpeg-codecs.html#libx264"
    assert len(scoped["options"]) == 1

    via_root = assert_result(
        cli.run("capabilities", "--help-topic", "common-args=-bufsize", "--dir", str(fake_trio), "--no-cache", "--output-format", "json", "--detail", "full"),
        "capabilities", "onemoreffmpeg.capability-help/v1",
    )
    assert via_root["found"] is True
    assert via_root["topic"] == "common-args=-bufsize"

    multi = assert_result(
        cli.run("capabilities", "common-args", "[-bufsize|-crf]", "--dir", str(fake_trio), "--no-cache", "--output-format", "json", "--detail", "full"),
        "capabilities", "onemoreffmpeg.capability-help/v1",
    )
    assert multi["found"] is True
    assert multi["topic"] == "common-args=[-bufsize|-crf]"
    assert multi["query"] == "[-bufsize|-crf]"
    assert multi["queries"] == ["-bufsize", "-crf"]
    opt_names = {opt["name"] for opt in multi["options"]}
    assert {"-bufsize", "-crf"} <= opt_names

    via_root_multi = assert_result(
        cli.run("capabilities", "--help-topic", "common-args=[-bufsize|-crf]", "--dir", str(fake_trio), "--no-cache", "--output-format", "json", "--detail", "full"),
        "capabilities", "onemoreffmpeg.capability-help/v1",
    )
    assert via_root_multi["found"] is True
    assert via_root_multi["queries"] == ["-bufsize", "-crf"]


def test_capabilities_common_args_validation_errors(cli, fake_trio: Path):
    for bad_args, code in (
        (("capabilities", "common-args", "--dir", str(fake_trio), "--output-format", "json", "--detail", "full"), "OMF-E7001"),
        (("capabilities", "common-args", "bufsize", "--dir", str(fake_trio), "--output-format", "json", "--detail", "full"), "OMF-E7001"),
        (("capabilities", "common-args", "-vf", "yadif", "--dir", str(fake_trio), "--output-format", "json", "--detail", "full"), "OMF-E7001"),
        (("capabilities", "common-args", "-vf yadif", "--dir", str(fake_trio), "--output-format", "json", "--detail", "full"), "OMF-E7001"),
        (("capabilities", "common-args", "[]", "--dir", str(fake_trio), "--output-format", "json", "--detail", "full"), "OMF-E7001"),
        (("capabilities", "common-args", "[-vf yadif|-crf]", "--dir", str(fake_trio), "--output-format", "json", "--detail", "full"), "OMF-E7001"),
        (("capabilities", "common-args", "[bufsize|-crf]", "--dir", str(fake_trio), "--output-format", "json", "--detail", "full"), "OMF-E7001"),
        (("capabilities", "--help-topic", "common-args", "--dir", str(fake_trio), "--output-format", "json", "--detail", "full"), "OMF-E2005"),
    ):
        assert_error(cli.run(*bad_args), code, 2)
