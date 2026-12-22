"""Core E2E tests for `preflight` targets, caching, standalone codecs, and completions."""
from __future__ import annotations

import pytest
from helpers import assert_error, assert_result

pytestmark = pytest.mark.e2e


def test_preflight_requires_explicit_targets(cli, fake_trio):
    # Bare preflight defaults to scope=auto (hardware + common software baseline encoders).
    auto_data = assert_result(
        cli.run("preflight", "--dir", str(fake_trio), "--no-hardware", "--no-cache", "--output-format", "json", "--detail", "full"),
        "preflight",
        "onemoreffmpeg.preflight/v1",
    )
    assert auto_data["scope"] == "auto"
    assert auto_data["summary"]["total"] >= 1

    # Bare --format without encoders/--all must still fail with OMF-E7001.
    assert_error(
        cli.run("preflight", "--dir", str(fake_trio), "--format", "mp4", "--output-format", "json", "--detail", "full"),
        "OMF-E7001",
        2,
    )
    assert_error(
        cli.run("preflight", "--dir", str(fake_trio), "--format", "webp", "--output-format", "json", "--detail", "full"),
        "OMF-E7001",
        2,
    )


def test_preflight_all_and_cache(cli, fake_trio, tmp_path):
    cache_dir = tmp_path / "preflight-cache"
    env = cli.env(
        OMF_FAKE_FAIL_CONTAINS="av1_amf=CreateComponent(AMFVideoEncoderHW_AV1) failed with error 30",
    )

    data = assert_result(
        cli.run(
            "preflight",
            "--dir", str(fake_trio),
            "--all",
            "--cache-dir", str(cache_dir),
            "--output-format", "json", "--detail", "full",
            env=env,
        ),
        "preflight",
        "onemoreffmpeg.preflight/v1",
    )
    assert "experimental" not in data
    assert data["scope"] == "all"
    assert "prefer" not in data
    assert "recommendations" not in data
    assert data.get("cache_hit", False) is False
    assert data["summary"]["total"] == len(data.get("checks", [])) + len(data.get("format_probes", []))
    by_name = {c["name"]: c for c in data["checks"] if c["kind"] == "encoder"}
    assert by_name["h261"]["status"] == "supported"
    assert "352x288" in by_name["h261"]["command_line"]
    assert by_name["mpeg1video"]["status"] == "supported"
    assert "rate=25" in by_name["mpeg1video"]["command_line"]
    assert by_name["dvdsub"]["status"] == "supported"
    assert by_name["png"]["status"] == "supported"
    assert by_name["aac"]["status"] == "supported"

    # Second run with identical args hits cache cleanly.
    cached = assert_result(
        cli.run(
            "preflight",
            "--dir", str(fake_trio),
            "--all",
            "--cache-dir", str(cache_dir),
            "--output-format", "json", "--detail", "full",
            env=env,
        ),
        "preflight",
        "onemoreffmpeg.preflight/v1",
    )
    assert cached["cache_hit"] is True
    assert cached["fingerprint"] == data["fingerprint"]


def test_preflight_standalone_codecs_and_validation(cli, fake_trio):
    env = cli.env(
        OMF_FAKE_FAIL_CONTAINS="av1_amf=CreateComponent(AMFVideoEncoderHW_AV1) failed with error 30",
    )

    # Single --codec probe with --verify-play runs verify_encode -> ffprobe -> decode -> ffplay.
    single = assert_result(
        cli.run(
            "preflight",
            "--dir", str(fake_trio),
            "--codec", "png",
            "--verify-play",
            "--no-hardware",
            "--no-cache",
            "--output-format", "json", "--detail", "full",
            env=env,
        ),
        "preflight",
        "onemoreffmpeg.preflight/v1",
    )
    assert single["scope"] == "targeted"
    assert len(single["checks"]) == 1
    assert single["checks"][0]["name"] == "png"
    assert single["checks"][0]["status"] == "supported"
    assert single["checks"][0]["verified"] is True
    assert single["checks"][0]["verify_stages"] == ["verify_encode", "ffprobe", "decode", "ffplay"]

    # Multi --codecs probe across video, audio, image, subtitle, failed, and undeclared.
    targeted = assert_result(
        cli.run(
            "preflight",
            "--dir", str(fake_trio),
            "--codecs", "libx264,h261,av1_amf,aac,png,mov_text,dvdsub,nonexistent_codec",
            "--no-hardware",
            "--no-cache",
            "--output-format", "json", "--detail", "full",
            env=env,
        ),
        "preflight",
        "onemoreffmpeg.preflight/v1",
    )
    assert targeted["scope"] == "targeted"
    by_name = {c["name"]: c for c in targeted["checks"]}
    assert by_name["libx264"]["status"] == "supported"
    assert by_name["h261"]["status"] == "supported"
    assert by_name["av1_amf"]["status"] == "declared_but_failed"
    assert by_name["dvdsub"]["status"] == "supported"
    assert by_name["nonexistent_codec"]["status"] == "not_declared"
    assert by_name["av1_amf"].get("raw_stderr", "") == ""

    # Validation error cases.
    for args in (
        ("--scope", "bogus"),
        ("--all", "--media-type", "bogus"),
        ("--codec", "libx264,aac"),
        ("--codecs", "flv+aac"),
    ):
        assert_error(
            cli.run("preflight", "--dir", str(fake_trio), *args, "--output-format", "json", "--detail", "full"),
            "OMF-E7005",
            2,
        )


def test_preflight_and_completion_shell_completion(cli):
    for args, expected in (
        (("preflight", "--scope", "", "--generate-shell-completion"), ("hardware:", "all:")),
        (("preflight", "--media-type", "v", "--generate-shell-completion"), ("video:",)),
        (("preflight", "--format", "j", "--generate-shell-completion"), ("jpg:",)),
        (("preflight", "--codec", "h264_", "--generate-shell-completion"), ("h264_nvenc:", "h264_amf:")),
        (("preflight", "--codecs", "a", "--generate-shell-completion"), ("all:", "aac:")),
        (("completion", "u", "--generate-shell-completion"), ("update:", "uninstall:")),
    ):
        res = cli.run(*args)
        assert res.returncode == 0, res.stderr
        for token in expected:
            assert token in res.stdout, f"missing {token!r} for {args}: {res.stdout!r}"
