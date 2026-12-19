"""Async concurrent, property-based (Hypothesis), pipe/tool, and pre8 E2E tests."""
from __future__ import annotations

import json
import shutil
import subprocess
from pathlib import Path

import pytest
from helpers import assert_error, assert_result
from hypothesis import HealthCheck, given, settings
from hypothesis import strategies as st

pytestmark = pytest.mark.e2e


@pytest.mark.asyncio
async def test_help_and_usage_after_value_flags_concurrent(cli):
    """Help/usage flags after ANY value-taking flag must never be swallowed as values."""
    invocations = [
        ("preflight", "--scope", "hardware", "--input", "--usage"),
        ("preflight", "--scope", "hardware", "--input", "--help"),
        ("preflight", "--format", "--usage"),
        ("preflight", "--codec", "-h"),
        ("capabilities", "--help-topic", "--help"),
        ("capabilities", "check-args", "--cmd", "--help"),
        ("download", "--provider", "--usage"),
        ("download", "--release", "--help"),
    ]
    results = await cli.arun_many(invocations, max_concurrency=4)
    assert len(results) == len(invocations)
    for args, res in zip(invocations, results, strict=True):
        assert res.returncode == 0, (args, res.stdout, res.stderr)
        assert "OMF-E" not in res.stderr, (args, res.stderr)
        assert len(res.stdout.strip()) > 20, args


@pytest.mark.asyncio
async def test_preflight_status_and_tag_filters_concurrent(cli, fake_trio: Path, tmp_path: Path):
    """Test --status (supported/verified/declared_but_failed/not_declared/skipped) and --tag filters."""
    cache_dir = tmp_path / "filter-cache"
    env = cli.env(
        OMF_FAKE_FAIL_CONTAINS="av1_amf=CreateComponent(AMFVideoEncoderHW_AV1) failed with error 30",
    )
    base = [
        "preflight", "--dir", str(fake_trio),
        "--codecs", "libx264,av1_amf,aac,png,dvdsub,nonexistent_codec",
        "--hwaccel", "cuda",
        "--no-hardware",
        "--cache-dir", str(cache_dir),
        "--output-format", "json", "--detail", "full",
    ]
    # Warm cache once, then query 5 filtered views concurrently via AnyIO.
    warm = assert_result(await cli.arun(*base, env=env), "preflight", "onemoreffmpeg.preflight/v1")
    assert warm["summary"]["total"] == 7

    filtered_cmds = [
        tuple([*base, "--status", "verified"]),
        tuple([*base, "--status", "declared_but_failed"]),
        tuple([*base, "--status", "not_declared"]),
        tuple([*base, "--tag", "hwaccel,audio"]),
        tuple([*base, "--status", "supported", "--tag", "image,subtitle"]),
    ]
    results = await cli.arun_many(filtered_cmds, env=env, max_concurrency=5)

    d_verified = assert_result(results[0], "preflight", "onemoreffmpeg.preflight/v1")
    assert d_verified["cache_hit"] is True
    assert all(c["status"] == "supported" and c.get("verified") is True for c in d_verified["checks"])
    assert d_verified["summary"]["total"] == len(d_verified["checks"])

    d_failed = assert_result(results[1], "preflight", "onemoreffmpeg.preflight/v1")
    assert [c["name"] for c in d_failed["checks"]] == ["av1_amf"]

    d_missing = assert_result(results[2], "preflight", "onemoreffmpeg.preflight/v1")
    assert [c["name"] for c in d_missing["checks"]] == ["nonexistent_codec"]

    d_tags = assert_result(results[3], "preflight", "onemoreffmpeg.preflight/v1")
    assert {c["name"] for c in d_tags["checks"]} == {"cuda", "aac"}

    d_combo = assert_result(results[4], "preflight", "onemoreffmpeg.preflight/v1")
    assert {c["name"] for c in d_combo["checks"]} == {"png", "dvdsub"}


