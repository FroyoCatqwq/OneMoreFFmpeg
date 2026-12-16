"""E2E tests for the experimental `preflight` command."""
from __future__ import annotations

import pytest

from helpers import assert_error, assert_result

pytestmark = pytest.mark.e2e


def test_preflight_requires_explicit_targets(cli, fake_trio):
    # Bare preflight and bare --format without encoders/--all must fail with OMF-E7001.
    assert_error(
        cli.run("preflight", "--dir", str(fake_trio), "--json"),
        "OMF-E7001",
        2,
    )
    assert_error(
        cli.run("preflight", "--dir", str(fake_trio), "--format", "mp4", "--json"),
        "OMF-E7001",
        2,
    )
    assert_error(
        cli.run("preflight", "--dir", str(fake_trio), "--format", "webp", "--json"),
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
            "--json",
            env=env,
        ),
        "preflight",
        "onemoreffmpeg.preflight/v1",
    )
    assert data["experimental"] is True
    assert data["scope"] == "all"
    assert "prefer" not in data
    assert "recommendations" not in data
    assert data.get("cache_hit", False) is False
    assert data["hardware_summary"]["logical_cores"] >= 1
    assert data["summary"]["total"] == len(data["checks"]) + len(data["format_probes"])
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
            "--json",
            env=env,
        ),
        "preflight",
        "onemoreffmpeg.preflight/v1",
    )
    assert cached["cache_hit"] is True
    assert cached["fingerprint"] == data["fingerprint"]


