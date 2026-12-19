"""Modular Python 3.15+ E2E tests for v1.4.0-pre2 human text view, dynamic full-JSON --where policy, preflight format_probes, CBOR-SEQ, and dynamic completion."""

from __future__ import annotations

import re
from pathlib import Path

import pytest

from contract_v2 import WireFormat
from v2_helpers import decode_single, decode_stream, new_rng, run_raw


def test_human_text_capabilities_detail_limit_cursor_and_reject_where(
    binary: Path,
    cli,
    fake_trio: Path,
) -> None:
    seed, rng = new_rng()
    limit = int(rng.integers(1, 3))
    env = cli.env()

    # Human text mode MUST reject --where with OMF-E1001 and guide to --match/--flags/--status or --output-format json.
    res_reject = run_raw(
        binary,
        [
            "capabilities",
            "encoders",
            "--dir",
            str(fake_trio),
            "--no-cache",
            "--output-format",
            "text",
            "--where",
            "media_type == 'audio'",
        ],
        env=env,
    )
    assert res_reject.returncode != 0, f"seed={seed} expected text mode to reject --where"
    err_txt = res_reject.stderr.decode()
    assert "OMF-E1001" in err_txt and "--match" in err_txt and "--output-format json" in err_txt

    # Full detail text view with --flags/--limit (human mode native filtering).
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
            "--flags",
            "Audio",
            "--limit",
            str(limit),
        ],
        env=env,
    )
    assert res.returncode == 0, f"seed={seed} stderr={res.stderr.decode()}"
    out = res.stdout.decode()
    assert "[Video" not in out, f"seed={seed} leaked video entry in audio --flags filter:\n{out}"
    assert "aac" in out, f"seed={seed} missing audio encoder:\n{out}"
    assert "command:" in out, f"seed={seed} missing command line in full detail:\n{out}"

    # Compact detail text view with --flags + --limit + cursor pagination.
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
            "--flags",
            "Audio",
            "--limit",
            str(limit),
        ],
        env=env,
    )
    assert res_compact.returncode == 0, f"seed={seed} stderr={res_compact.stderr.decode()}"
    compact_out = res_compact.stdout.decode()
    assert "[audio]" in compact_out, f"seed={seed} compact view missed audio entries:\n{compact_out}"
    assert "[video]" not in compact_out, f"seed={seed} compact view leaked video:\n{compact_out}"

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
                "--flags",
                "Audio",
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
    single_fmt = WireFormat.JSON
    stream_fmt = WireFormat.NDJSON
    env = cli.env()

    # 1. Text + --compact + --flags + --match + --limit (human mode without --where)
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
            "--limit",
            "2",
        ],
        env=env,
    )
    assert res_txt.returncode == 0, f"seed={seed} stderr={res_txt.stderr.decode()}"
    assert "aac" in res_txt.stdout.decode()
    assert "libx264" not in res_txt.stdout.decode()

    # 2. Single structured format (json) + --flags + --match + --where (defaults to --detail full)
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
            "--where",
            "media_type == 'audio' && hwaccel != true",
            "--limit",
            "2",
        ],
        env=env,
    )
    assert res_single.returncode == 0, f"seed={seed} stderr={res_single.stderr.decode()}"
    env_payload = decode_single(single_fmt, res_single.stdout)
    assert env_payload["detail"] == "full"
    entries = env_payload["data"]["items"]
    assert len(entries) >= 1
    assert all(e["name"] == "aac" or "aac" in e["name"] for e in entries)

    # 3. Streaming format (ndjson) + --flags + --where + explicit --detail full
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
            "full",
            "--where",
            "media_type == 'video'",
            "--limit",
            "2",
        ],
        env=env,
    )
    assert res_stream.returncode == 0, f"seed={seed} stderr={res_stream.stderr.decode()}"
    frames = decode_stream(stream_fmt, res_stream.stdout)
    assert frames[0]["detail"] == "full"
    items = [f for f in frames if f.get("type") == "item"]
    assert len(items) >= 1
    assert all(f["item"]["name"] != "aac" for f in items)

    # 4. --where must reject cbor, cbor-seq, and --detail compact|standard with OMF-E1001.
    rejected_matrix = [
        ["--output-format", "cbor", "--where", "media_type == 'audio'"],
        ["--output-format", "cbor-seq", "--where", "media_type == 'audio'"],
        ["--output-format", "json", "--detail", "compact", "--where", "media_type == 'audio'"],
        ["--output-format", "ndjson", "--detail", "standard", "--where", "media_type == 'audio'"],
    ]
    for extra in rejected_matrix:
        res_bad = run_raw(
            binary,
            ["capabilities", "encoders", "--dir", str(fake_trio), "--no-cache", *extra],
            env=env,
        )
        assert res_bad.returncode != 0, f"expected rejection for {extra}"
        combined = res_bad.stdout + res_bad.stderr
        assert b"OMF-E1001" in combined, f"expected OMF-E1001 for {extra}, got {combined!r}"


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