def test_preflight_avs2_10bit_input_decode_health_check(cli, fake_trio: Path, tmp_path: Path):
    """Simulate 8-bit libdavs2 failing on 10-bit AVS2 input: video fails with input_decode_failed while hwaccel/audio survive."""
    sample = tmp_path / "avs2-10bit.ts"
    sample.write_bytes(b"fake-avs2-ts-payload" * 512)
    env = cli.env(
        OMF_FAKE_STDOUT_FFPROBE=json.dumps({
            "streams": [
                {"index": 0, "codec_type": "video", "codec_name": "avs2"},
                {"index": 1, "codec_type": "audio", "codec_name": "ac3"},
            ]
        }),
        OMF_FAKE_FAIL_CONTAINS=(
            "-map 0:v:0 -frames:v 1=[davs2 error]: Dec[ 0] 19e78bd5620: Un-supported bit-depth 10 in this version."
        ),
    )
    data = assert_result(
        cli.run(
            "preflight", "--dir", str(fake_trio),
            "--codecs", "libx264,aac",
            "--hwaccel", "cuda",
            "--input", str(sample),
            "--no-hardware", "--no-cache", "--output-format", "json", "--detail", "full",
            env=env,
        ),
        "preflight",
        "onemoreffmpeg.preflight/v1",
    )
    by_name = {c["name"]: c for c in data["checks"]}
    assert by_name["libx264"]["status"] == "declared_but_failed"
    assert by_name["libx264"]["failure_reason"] == "input_decode_failed"
    assert by_name["aac"]["status"] == "supported"
    assert by_name["cuda"]["status"] == "supported"


def test_check_args_rejects_removed_file_flag(cli, fake_trio: Path):
    """--file was removed from capabilities check-args for security."""
    assert_error(
        cli.run("capabilities", "check-args", "--dir", str(fake_trio), "--file", "cmds.txt", "--output-format", "json", "--detail", "full"),
        "OMF-E7001",
        2,
    )


def test_pipe_compact_and_external_tools_jq_rg(binary: Path, cli, fake_trio: Path):
    """Every command works cleanly with --compact, broken pipe early close, and real jq/rg when installed."""
    res = cli.run("--compact", "capabilities", "encoders", "--dir", str(fake_trio), "--no-cache")
    assert res.returncode == 0, res.stderr
    lines = res.stdout.splitlines()
    assert lines and all(line == line.strip() and line != "" for line in lines)

    # Simulate early-closing downstream pipe reader (like `| rg -m 1` or `| head -n 1`).
    proc = subprocess.Popen(
        [str(binary), "capabilities", "encoders", "--dir", str(fake_trio), "--no-cache"],
        stdout=subprocess.PIPE,
        stderr=subprocess.PIPE,
        env=cli.env(),
    )
    assert proc.stdout is not None and proc.stderr is not None
    first_line = proc.stdout.readline()
    assert first_line
    proc.stdout.close()
    stderr_out = proc.stderr.read().decode("utf-8", "replace")
    rc = proc.wait(timeout=15)
    assert rc == 0, (rc, stderr_out)
    assert "OMF-E7006" not in stderr_out

    # Real jq pipe verification when jq is on PATH (valid query AND syntax-error broken pipe).
    jq_bin = shutil.which("jq")
    if jq_bin:
        p1 = subprocess.Popen(
            [str(binary), "version", "--output-format", "json", "--detail", "full"],
            stdout=subprocess.PIPE,
            stderr=subprocess.PIPE,
            env=cli.env(),
        )
        p2 = subprocess.Popen(
            [jq_bin, "-r", ".schema"],
            stdin=p1.stdout,
            stdout=subprocess.PIPE,
            stderr=subprocess.PIPE,
        )
        assert p1.stdout is not None
        p1.stdout.close()
        out, err = p2.communicate(timeout=15)
        p1.wait(timeout=15)
        assert p1.returncode == 0 and p2.returncode == 0, (err,)
        assert out.decode().strip() == "omf.version/v2"

        # Invalid jq expression closes pipe immediately: one-more-ffmpeg must exit 0 cleanly
        # without leaking OMF-E7006 while jq returns its syntax error exit code.
        p1_bad = subprocess.Popen(
            [str(binary), "capabilities", "--dir", str(fake_trio), "--no-cache", "--output-format", "json", "--detail", "full"],
            stdout=subprocess.PIPE,
            stderr=subprocess.PIPE,
            env=cli.env(),
        )
        p2_bad = subprocess.Popen(
            [jq_bin, ".invalid["],
            stdin=p1_bad.stdout,
            stdout=subprocess.PIPE,
            stderr=subprocess.PIPE,
        )
        assert p1_bad.stdout is not None and p1_bad.stderr is not None
        p1_bad.stdout.close()
        _, jq_err = p2_bad.communicate(timeout=15)
        omf_err = p1_bad.stderr.read().decode("utf-8", "replace")
        p1_bad.wait(timeout=15)
        assert p2_bad.returncode != 0, jq_err
        assert p1_bad.returncode == 0, (p1_bad.returncode, omf_err)
        assert "OMF-E7006" not in omf_err

    # Real ripgrep (rg) pipe verification when rg is on PATH.
    rg_bin = shutil.which("rg")
    if rg_bin:
        p1 = subprocess.Popen(
            [str(binary), "--compact", "capabilities", "encoders", "--dir", str(fake_trio), "--no-cache"],
            stdout=subprocess.PIPE,
            stderr=subprocess.PIPE,
            env=cli.env(),
        )
        p2 = subprocess.Popen(
            [rg_bin, "-m", "1", "libx264"],
            stdin=p1.stdout,
            stdout=subprocess.PIPE,
            stderr=subprocess.PIPE,
        )
        assert p1.stdout is not None
        p1.stdout.close()
        out, err = p2.communicate(timeout=15)
        p1.wait(timeout=15)
        assert p2.returncode == 0 and p1.returncode == 0, (p1.returncode, p2.returncode, err)
        assert "libx264" in out.decode()


