"""Syrupy snapshot regression tests for stable CLI JSON and completion contracts."""
from __future__ import annotations

from pathlib import Path

import pytest
from helpers import assert_result

pytestmark = [pytest.mark.snapshot, pytest.mark.regression, pytest.mark.e2e]


def _normalize_version_payload(data: dict) -> dict:
    """Mask host/build-specific fields while locking the v1 contract shape."""
    return {
        "name": data.get("name", "v2"),
        "has_version": bool(data.get("version")),
        "has_go_version": bool(data.get("go_version")),
        "has_os": bool(data.get("os")),
        "has_arch": bool(data.get("arch")),
        "keys": sorted(data.keys()),
    }


def _normalize_provider_list(data: dict) -> dict:
    return {
        "name": data.get("name", "v2"),
        "providers": [
            {
                "id": p["id"],
                "builtin": p.get("builtin"),
                "mode": p.get("mode"),
                "channel": p.get("channel"),
            }
            for p in data.get("providers", [])
        ],
    }


def test_snapshot_version_contract(cli, snapshot):
    data = assert_result(cli.run("version", "--output-format", "json", "--detail", "full"), "version", "onemoreffmpeg.version/v1")
    assert _normalize_version_payload(data) == snapshot


def test_snapshot_provider_list_contract(cli, snapshot):
    data = assert_result(
        cli.run("provider", "list", "--output-format", "json", "--detail", "full"),
        "provider.list",
        "onemoreffmpeg.provider-list/v1",
    )
    assert _normalize_provider_list(data) == snapshot


def test_snapshot_capabilities_format_alias_and_flags(cli, fake_trio: Path, snapshot):
    env = cli.env(
        OMF_FAKE_STDOUT_FORMATS=(
            "File formats:\n"
            " D. = Demuxing supported\n"
            " .E = Muxing supported\n"
            " --\n"
            "  E matroska        Matroska\n"
            " D  matroska,webm   Matroska / WebM\n"
            " DE mp4             MP4 (MPEG-4 Part 14)\n"
        ),
        OMF_FAKE_STDOUT_FILTERS=(
            "Filters:\n"
            "  T.. = Timeline support\n"
            "  .S. = Slice threading\n"
            "  ..C = Command support\n"
            " --\n"
            " TSC scale            V->V       Scale the input video size.\n"
            " T.. yadif            V->V       Deinterlace the input image.\n"
            " ..C volume           A->A       Change input volume.\n"
        ),
    )
    fmt = assert_result(
        cli.run("capabilities", "formats", "--dir", str(fake_trio), "--match", ".mkv", "--output-format", "json", "--detail", "full", env=env),
        "capabilities",
        "onemoreffmpeg.capability-list/v1",
    )
    flt = assert_result(
        cli.run("capabilities", "filters", "--dir", str(fake_trio), "--flags", "Video,Timeline", "--output-format", "json", "--detail", "full", env=env),
        "capabilities",
        "onemoreffmpeg.capability-list/v1",
    )
    normalized = {
        "formats_kind": fmt["kind"],
        "formats_entries": [{"name": e["name"], "flags": e["flags"]} for e in fmt["items"]],
        "formats_match_hints": fmt.get("match_hints", []),
        "filters_kind": flt["kind"],
        "filters_entries": [{"name": e["name"], "flags": e["flags"]} for e in flt["items"]],
    }
    assert normalized == snapshot


@pytest.mark.parametrize("shell_name", ["bash", "fish", "powershell"])
def test_snapshot_completion_script_headers(cli, shell_name: str, snapshot):
    res = cli.run("completion", shell_name)
    assert res.returncode == 0, res.stderr
    lines = [line.strip() for line in res.stdout.splitlines() if line.strip()]
    summary = {
        "shell": shell_name,
        "non_empty": len(lines) > 5,
        "mentions_binary": any("one-more-ffmpeg" in line for line in lines),
        "mentions_complete_flag": any("--generate-shell-completion" in line for line in lines),
        "first_line": lines[0] if lines else "",
    }
    assert summary == snapshot
