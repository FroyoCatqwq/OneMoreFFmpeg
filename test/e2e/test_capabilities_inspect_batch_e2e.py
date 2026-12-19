"""Dedicated E2E tests for graduated `capabilities inspect` and `capabilities batch`."""
from __future__ import annotations

import json
import os
import shutil
import subprocess
from pathlib import Path

import pytest
from helpers import assert_error, assert_result

pytestmark = pytest.mark.e2e


def test_capabilities_inspect_graduated_and_wrong_filter_option(cli, fake_trio: Path):
    # Help output no longer labels inspect/batch itself as experimental
    # (global options such as --where carry their own [EXPERIMENTAL] tag).
    for sub in ("inspect", "batch"):
        res = cli.run("capabilities", sub, "--help")
        assert res.returncode == 0, res.stderr
        cmd_help = res.stdout.split("GLOBAL OPTIONS:", 1)[0]
        assert "experimental" not in cmd_help.lower()

    # Wrong option attached to crop (`crop=640:480:round=down`): strictly aligns
    # with real FFmpeg (found=false + OMF-W1002 + dynamic fps.round=down enum hint).
    wrong = assert_result(
        cli.run("capabilities", "inspect", "-vf", "yadif,crop=640:480:round=down",
                "--dir", str(fake_trio), "--no-cache", "--output-format", "json", "--detail", "full"),
        "capabilities", "onemoreffmpeg.capability-inspect/v1",
    )
    assert "experimental" not in wrong
    assert wrong["found"] is False
    assert wrong["items"][0]["found"] is False
    assert "1 invalid parameter(s)" in wrong["items"][0]["summary"]
    crop_node = wrong["items"][0]["filters"][1]
    assert crop_node["name"] == "crop" and crop_node["found"] is True
    assert crop_node["params"][2]["matched"] is False
    assert 'belongs to filter "fps"' in crop_node["params"][2]["note"]
    assert "enum: down = 2" in crop_node["params"][2]["note"]
    assert "crop=640:480,fps=15:round=down" in crop_node["hint"]
    assert any(w["code"] == "OMF-W1002" for w in wrong["warnings"])

    wrong_human = cli.run("capabilities", "inspect", "-vf", "yadif,crop=640:480:round=down",
                          "--dir", str(fake_trio))
    assert wrong_human.returncode == 0, wrong_human.stderr
    assert "experimental" not in wrong_human.stdout.lower()
    assert "(invalid parameters)" in wrong_human.stdout
    assert "enum: down = 2" in wrong_human.stdout

    # Comma-separated `,round=down` dynamically resolves fps.round=down too.
    comma = assert_result(
        cli.run("capabilities", "inspect", "-vf", "yadif,crop=640:480,round=down",
                "--dir", str(fake_trio), "--no-cache", "--output-format", "json", "--detail", "full"),
        "capabilities", "onemoreffmpeg.capability-inspect/v1",
    )
    assert comma["found"] is False
    filters = comma["items"][0]["filters"]
    assert [f["name"] for f in filters] == ["yadif", "crop", "round"]
    assert [p["option"]["name"] for p in filters[1]["params"]] == ["out_w", "out_h"]
    assert filters[2]["found"] is False
    assert 'belongs to filter "fps"' in filters[2]["hint"]
    assert "enum: down = 2" in filters[2]["hint"]