def test_capabilities_format_aliases_and_flags_e2e(cli, fake_trio: Path):
    """Verify format extension aliases (jpg/png/jxl/mkv), filter/pix-fmt --flags, and flagless rejection."""
    env = cli.env(
        OMF_FAKE_STDOUT_FORMATS=(
            "File formats:\n"
            " D.. = Demuxing supported\n"
            " .E. = Muxing supported\n"
            " --\n"
            " DE image2          image2 sequence\n"
            " D  jpeg_pipe       piped jpeg sequence\n"
            " D  jpegxl_anim     Animated JPEG XL\n"
            " D  jpegxl_pipe     piped jpegxl sequence\n"
            "  E matroska        Matroska\n"
            " D  matroska,webm   Matroska / WebM\n"
            " DE mjpeg           raw MJPEG video\n"
            " D  png_pipe        piped png sequence\n"
            " DE apng            Animated Portable Network Graphics\n"
        ),
        OMF_FAKE_STDOUT_FILTERS=(
            "Filters:\n"
            "  T.. = Timeline support\n"
            "  .S. = Slice threading\n"
            "  ..C = Command support\n"
            " --\n"
            " TSC scale   V->V Scale video\n"
            " T.. volume  A->A Change audio volume\n"
        ),
        OMF_FAKE_STDOUT_PIX_FMTS=(
            "Pixel formats:\n"
            " I.... = Supported input format\n"
            " .O... = Supported output format\n"
            " ..H.. = Hardware accelerated format\n"
            "FLAGS NAME            NB_COMPONENTS BITS_PER_PIXEL BIT_DEPTHS\n"
            "-----\n"
            "IO... yuv420p                3             12      8-8-8\n"
            "IO... rgba                   4             32      8-8-8-8\n"
            "..H.. cuda                   0              0\n"
        ),
    )

    for alias, must_contain in (("jpg", "image2"), ("jxl", "jpegxl_anim"), ("mkv", "matroska"), ("png", "image2")):
        data = assert_result(
            cli.run("capabilities", "formats", "--match", alias, "--dir", str(fake_trio), "--no-cache", "--output-format", "json", "--detail", "full", env=env),
            "capabilities",
            "onemoreffmpeg.capability-list/v1",
        )
        names = [e["name"] for e in data["items"]]
        assert must_contain in names, (alias, names)

    flt = assert_result(
        cli.run("capabilities", "filters", "--flags", "Video,Timeline", "--dir", str(fake_trio), "--no-cache", "--output-format", "json", "--detail", "full", env=env),
        "capabilities",
        "onemoreffmpeg.capability-list/v1",
    )
    assert [e["name"] for e in flt["items"]] == ["scale"]

    pix = assert_result(
        cli.run("capabilities", "pix-fmts", "--flags", "I,O,8-8-8", "--dir", str(fake_trio), "--no-cache", "--output-format", "json", "--detail", "full", env=env),
        "capabilities",
        "onemoreffmpeg.capability-list/v1",
    )
    assert [e["name"] for e in pix["items"]] == ["yuv420p"]

    assert_error(
        cli.run("capabilities", "hwaccels", "--flags", "cuda", "--dir", str(fake_trio), "--no-cache", "--output-format", "json", "--detail", "full", env=env),
        "OMF-E7001",
        2,
    )


@settings(max_examples=12, deadline=None, suppress_health_check=[HealthCheck.function_scoped_fixture])
@given(
    flag=st.sampled_from(["--input", "--format", "--codec", "--scope", "--dir"]),
    help_tok=st.sampled_from(["--help", "-h", "--usage", "--in-detail-usage"]),
)
def test_hypothesis_value_flag_followed_by_help_never_errors(cli, flag: str, help_tok: str):
    """Property-based check: any preflight value flag immediately followed by help/usage exits 0 cleanly."""
    res = cli.run("preflight", flag, help_tok)
    assert res.returncode == 0, (flag, help_tok, res.stdout, res.stderr)
    assert "OMF-E" not in res.stderr
    assert "preflight" in res.stdout.lower()