def test_provider_hardware_structured_where_and_cbor_seq_atomic_output(
    binary: Path,
    cli,
    tmp_path: Path,
) -> None:
    env = cli.env()
    out_json = tmp_path / "providers_filtered.json"
    res = run_raw(
        binary,
        [
            "provider",
            "list",
            "--output-format",
            "json",
            "--detail",
            "full",
            "--where",
            "id == 'official' && 'stable' in channels",
            "--limit",
            "1",
            "--output",
            str(out_json),
        ],
        env=env,
    )
    assert res.returncode == 0, res.stderr.decode()
    assert out_json.exists()
    payload = decode_single(WireFormat.JSON, out_json.read_bytes())
    assert payload["ok"] is True
    assert len(payload["data"]["providers"]) == 1
    assert payload["data"]["providers"][0]["id"] == "official"
    assert payload["data"]["providers"][0]["redistributable"] is True

    # CBOR-SEQ atomic file output (safe alternative to TTY).
    out_cbor_seq = tmp_path / "providers.cborseq"
    res_cbor = run_raw(
        binary,
        [
            "provider",
            "list",
            "--output-format",
            "cbor-seq",
            "--detail",
            "standard",
            "--output",
            str(out_cbor_seq),
        ],
        env=env,
    )
    assert res_cbor.returncode == 0, res_cbor.stderr.decode()
    assert out_cbor_seq.exists()
    frames = decode_stream(WireFormat.CBOR_SEQ, out_cbor_seq.read_bytes())
    assert frames[0]["type"] == "meta"
    assert frames[-1]["type"] == "end"
    assert any(f.get("type") == "item" and f["item"]["id"] == "official" for f in frames)

    # Hardware structured JSON view with dynamic composite --where (omitted --detail defaults to full).
    res_hw = run_raw(
        binary,
        [
            "hardware",
            "--no-runtime-probe",
            "--output-format",
            "json",
            "--where",
            "cpu.physical_cores >= 1 && host.os != ''",
        ],
        env=env,
    )
    assert res_hw.returncode == 0, res_hw.stderr.decode()
    hw_payload = decode_single(WireFormat.JSON, res_hw.stdout)
    assert hw_payload["ok"] is True
    assert hw_payload["detail"] == "full"
    assert hw_payload["data"]["cpu"]["physical_cores"] >= 1

    # Unmatched hardware composite --where returns explicit data: null in JSON.
    res_hw_none = run_raw(
        binary,
        [
            "hardware",
            "--no-runtime-probe",
            "--output-format",
            "json",
            "--where",
            "cpu.physical_cores > 999999",
        ],
        env=env,
    )
    assert res_hw_none.returncode == 0, res_hw_none.stderr.decode()
    hw_none = decode_single(WireFormat.JSON, res_hw_none.stdout)
    assert hw_none["ok"] is True
    assert hw_none["detail"] == "full"
    assert hw_none["data"] is None


def test_where_unknown_field_hints_and_non_filterable_rejection(
    binary: Path,
    cli,
    fake_trio: Path,
) -> None:
    env = cli.env()
    # Unknown field in structured provider list --where must fail with OMF-E1001 + field guide.
    res = run_raw(
        binary,
        [
            "provider",
            "list",
            "--output-format",
            "json",
            "--where",
            "flag == 'x'",
        ],
        env=env,
    )
    assert res.returncode != 0
    err_payload = decode_single(WireFormat.JSON, res.stdout)
    assert err_payload["ok"] is False
    assert err_payload["error"]["code"] == "OMF-E1001"
    assert "available fields:" in err_payload["error"]["cause"]
    assert "channels" in err_payload["error"]["cause"]
    assert "use `'val' in field`" in err_payload["error"]["cause"]

    # Unquoted identifier inside preflight list comparison must return list-field guidance.
    res_preflight_err = run_raw(
        binary,
        [
            "preflight",
            "--dir",
            str(fake_trio),
            "--no-cache",
            "--codecs",
            "libx264+aac",
            "--format",
            "avi",
            "--output-format",
            "ndjson",
            "--where",
            "format == 'avi' && encoders == [libx264]",
        ],
        env=env,
    )
    assert res_preflight_err.returncode != 0
    preflight_frames = decode_stream(WireFormat.NDJSON, res_preflight_err.stdout)
    assert preflight_frames[0]["type"] == "error"
    assert preflight_frames[0]["error"]["code"] == "OMF-E1001"
    cause = preflight_frames[0]["error"]["cause"]
    assert "list fields (encoders, media_types) use `'val' in field`" in cause
    assert "'libx264' in encoders" in cause

    # Non-filterable commands (version, capabilities all, capabilities topic) must reject --where with OMF-E1001.
    for cmd_args in [
        ["version", "--output-format", "json", "--where", "version != ''"],
        [
            "capabilities",
            "all",
            "--dir",
            str(fake_trio),
            "--no-cache",
            "--output-format",
            "json",
            "--where",
            "name == 'aac'",
        ],
        [
            "capabilities",
            "topic",
            "encoder=aac",
            "--dir",
            str(fake_trio),
            "--no-cache",
            "--output-format",
            "json",
            "--where",
            "name == 'aac'",
        ],
    ]:
        res_nf = run_raw(binary, cmd_args, env=env)
        assert res_nf.returncode != 0, f"expected OMF-E1001 for {cmd_args}"
        payload = decode_single(WireFormat.JSON, res_nf.stdout)
        assert payload["ok"] is False
        assert payload["error"]["code"] == "OMF-E1001"

    # Legacy --json with --where must also fail with OMF-E1001 (never silently ignore).
    res_legacy = run_raw(
        binary,
        ["provider", "list", "--json", "--where", "id == 'official'"],
        env=env,
    )
    assert res_legacy.returncode != 0
    assert "OMF-E1001" in res_legacy.stdout.decode()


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
            ["preflight", "--where", "", "--generate-shell-completion"],
            ["verified == true && kind == 'encoder'", "format == 'avi' && 'libx264' in encoders", "format:", "encoders:"],
        ),
        (
            ["hardware", "--where", "", "--generate-shell-completion"],
            ["any(gpus, .vendor == 'nvidia') && 'nvenc' in candidate_backends", "candidate_backends:", "dedicated_vram_mib:"],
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
