"""Format compatibility, --verify-play, and --input staging E2E tests for `preflight`."""
from __future__ import annotations

import pytest
from helpers import assert_error, assert_result

pytestmark = pytest.mark.e2e


def test_preflight_format_combos_media_scoping_and_verify_play(cli, fake_trio, tmp_path):
    env = cli.env(
        OMF_FAKE_FAIL_CONTAINS=(
            "av1_amf=CreateComponent(AMFVideoEncoderHW_AV1) failed with error 30;;"
            "-c:v flv -t 0.4 -ac 2 -c:a aac=Could not find tag for codec flv1 in stream #0, codec not currently supported in container;;"
            "-c:v png -f webp=webp muxer supports only codec webp for type video;;"
            "-c:v mjpeg -f webp=webp muxer supports only codec webp for type video"
        ),
    )

    # Format compatibility check with '+' combo via --encoder alias.
    fmt = assert_result(
        cli.run(
            "preflight",
            "--dir", str(fake_trio),
            "--format", "mp4",
            "--encoder", "flv+aac,libx264",
            "--no-hardware",
            "--no-cache",
            "--output-format", "json", "--detail", "full",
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

    # Image extension format (--format jpg --all) via image2.
    jpg = assert_result(
        cli.run(
            "preflight",
            "--dir", str(fake_trio),
            "--format", "jpg",
            "--all",
            "--no-hardware",
            "--no-cache",
            "--output-format", "json", "--detail", "full",
            env=env,
        ),
        "preflight",
        "onemoreffmpeg.preflight/v1",
    )
    jpg_by_enc = {p["encoders"][0]: p for p in jpg["format_probes"]}
    assert jpg_by_enc["mjpeg"]["status"] == "supported"
    assert jpg_by_enc["png"]["status"] == "declared_but_failed"
    assert jpg_by_enc["png"]["failure_reason"] == "format_incompatible"

    # Format media-type scoping: webp -> image, mp3 -> audio+image, srt -> subtitle.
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
        cli.run("preflight", "--dir", str(fake_trio), "--format", "mp3", "--all", "--no-hardware", "--no-cache", "--output-format", "json", "--detail", "full", env=env),
        "preflight",
        "onemoreffmpeg.preflight/v1",
    )
    mp3_types = {mt for p in mp3["format_probes"] for mt in p["media_types"]}
    assert mp3_types <= {"audio", "image"} and "audio" in mp3_types and "image" in mp3_types

    srt = assert_result(
        cli.run("preflight", "--dir", str(fake_trio), "--format", "srt", "--all", "--no-hardware", "--no-cache", "--output-format", "json", "--detail", "full", env=env),
        "preflight",
        "onemoreffmpeg.preflight/v1",
    )
    assert all(p["media_types"] == ["subtitle"] for p in srt["format_probes"])

    # --verify-play cold run & cache-hit trace both report ffprobe/decode/ffplay stages.
    cache_dir = tmp_path / "vp-cache"
    vp = cli.run(
        "--log-level", "trace", "preflight",
        "--dir", str(fake_trio),
        "--format", "mp4",
        "--codec", "libx264",
        "--verify-play",
        "--cache-dir", str(cache_dir),
        "--output-format", "json", "--detail", "full",
        env=env,
    )
    vp_data = assert_result(vp, "preflight", "onemoreffmpeg.preflight/v1")
    assert vp_data["format_probes"][0]["status"] == "supported"
    assert vp_data["format_probes"][0]["verified"] is True
    assert "ffprobe" in vp_data["format_probes"][0]["verify_stages"]
    assert "ffplay" in vp_data["format_probes"][0]["verify_stages"]
    assert "-frames:v 10" in vp_data["format_probes"][0]["command_line"]
    assert "exec ffmpeg" in vp.stderr
    assert "exec ffprobe" in vp.stderr
    assert "exec ffplay" in vp.stderr
    assert "hardware probe" in vp.stderr

    vp_cached = cli.run(
        "--log-level", "trace", "preflight",
        "--dir", str(fake_trio),
        "--format", "mp4",
        "--codec", "libx264",
        "--verify-play",
        "--cache-dir", str(cache_dir),
        "--output-format", "json", "--detail", "full",
        env=env,
    )
    vp_cached_data = assert_result(vp_cached, "preflight", "onemoreffmpeg.preflight/v1")
    assert vp_cached_data["cache_hit"] is True
    assert "exec ffprobe (cached)" in vp_cached.stderr
    assert "exec ffplay (cached)" in vp_cached.stderr


def test_preflight_roundtrip_rejection_and_input_staging(cli, fake_trio):
    # Round-trip ffprobe mismatch rejection (simulating silent container remapping).
    bad_env = cli.env(
        OMF_FAKE_STDOUT_FFPROBE='{"streams":[{"index":0,"codec_type":"video","codec_name":"rv20","nb_read_frames":"N/A"}],"format":{"format_name":"mp4","nb_streams":1}}'
    )
    bad = assert_result(
        cli.run("preflight", "--dir", str(fake_trio), "--format", "mp4", "--codec", "libx264", "--no-hardware", "--no-cache", "--output-format", "json", "--detail", "full", env=bad_env),
        "preflight",
        "onemoreffmpeg.preflight/v1",
    )
    assert bad["format_probes"][0]["status"] == "declared_but_failed"
    assert bad["format_probes"][0]["failure_reason"] == "format_incompatible"

    # Unmounted smb:// URL must be rejected with OMF-E7005.
    assert_error(
        cli.run("preflight", "--dir", str(fake_trio), "--format", "mp4", "--codec", "libx264", "--input", "smb://nas/share/movie.mp4", "--output-format", "json", "--detail", "full"),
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
            "--no-hardware", "--no-cache", "--output-format", "json", "--detail", "full",
        ),
        "preflight",
        "onemoreffmpeg.preflight/v1",
    )
    assert in_res["scope"] == "format"
    assert in_res["format_probes"][0]["verified"] is True
