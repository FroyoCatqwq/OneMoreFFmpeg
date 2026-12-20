"""Focused E2E matrix for capabilities common-args, check-args, and preflight probing."""
from __future__ import annotations

from pathlib import Path

import pytest
from dirty_equals import IsPartialDict
from rpc_e2e_helpers import parse_json, parse_ndjson

pytestmark = [pytest.mark.e2e, pytest.mark.regression]


def test_capabilities_common_args_matrix_and_formats(cli, fake_trio: Path) -> None:
    r_single = cli.run(
        "--output-format",
        "json",
        "capabilities",
        "common-args",
        "--dir",
        str(fake_trio),
        "-crf",
    )
    assert r_single.returncode == 0
    assert parse_json(r_single.stdout)["ok"] is True

    for expr in ("[-bufsize|-crf]", "[-bufsize,-crf]"):
        r = cli.run(
            "--output-format",
            "json",
            "--detail",
            "standard",
            "capabilities",
            "common-args",
            "--dir",
            str(fake_trio),
            expr,
        )
        assert r.returncode == 0, f"failed for {expr}: {r.stderr}"
        assert parse_json(r.stdout)["ok"] is True

    r_ndjson = cli.run(
        "--output-format",
        "ndjson",
        "--limit",
        "2",
        "capabilities",
        "common-args",
        "--dir",
        str(fake_trio),
        "[-bufsize|-crf]",
    )
    assert r_ndjson.returncode == 0
    frames = parse_ndjson(r_ndjson.stdout)
    assert frames[0]["type"] == "meta"
    assert frames[-1] == IsPartialDict(type="end", exit_code=0)

    for bad in ("[-bufsize|]", "[,-crf]", "[]"):
        r_bad = cli.run(
            "--output-format",
            "json",
            "capabilities",
            "common-args",
            "--dir",
            str(fake_trio),
            bad,
        )
        assert r_bad.returncode != 0, f"expected rejection for {bad}"
        err_doc = parse_json(r_bad.stdout)
        assert err_doc["ok"] is False
        assert err_doc["error"]["code"] != "OMF-E9001"


def test_capabilities_check_args_concurrent_static_unicode_and_ndjson(cli, fake_trio: Path) -> None:
    cmd_good = 'ffmpeg -i "I:\\音乐库\\01 Test Track.flac" -c:a aac -b:a 192k out.m4a'
    cmd_bad = "ffmpeg -i input.mp4 -c:v libx264_typo_nonexistent -vf unknown_filter_xyz out.mp4"

    r_json = cli.run(
        "--output-format",
        "json",
        "--detail",
        "standard",
        "capabilities",
        "check-args",
        "--dir",
        str(fake_trio),
        "--static-only",
        "--concurrency",
        "4",
        "--cmd",
        cmd_good,
        "--cmd",
        cmd_bad,
    )
    assert r_json.returncode == 0
    assert parse_json(r_json.stdout)["ok"] is True

    r_ndjson = cli.run(
        "--output-format",
        "ndjson",
        "capabilities",
        "check-args",
        "--dir",
        str(fake_trio),
        "--static-only",
        "--cmd",
        cmd_good,
        "--cmd",
        cmd_bad,
    )
    assert r_ndjson.returncode == 0
    frames = parse_ndjson(r_ndjson.stdout)
    assert frames[0]["type"] == "meta"
    assert frames[-1] == IsPartialDict(type="end", exit_code=0)


def test_preflight_targets_formats_where_and_negative_guards(cli, fake_trio: Path) -> None:
    r_targets = cli.run(
        "--output-format",
        "json",
        "--detail",
        "standard",
        "preflight",
        "--dir",
        str(fake_trio),
        "--codec",
        "libx264",
        "--decoder",
        "h264",
        "--filter",
        "scale",
        "--no-hardware",
    )
    assert r_targets.returncode == 0
    assert parse_json(r_targets.stdout)["ok"] is True

    r_fmt_ndjson = cli.run(
        "--output-format",
        "ndjson",
        "preflight",
        "--dir",
        str(fake_trio),
        "--codec",
        "libx264",
        "--format",
        "mp4",
        "--subtitle-mode",
        "none",
        "--no-hardware",
    )
    assert r_fmt_ndjson.returncode == 0
    frames = parse_ndjson(r_fmt_ndjson.stdout)
    assert frames[0] == IsPartialDict(type="meta", schema="omf.preflight/v2")
    assert frames[-1] == IsPartialDict(type="end", exit_code=0)

    r_where = cli.run(
        "--output-format",
        "json",
        "--where",
        'status == "supported" || status == "verified" || status == "declared_but_failed"',
        "preflight",
        "--dir",
        str(fake_trio),
        "--codec",
        "libx264",
        "--no-hardware",
    )
    assert r_where.returncode == 0
    assert parse_json(r_where.stdout)["ok"] is True

    negative_cases = [
        ["preflight", "--dir", str(fake_trio), "--format", "mp4"],
        ["preflight", "--dir", str(fake_trio), "--codec", "libx264", "--format", "mp4", "--subtitle-mode", "bogus"],
        ["preflight", "--dir", str(fake_trio), "--codec", "libx264", "--smb-max-rtt-ms", "-5"],
    ]
    for args in negative_cases:
        res = cli.run("--output-format", "json", *args)
        assert res.returncode != 0, f"expected failure for {args}"
        err_doc = parse_json(res.stdout)
        assert err_doc["ok"] is False
        assert err_doc["error"]["code"] != "OMF-E9001"
