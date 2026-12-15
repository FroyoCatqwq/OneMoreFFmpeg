"""E2E tests for the experimental `preflight` command."""
from __future__ import annotations

import pytest

from helpers import assert_error, assert_result

pytestmark = pytest.mark.e2e


def test_preflight_auto_cache_and_preferences(cli, fake_trio, tmp_path):
    cache_dir = tmp_path / "preflight-cache"
    env = cli.env(
        OMF_FAKE_FAIL_CONTAINS="av1_amf=CreateComponent(AMFVideoEncoderHW_AV1) failed with error 30",
    )

    data = assert_result(
        cli.run(
            "preflight",
            "--dir", str(fake_trio),
            "--scope", "auto",
            "--prefer", "balanced",
            "--cache-dir", str(cache_dir),
            "--json",
            env=env,
        ),
        "preflight",
        "onemoreffmpeg.preflight/v1",
    )
    assert data["experimental"] is True
    assert data["scope"] == "auto"
    assert data["prefer"] == "balanced"
    assert data.get("cache_hit", False) is False
    assert data["hardware_summary"]["logical_cores"] >= 1
    assert data["summary"]["total"] == len(data["checks"]) + len(data["muxer_probes"])
    assert data["summary"]["total"] > 0
    assert len(data["recommendations"]) >= 1
    for rec in data["recommendations"]:
        assert rec["codec"]
        assert rec["rule_id"]
        assert rec["video_encoder"]
        assert rec["reason"]

    # Second run with identical args hits cache cleanly.
    cached = assert_result(
        cli.run(
            "preflight",
            "--dir", str(fake_trio),
            "--scope", "auto",
            "--prefer", "balanced",
            "--cache-dir", str(cache_dir),
            "--json",
            env=env,
        ),
        "preflight",
        "onemoreffmpeg.preflight/v1",
    )
    assert cached["cache_hit"] is True
    assert cached["fingerprint"] == data["fingerprint"]

    # Quality preference works and switches recommendation rule cleanly.
    qual = assert_result(
        cli.run(
            "preflight",
            "--dir", str(fake_trio),
            "--scope", "auto",
            "--prefer", "quality",
            "--no-cache",
            "--json",
            env=env,
        ),
        "preflight",
        "onemoreffmpeg.preflight/v1",
    )
    assert qual["prefer"] == "quality"
    h264_recs = [r for r in qual["recommendations"] if r["codec"] == "h264"]
    assert h264_recs and h264_recs[0]["video_encoder"] == "libx264"


def test_preflight_targeted_muxer_and_human_mode(cli, fake_trio):
    env = cli.env(
        OMF_FAKE_FAIL_CONTAINS=(
            "av1_amf=CreateComponent(AMFVideoEncoderHW_AV1) failed with error 30;;"
            "-c:v flv=Could not find tag for codec flv1 in stream #0, codec not currently supported in container"
        ),
    )

    # Targeted check: supported + declared_but_failed + not_declared.
    targeted = assert_result(
        cli.run(
            "preflight",
            "--dir", str(fake_trio),
            "--encoder", "libx264,av1_amf,nonexistent_codec",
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
    assert by_name["nonexistent_codec"]["status"] == "not_declared"
    assert by_name["av1_amf"].get("raw_stderr", "") == ""

    # --raw exposes full raw_stderr.
    targeted_raw = assert_result(
        cli.run(
            "preflight",
            "--dir", str(fake_trio),
            "--encoder", "av1_amf",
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

    # Muxer x Codec incompatibility check.
    mux = assert_result(
        cli.run(
            "preflight",
            "--dir", str(fake_trio),
            "--muxer", "mp4",
            "--encoder", "flv",
            "--audio-encoder", "aac",
            "--no-hardware",
            "--no-cache",
            "--json",
            env=env,
        ),
        "preflight",
        "onemoreffmpeg.preflight/v1",
    )
    assert mux["scope"] == "muxer"
    assert len(mux["muxer_probes"]) == 1
    assert mux["muxer_probes"][0]["status"] == "declared_but_failed"
    assert mux["muxer_probes"][0]["failure_reason"] == "muxer_incompatible"

    # Muxer --codecs common matrix.
    mux_common = assert_result(
        cli.run(
            "preflight",
            "--dir", str(fake_trio),
            "--muxer", "mp4",
            "--codecs", "common",
            "--no-hardware",
            "--no-cache",
            "--json",
            env=env,
        ),
        "preflight",
        "onemoreffmpeg.preflight/v1",
    )
    assert len(mux_common["muxer_probes"]) >= 8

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
    assert "recommendations:" in human.stdout

    # Validation error cases.
    assert_error(
        cli.run("preflight", "--dir", str(fake_trio), "--scope", "invalid", "--json"),
        "OMF-E7005",
        2,
    )
    assert_error(
        cli.run("preflight", "--dir", str(fake_trio), "--audio-encoder", "aac", "--json"),
        "OMF-E7001",
        2,
    )


def test_preflight_shell_completion(cli):
    for args, expected in (
        (("preflight", "--scope", "", "--generate-shell-completion"), ("auto:", "hardware:", "all:")),
        (("preflight", "--prefer", "", "--generate-shell-completion"), ("balanced:", "speed:", "quality:")),
        (("preflight", "--muxer", "m", "--generate-shell-completion"), ("mp4:", "matroska:")),
        (("preflight", "--encoder", "h264_", "--generate-shell-completion"), ("h264_nvenc:", "h264_amf:")),
    ):
        res = cli.run(*args)
        assert res.returncode == 0, res.stderr
        for token in expected:
            assert token in res.stdout, f"missing {token!r} for {args}: {res.stdout!r}"
