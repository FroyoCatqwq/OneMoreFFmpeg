"""Modular Python 3.15+ E2E tests for v1.4.0-pre3 human text view, --match/--flags/--where composition, and dynamic completion."""

from __future__ import annotations

import re
from pathlib import Path

import pytest

from contract_v2 import WireFormat
from v2_helpers import decode_single, decode_stream, new_rng, run_raw


def _require_fake_or_system_ffmpeg(
    binary: Path,
    isolated_env: dict[str, str],
    fake_ffmpeg_dir: Path | None = None,
) -> list[str]:
    if fake_ffmpeg_dir is not None:
        return ["--dir", str(fake_ffmpeg_dir), "--no-cache"]
    return []


def test_human_text_capabilities_where_detail_limit_and_cursor(
    binary: Path,
    cli,
    fake_trio: Path,
) -> None:
    seed, rng = new_rng()
    limit = int(rng.integers(1, 3))
    env = cli.env()

    # Full detail text view with --where + --limit (user repro scenario).
    res = run_raw(
        binary,
        [
            "capabilities",
            "encoders",
            "--dir",
            str(fake_trio),
            "--no-cache",
            "--output-format",
            "text",
            "--detail",
            "full",
            "--where",
            "media_type == 'audio'",
            "--limit",
            str(limit),
        ],
        env=env,
    )
    assert res.returncode == 0, f"seed={seed} stderr={res.stderr.decode()}"
    out = res.stdout.decode()
    assert "[Video" not in out, f"seed={seed} leaked video entry in audio filter:\n{out}"
    assert "aac" in out, f"seed={seed} missing audio encoder:\n{out}"
    assert "command:" in out, f"seed={seed} missing command line in full detail:\n{out}"

    # Compact detail text view must still evaluate --where against full fields before projecting.
    res_compact = run_raw(
        binary,
        [
            "capabilities",
            "encoders",
            "--dir",
            str(fake_trio),
            "--no-cache",
            "--output-format",
            "text",
            "--detail",
            "compact",
            "--where",
            "media_type == 'audio'",
            "--limit",
            str(limit),
        ],
        env=env,
    )
    assert res_compact.returncode == 0, f"seed={seed} stderr={res_compact.stderr.decode()}"
    compact_out = res_compact.stdout.decode()
    assert "[audio]" in compact_out, f"seed={seed} compact view missed audio entries:\n{compact_out}"
    assert "[video]" not in compact_out, f"seed={seed} compact view leaked video:\n{compact_out}"

    # Cursor pagination in text view if a next cursor was emitted.
    m = re.search(r"cursor:\s*(\S+)", compact_out)
    if m:
        res_p2 = run_raw(
            binary,
            [
                "capabilities",
                "encoders",
                "--dir",
                str(fake_trio),
                "--no-cache",
                "--output-format",
                "text",
                "--detail",
                "compact",
                "--where",
                "media_type == 'audio'",
                "--limit",
                str(limit),
                "--cursor",
                m.group(1),
            ],
            env=env,
        )
        assert res_p2.returncode == 0, f"seed={seed} stderr={res_p2.stderr.decode()}"
        assert "[video]" not in res_p2.stdout.decode()


def test_match_flags_compact_and_where_compose_across_formats(
    binary: Path,
    cli,
    fake_trio: Path,
) -> None:
    seed, rng = new_rng()
    single_fmt = WireFormat(str(rng.choice(["json", "cbor"])))
    stream_fmt = WireFormat(str(rng.choice(["ndjson", "cbor-seq"])))
    env = cli.env()

    # 1. Text + --compact + --flags + --match + --where + --limit
    res_txt = run_raw(
        binary,
        [
            "capabilities",
            "encoders",
            "--dir",
            str(fake_trio),
            "--no-cache",
            "--compact",
            "--flags",
            "Audio",
            "--match",
            "aac",
            "--where",
            "media_type == 'audio' && hwaccel != true",
            "--limit",
            "2",
        ],
        env=env,
    )
    assert res_txt.returncode == 0, f"seed={seed} stderr={res_txt.stderr.decode()}"
    assert "aac" in res_txt.stdout.decode()
    assert "libx264" not in res_txt.stdout.decode()

    # 2. Single structured format (json/cbor) + --flags + --match + --where + --detail compact
    res_single = run_raw(
        binary,
        [
            "capabilities",
            "encoders",
            "--dir",
            str(fake_trio),
            "--no-cache",
            "--flags",
            "Audio",
            "--match",
            "aac",
            "--output-format",
            single_fmt.value,
            "--detail",
            "compact",
            "--where",
            "media_type == 'audio'",
            "--limit",
            "2",
        ],
        env=env,
    )
    assert res_single.returncode == 0, f"seed={seed} stderr={res_single.stderr.decode()}"
    env_payload = decode_single(single_fmt, res_single.stdout)
    entries = env_payload["data"]["items"]
    assert len(entries) >= 1
    assert all(e["name"] == "aac" or "aac" in e["name"] for e in entries)

    # 3. Streaming format (ndjson/cbor-seq) + --flags + --where
    res_stream = run_raw(
        binary,
        [
            "capabilities",
            "encoders",
            "--dir",
            str(fake_trio),
            "--no-cache",
            "--flags",
            "Video",
            "--output-format",
            stream_fmt.value,
            "--detail",
            "compact",
            "--where",
            "media_type == 'video'",
            "--limit",
            "2",
        ],
        env=env,
    )
    assert res_stream.returncode == 0, f"seed={seed} stderr={res_stream.stderr.decode()}"
    frames = decode_stream(stream_fmt, res_stream.stdout)
    items = [f for f in frames if f.get("type") == "item"]
    assert len(items) >= 1
    assert all(f["item"]["name"] != "aac" for f in items)


