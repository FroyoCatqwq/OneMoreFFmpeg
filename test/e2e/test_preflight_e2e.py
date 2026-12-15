"""E2E tests for the experimental `preflight` command."""
from __future__ import annotations

import pytest

from helpers import assert_error, assert_result

pytestmark = pytest.mark.e2e


def test_preflight_auto_and_cache(cli, fake_trio, tmp_path):
    cache_dir = tmp_path / "preflight-cache"
    env = cli.env(
        OMF_FAKE_FAIL_CONTAINS="av1_amf=CreateComponent(AMFVideoEncoderHW_AV1) failed with error 30",
    )

    data = assert_result(
        cli.run(
            "preflight",
            "--dir", str(fake_trio),
            "--scope", "auto",
            "--cache-dir", str(cache_dir),
            "--json",
            env=env,
        ),
        "preflight",
        "onemoreffmpeg.preflight/v1",
    )
    assert data["experimental"] is True
    assert data["scope"] == "auto"
    assert "prefer" not in data
    assert "recommendations" not in data
    assert data.get("cache_hit", False) is False
    assert data["hardware_summary"]["logical_cores"] >= 1
    assert data["summary"]["total"] == len(data["checks"]) + len(data["format_probes"])
    assert data["summary"]["total"] > 0

    # Second run with identical args hits cache cleanly.
    cached = assert_result(
        cli.run(
            "preflight",
            "--dir", str(fake_trio),
            "--scope", "auto",
            "--cache-dir", str(cache_dir),
            "--json",
            env=env,
        ),
        "preflight",
        "onemoreffmpeg.preflight/v1",
    )
    assert cached["cache_hit"] is True
    assert cached["fingerprint"] == data["fingerprint"]


def test_preflight_codec_codecs_format_and_human_mode(cli, fake_trio):
    env = cli.env(
        OMF_FAKE_FAIL_CONTAINS=(
            "av1_amf=CreateComponent(AMFVideoEncoderHW_AV1) failed with error 30;;"
            "-c:v flv -t 0.05 -c:a aac=Could not find tag for codec flv1 in stream #0, codec not currently supported in container"
        ),
    )

    # Single --codec probe (image encoder png).
    single = assert_result(
        cli.run(
            "preflight",
            "--dir", str(fake_trio),
            "--codec", "png",
            "--no-hardware",
            "--no-cache",
            "--json",
            env=env,
        ),
        "preflight",
        "onemoreffmpeg.preflight/v1",
    )
    assert single["scope"] == "targeted"
    assert len(single["checks"]) == 1
    assert single["checks"][0]["name"] == "png"
    assert single["checks"][0]["media_type"] == "image"
    assert single["checks"][0]["status"] == "supported"

    # Multi --codecs probe across video, audio, image, subtitle, failed, and undeclared.
    targeted = assert_result(
        cli.run(
            "preflight",
            "--dir", str(fake_trio),
            "--codecs", "libx264,av1_amf,aac,png,mov_text,nonexistent_codec",
            "--no-hardware",
            "--no-cache",
            "--json",
            env=env,
        ),
        "preflight",
        "onemoreffmpeg.preflight/v1",
    )
    assert targeted["scope"] == "targeted"
    by_name = {c["name"]: c for c in targeted["checks"]}
    assert by_name["libx264"]["status"] == "supported"
    assert by_name["av1_amf"]["status"] == "declared_but_failed"
    assert by_name["aac"]["media_type"] == "audio"
    assert by_name["png"]["media_type"] == "image"
    assert by_name["mov_text"]["media_type"] == "subtitle"
    assert by_name["mov_text"]["status"] == "supported"
    assert by_name["nonexistent_codec"]["status"] == "not_declared"
    assert by_name["av1_amf"].get("raw_stderr", "") == ""

    # --raw exposes full raw_stderr.
    targeted_raw = assert_result(
        cli.run(
            "preflight",
            "--dir", str(fake_trio),
            "--codec", "av1_amf",
            "--no-hardware",
            "--no-cache",
            "--raw",
            "--json",
            env=env,
        ),
        "preflight",
        "onemoreffmpeg.preflight/v1",
    )
    assert "CreateComponent(AMFVideoEncoderHW_AV1)" in targeted_raw["checks"][0]["raw_stderr"]

    # Format compatibility check with '+' combo and separate encoders via --encoder alias.
    fmt = assert_result(
        cli.run(
            "preflight",
            "--dir", str(fake_trio),
            "--format", "mp4",
            "--encoder", "flv+aac,libx264",
            "--no-hardware",
            "--no-cache",
            "--json",
            env=env,
        ),
        "preflight",
        "onemoreffmpeg.preflight/v1",
    )
    assert fmt["scope"] == "format"
    assert len(fmt["format_probes"]) == 2
    assert fmt["format_probes"][0]["encoders"] == ["flv", "aac"]
    assert fmt["format_probes"][0]["status"] == "declared_but_failed"
    assert fmt["format_probes"][0]["failure_reason"] == "format_incompatible"
    assert fmt["format_probes"][1]["status"] == "supported"

    # Format probe without explicit encoders dynamically samples from FFmpeg's declared encoders.
    fmt_dyn = assert_result(
        cli.run(
            "preflight",
            "--dir", str(fake_trio),
            "--format", "image2",
            "--no-hardware",
            "--no-cache",
            "--json",
            env=env,
        ),
        "preflight",
        "onemoreffmpeg.preflight/v1",
    )
    assert fmt_dyn["scope"] == "format"
    assert len(fmt_dyn["format_probes"]) >= 1
    assert fmt_dyn["format_probes"][0]["encoders"] == ["png"]

    # Human mode prints [experimental] banner and sections.
    human = cli.run(
        "preflight",
        "--dir", str(fake_trio),
        "--scope", "auto",
        "--no-cache",
        env=env,
    )
    assert human.returncode == 0, human.stderr
    assert "[experimental] preflight:" in human.stdout
    assert "checks:" in human.stdout

    # Validation error cases.
    assert_error(
        cli.run("preflight", "--dir", str(fake_trio), "--scope", "invalid", "--json"),
        "OMF-E7005",
        2,
    )
    assert_error(
        cli.run("preflight", "--dir", str(fake_trio), "--codec", "libx264,aac", "--json"),
        "OMF-E7005",
        2,
    )
    assert_error(
        cli.run("preflight", "--dir", str(fake_trio), "--codecs", "flv+aac", "--json"),
        "OMF-E7005",
        2,
    )


def test_preflight_shell_completion(cli):
    for args, expected in (
        (("preflight", "--scope", "", "--generate-shell-completion"), ("auto:", "hardware:", "all:")),
        (("preflight", "--format", "m", "--generate-shell-completion"), ("mp4:", "matroska:")),
        (("preflight", "--codec", "h264_", "--generate-shell-completion"), ("h264_nvenc:", "h264_amf:")),
        (("preflight", "--codecs", "a", "--generate-shell-completion"), ("all:", "aac:")),
        (("preflight", "--encoder", "p", "--generate-shell-completion"), ("png:",)),
    ):
        res = cli.run(*args)
        assert res.returncode == 0, res.stderr
        for token in expected:
            assert token in res.stdout, f"missing {token!r} for {args}: {res.stdout!r}"