def test_capabilities_inspect_compound_pipeline_and_raw(cli, fake_trio: Path):
    full = assert_result(
        cli.run("capabilities", "inspect",
                "-vf", "yadif,crop=640:480,fps=15:round=down",
                "-c:v", "libx264", "-c:a", "copy", "-f", "mp4",
                "-bsf:v", "h264_mp4toannexb", "-pix_fmt", "yuv420p", "-hwaccel", "cuda", "-y",
                "--dir", str(fake_trio), "--output-format", "json", "--detail", "full"),
        "capabilities", "onemoreffmpeg.capability-inspect/v1",
    )
    assert "experimental" not in full
    assert full["found"] is True
    assert len(full["items"]) == 8
    fps_node = full["items"][0]["filters"][2]
    assert fps_node["name"] == "fps"
    assert "enum: down = 2" in fps_node["params"][1]["note"]
    assert full["items"][1]["component_topic"] == "encoder=libx264"
    assert "stream copy" in full["items"][2]["summary"]
    assert full["items"][3]["component_topic"] == "format=mp4"
    assert full["items"][4]["component_topic"] == "bsf=h264_mp4toannexb"
    assert full["items"][5]["list_kind"] == "pixel_formats"
    assert full["items"][6]["list_kind"] == "hwaccels"
    assert full["items"][7]["kind"] == "flag"
    # Raw FFmpeg output is omitted unless --raw is requested.
    assert "raw" not in full["items"][0]["filters"][0]["help"]

    # Alias `expr` + --raw preserves nested FFmpeg raw output.
    raw_res = assert_result(
        cli.run("capabilities", "expr", "-vf", "yadif", "--dir", str(fake_trio), "--raw", "--output-format", "json", "--detail", "full"),
        "capabilities", "onemoreffmpeg.capability-inspect/v1",
    )
    assert raw_res["found"] is True
    assert raw_res["items"][0]["filters"][0]["help"].get("raw")

    # Empty expression returns OMF-E7001.
    assert_error(cli.run("capabilities", "inspect", "--dir", str(fake_trio), "--output-format", "json", "--detail", "full"), "OMF-E7001", 2)


def test_capabilities_batch_all_modes_and_errors(cli, fake_trio: Path):
    # Mixed shorthand + flag forms + duplicate coalescing + --all
    batch = assert_result(
        cli.run("capabilities", "batch",
                "encoders,decoders",
                "encoder=libx264,decoder=wmv3",
                "topic:formats,format=mp4",
                "[-bufsize|-crf]",
                "--options", "basic",
                "--inspect", "-vf yadif,crop=640:480,fps=15:round=down",
                "--list", "encoders",
                "--all",
                "--dir", str(fake_trio), "--output-format", "json", "--detail", "full"),
        "capabilities", "onemoreffmpeg.capability-batch/v1",
    )
    assert "experimental" not in batch
    assert batch["total"] == 11
    assert batch["succeeded"] == 11
    assert batch["failed"] == 0
    kinds = [item["kind"] for item in batch["items"]]
    assert {"all", "list", "topic", "options", "common-args", "inspect"} <= set(kinds)
    for idx, item in enumerate(batch["items"]):
        assert item["index"] == idx
        assert item["ok"] is True

    # --match filtering inside batch + clean human rendering (no [experimental] banner)
    human = cli.run("capabilities", "batch", "encoders,decoders", "encoder=libx264,decoder=wmv3",
                    "--match", "h264", "--dir", str(fake_trio))
    assert human.returncode == 0, human.stderr
    assert "experimental" not in human.stdout.lower()
    assert "batch: 4 queries (succeeded=4, failed=0" in human.stdout
    assert "=== [1/4] list:encoders" in human.stdout
    assert "=== [4/4] topic:decoder=wmv3" in human.stdout

    # Validation errors on empty or invalid batch queries
    assert_error(cli.run("capabilities", "batch", "--dir", str(fake_trio), "--output-format", "json", "--detail", "full"), "OMF-E7001", 2)
    assert_error(cli.run("capabilities", "batch", "--list", "not_a_kind", "--dir", str(fake_trio), "--output-format", "json", "--detail", "full"), "OMF-E7005", 2)

    # Comma-separated bracket syntax works equivalently to pipe-separated syntax.
    comma_batch = assert_result(
        cli.run("capabilities", "batch", "common-args:[-bufsize,-crf]", "--dir", str(fake_trio), "--output-format", "json", "--detail", "full"),
        "capabilities", "onemoreffmpeg.capability-batch/v1",
    )
    assert comma_batch["succeeded"] == 1
    assert comma_batch["items"][0]["help"]["queries"] == ["-bufsize", "-crf"]