def test_demuxers_not_misclassified_as_data_media_type(
    binary: Path,
    cli,
    fake_trio: Path,
) -> None:
    env = cli.env()
    res = run_raw(
        binary,
        [
            "capabilities",
            "demuxers",
            "--dir",
            str(fake_trio),
            "--no-cache",
            "--output-format",
            "json",
            "--detail",
            "full",
            "--where",
            "media_type == 'data'",
        ],
        env=env,
    )
    assert res.returncode == 0, res.stderr.decode()
    payload = decode_single(WireFormat.JSON, res.stdout)
    assert payload["data"].get("items", []) == [], f"demuxers misclassified as data: {payload}"


def test_provider_hardware_detect_text_where_and_atomic_output(
    binary: Path,
    cli,
    tmp_path: Path,
) -> None:
    env = cli.env()
    out_file = tmp_path / "providers_filtered.txt"
    res = run_raw(
        binary,
        [
            "provider",
            "list",
            "--output-format",
            "text",
            "--detail",
            "full",
            "--where",
            "id == 'official' && 'stable' in channels",
            "--limit",
            "1",
            "--output",
            str(out_file),
        ],
        env=env,
    )
    assert res.returncode == 0, res.stderr.decode()
    assert out_file.exists()
    content = out_file.read_text(encoding="utf-8")
    assert "official" in content
    assert "redistributable=true" in content

    # Hardware text view with --where + --limit.
    res_hw = run_raw(
        binary,
        [
            "hardware",
            "--no-runtime-probe",
            "--output-format",
            "text",
            "--detail",
            "compact",
            "--where",
            "vendor != ''",
            "--limit",
            "2",
        ],
        env=env,
    )
    assert res_hw.returncode == 0, res_hw.stderr.decode()
    assert "gpus=" in res_hw.stdout.decode()


def test_where_unknown_field_hints_and_non_filterable_rejection(
    binary: Path,
    cli,
) -> None:
    env = cli.env()
    # Unknown field in provider list --where must fail with OMF-E1001 + field guide.
    res = run_raw(
        binary,
        [
            "provider",
            "list",
            "--output-format",
            "text",
            "--where",
            "flag == 'x'",
        ],
        env=env,
    )
    assert res.returncode != 0
    err = res.stderr.decode()
    assert "OMF-E1001" in err
    assert "available fields:" in err
    assert "channels" in err

    # Non-filterable command (version) must reject --where with OMF-E1001.
    res_ver = run_raw(
        binary,
        [
            "version",
            "--output-format",
            "json",
            "--where",
            "version != ''",
        ],
        env=env,
    )
    assert res_ver.returncode != 0
    payload = decode_single(WireFormat.JSON, res_ver.stdout)
    assert payload["ok"] is False
    assert payload["error"]["code"] == "OMF-E1001"


@pytest.mark.parametrize(
    ("args", "expected_items"),
    [
        (
            ["provider", "list", "--output-format", "", "--generate-shell-completion"],
            ["text:", "json:", "ndjson:", "cbor:", "cbor-seq:"],
        ),
        (
            ["provider", "list", "--detail", "", "--generate-shell-completion"],
            ["compact:", "standard:", "full:"],
        ),
        (
            ["provider", "list", "--where", "", "--generate-shell-completion"],
            ["id == 'official'", "channels:", "redistributable:"],
        ),
        (
            ["capabilities", "encoders", "--output-format=cb", "--generate-shell-completion"],
            ["--output-format=cbor:", "--output-format=cbor-seq:"],
        ),
        (
            ["capabilities", "encoders", "--where", "", "--generate-shell-completion"],
            ["media_type == 'audio'", "hwaccel:", "flags:"],
        ),
        (
            ["hardware", "--where", "", "--generate-shell-completion"],
            ["dedicated_vram_mib:", "vendor == 'nvidia'"],
        ),
        (
            ["detect", "--where", "", "--generate-shell-completion"],
            ["sources:", "status == 'ok'"],
        ),
    ],
)
def test_dynamic_shell_completion_for_v2_flags(
    binary: Path,
    cli,
    args: list[str],
    expected_items: list[str],
) -> None:
    res = run_raw(binary, args, env=cli.env())
    assert res.returncode == 0, res.stderr.decode()
    out = res.stdout.decode()
    for item in expected_items:
        assert item in out, f"missing {item!r} in completion output:\n{out}"