def test_preflight_codec_codecs_format_extensions_and_media_types(cli, fake_trio):
    env = cli.env(
        OMF_FAKE_FAIL_CONTAINS=(
            "av1_amf=CreateComponent(AMFVideoEncoderHW_AV1) failed with error 30;;"
            "-c:v flv -t 0.4 -ac 2 -c:a aac=Could not find tag for codec flv1 in stream #0, codec not currently supported in container;;"
            "-c:v png -f webp=webp muxer supports only codec webp for type video;;"
            "-c:v mjpeg -f webp=webp muxer supports only codec webp for type video"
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
            "--codecs", "libx264,h261,av1_amf,aac,png,mov_text,dvdsub,nonexistent_codec",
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
    assert by_name["h261"]["status"] == "supported"
    assert by_name["av1_amf"]["status"] == "declared_but_failed"
    assert by_name["aac"]["media_type"] == "audio"
    assert by_name["png"]["media_type"] == "image"
    assert by_name["mov_text"]["media_type"] == "subtitle"
    assert by_name["dvdsub"]["status"] == "supported"
    assert by_name["nonexistent_codec"]["status"] == "not_declared"
    assert by_name["av1_amf"].get("raw_stderr", "") == ""

    # Format compatibility check with '+' combo via --encoder alias.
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
    assert [d["media_type"] for d in fmt["format_probes"][0]["encoder_details"]] == ["video", "audio"]
    assert fmt["format_probes"][0]["status"] == "declared_but_failed"
    assert fmt["format_probes"][0]["failure_reason"] == "format_incompatible"
    assert fmt["format_probes"][1]["status"] == "supported"

    # Human output displays inline media-type tags for format combos and burn-in mode.
    fmt_human = cli.run(
        "preflight",
        "--dir", str(fake_trio),
        "--format", "mp4",
        "--codecs", "libx264+aac",
        "--subtitle-mode", "burn",
        "--subtitle-format", "ass",
        "--no-hardware",
        "--no-cache",
        env=env,
    )
    assert fmt_human.returncode == 0, fmt_human.stderr
    assert "[video] libx264 + [audio] aac" in fmt_human.stdout
    assert "mode=burn" in fmt_human.stdout

    # Image extension format (--format jpg --all / --format png --codec png) via image2.
    jpg = assert_result(
        cli.run(
            "preflight",
            "--dir", str(fake_trio),
            "--format", "jpg",
            "--all",
            "--no-hardware",
            "--no-cache",
            "--json",
            env=env,
        ),
        "preflight",
        "onemoreffmpeg.preflight/v1",
    )
    jpg_by_enc = {p["encoders"][0]: p for p in jpg["format_probes"]}
    assert jpg_by_enc["mjpeg"]["status"] == "supported"
    assert jpg_by_enc["png"]["status"] == "declared_but_failed"
    assert jpg_by_enc["png"]["failure_reason"] == "format_incompatible"

    # Format media-type scoping: webp --all only tests image, mp3 --all audio, srt --all subtitle.
    webp_human = cli.run(
        "preflight",
        "--dir", str(fake_trio),
        "--format", "webp",
        "--all",
        "--no-hardware",
        "--no-cache",
        env=env,
    )
    assert webp_human.returncode == 0, webp_human.stderr
    assert "libwebp" in webp_human.stdout
    assert "incompatible/unavailable encoder(s) omitted" in webp_human.stdout

    mp3 = assert_result(
        cli.run("preflight", "--dir", str(fake_trio), "--format", "mp3", "--all", "--no-hardware", "--no-cache", "--json", env=env),
        "preflight",
        "onemoreffmpeg.preflight/v1",
    )
    mp3_types = {mt for p in mp3["format_probes"] for mt in p["media_types"]}
    assert mp3_types <= {"audio", "image"} and "audio" in mp3_types and "image" in mp3_types

    srt = assert_result(
        cli.run("preflight", "--dir", str(fake_trio), "--format", "srt", "--all", "--no-hardware", "--no-cache", "--json", env=env),
        "preflight",
        "onemoreffmpeg.preflight/v1",
    )
    assert all(p["media_types"] == ["subtitle"] for p in srt["format_probes"])

    # --verify-play and --log-level info structured tracing without polluting --json stdout.
    vp = cli.run(
        "--log-level", "info", "preflight",
        "--dir", str(fake_trio),
        "--format", "mp4",
        "--codec", "libx264",
        "--verify-play",
        "--no-cache",
        "--json",
        env=env,
    )
    vp_data = assert_result(vp, "preflight", "onemoreffmpeg.preflight/v1")
    assert vp_data["format_probes"][0]["status"] == "supported"
    assert "-frames:v 10" in vp_data["format_probes"][0]["command_line"]
    assert "exec ffmpeg" in vp.stderr
    assert "exec ffprobe" in vp.stderr
    assert "exec ffplay" in vp.stderr
    assert "hardware probe" in vp.stderr

    # Round-trip ffprobe mismatch rejection (simulating silent container remapping).
    bad_env = cli.env(
        OMF_FAKE_STDOUT_FFPROBE='{"streams":[{"index":0,"codec_type":"video","codec_name":"rv20","nb_read_frames":"N/A"}],"format":{"format_name":"mp4","nb_streams":1}}'
    )
    bad = assert_result(
        cli.run("preflight", "--dir", str(fake_trio), "--format", "mp4", "--codec", "libx264", "--no-hardware", "--no-cache", "--json", env=bad_env),
        "preflight",
        "onemoreffmpeg.preflight/v1",
    )
    assert bad["format_probes"][0]["status"] == "declared_but_failed"
    assert bad["format_probes"][0]["failure_reason"] == "format_incompatible"

    # Validation error cases.
    assert_error(
        cli.run("preflight", "--dir", str(fake_trio), "--scope", "auto", "--json"),
        "OMF-E7005",
        2,
    )
    assert_error(
        cli.run("preflight", "--dir", str(fake_trio), "--all", "--media-type", "bogus", "--json"),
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
    # Unmounted smb:// URL must be rejected with OMF-E7005.
    assert_error(
        cli.run("preflight", "--dir", str(fake_trio), "--format", "mp4", "--codec", "libx264", "--input", "smb://nas/share/movie.mp4", "--json"),
        "OMF-E7005",
        2,
    )
    # Local --input file staging populates input_source metadata in JSON and human output.
    local_sample = fake_trio / "sample-input.bin"
    local_sample.write_bytes(b"OneMoreFFmpeg sample payload" * 1024)
    in_res = assert_result(
        cli.run(
            "preflight", "--dir", str(fake_trio),
            "--format", "mp4", "--codec", "libx264",
            "--input", str(local_sample),
            "--chunk-size-mib", "1",
            "--no-hardware", "--no-cache", "--json",
            env=env,
        ),
        "preflight",
        "onemoreffmpeg.preflight/v1",
    )
    assert in_res["input_source"]["source_type"] == "local"
    assert in_res["input_source"]["transfer_mode"] == "direct_local"
    assert in_res["input_source"]["size_bytes"] == local_sample.stat().st_size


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