@pytest.mark.skipif(os.name != "nt", reason="Windows PowerShell alias pipe-argument test")
def test_windows_powershell_native_alias_preserves_pipe_in_batch_args(cli, fake_trio: Path, tmp_path: Path):
    """Verify invoking a versioned binary via managed NTFS `one-more-ffmpeg.exe`
    hardlink in Windows PowerShell 5.1 (and pwsh 7 if installed) preserves `|`
    inside quoted arguments like `"common-args:[-bufsize|-crf]"` without cmd.exe
    splitting on `|`."""
    alias_dir = tmp_path / "omf-alias"
    alias_dir.mkdir()
    versioned = alias_dir / "one-more-ffmpeg-v1.3.3-windows-amd64.exe"
    shutil.copy2(cli._binary, versioned)
    alias_exe = alias_dir / "one-more-ffmpeg.exe"
    os.link(versioned, alias_exe)

    env = cli.env()
    env["PATH"] = str(alias_dir) + os.pathsep + env.get("PATH", "")

    shells = []
    for candidate in ("powershell.exe", "pwsh.exe"):
        resolved = shutil.which(candidate)
        if resolved:
            shells.append(resolved)
    assert shells, "expected at least powershell.exe on Windows"

    ps_cmd = (
        f'one-more-ffmpeg capabilities batch list:encoders,formats topic:format=mp4 '
        f'"common-args:[-bufsize|-crf]" "inspect:-vf yadif,crop=640:480" '
        f'--dir "{fake_trio}" --output-format json --detail full'
    )
    for shell_bin in shells:
        proc = subprocess.run(
            [shell_bin, "-NoProfile", "-Command", ps_cmd],
            env=env,
            capture_output=True,
            text=True,
            encoding="utf-8",
            timeout=30,
        )
        assert proc.returncode == 0, f"{shell_bin} failed: stdout={proc.stdout!r} stderr={proc.stderr!r}"
        payload = json.loads(proc.stdout)
        assert payload["ok"] is True
        assert payload["data"]["total"] == 5
        assert payload["data"]["succeeded"] == 5
        assert payload["data"]["failed"] == 0


def test_capabilities_check_args_concurrent_and_errors(cli, fake_trio: Path):
    env = cli.env(
        OMF_FAKE_STDOUT_ENCODERS=(
            "Encoders:\n V..... = Video\n A..... = Audio\n ------\n"
            " V....D libx264 H.264 encoder\n A....D aac AAC encoder\n"
        ),
    )
    checked = assert_result(
        cli.run(
            "capabilities", "check-args",
            "--dir", str(fake_trio),
            "--no-cache",
            "--static-only",
            "--concurrency", "2",
            "--cmd", "ffmpeg -i in.mp4 -c:v libx264 -c:a aac out.mp4",
            "--cmd", "-vf yadif,crop=640:480,round=down",
            "--cmd", "ffmpeg -i in.mp4 -hwaccel cuda -c:v libx264 out.mp4",
            "--output-format", "json", "--detail", "full",
            env=env,
        ),
        "capabilities",
        "onemoreffmpeg.capability-check-args/v1",
    )
    assert checked["total"] == 3
    assert checked["valid"] == 1
    assert checked["invalid"] == 2
    assert checked["results"][0]["valid"] is True
    assert checked["results"][1]["valid"] is False
    assert "fps=15:round=down" in checked["results"][1]["suggested_command"]
    assert checked["results"][2]["diagnostics"][0]["code"] == "flag_placement"

    # Empty check-args returns OMF-E7001.
    assert_error(cli.run("capabilities", "check-args", "--dir", str(fake_trio), "--output-format", "json", "--detail", "full"), "OMF-E7001", 2)
