"""Modular Python 3.15+ E2E tests for v1.4.0-pre2 human text view, dynamic full-JSON --where policy, preflight format_probes, CBOR-SEQ, and dynamic completion."""

from __future__ import annotations

import re
from pathlib import Path

import pytest

from contract_v2 import WireFormat
from v2_helpers import decode_single, decode_stream, new_rng, run_raw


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

    # Hardware structured JSON view with dynamic composite --where (omitted --detail defaults to compact).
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
    assert hw_payload["detail"] == "compact"
    assert hw_payload["data"]["cpu"]["physical_cores"] >= 1

    # Unmatched hardware composite --where returns explicit data: null in JSON.
    res_hw_none = run_raw(
        binary,
        [
            "hardware",
            "--no-runtime-probe",
            "--output-format",
            "json",
            "--detail",
            "full",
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
    assert "available item fields (detail=compact):" in err_payload["error"]["cause"]
    assert "--detail full" in err_payload["error"]["cause"]

    # Unquoted identifier inside preflight list comparison must return dynamic list-field guidance.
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
    assert "list fields" in cause and "encoders" in cause
    assert "'val' in field" in cause

    # v1.4.0-pre3: version supports dynamic document-level --where.
    res_ver = run_raw(binary, ["version", "--output-format", "json", "--where", "version != ''"], env=env)
    assert res_ver.returncode == 0, res_ver.stderr.decode()
    ver_payload = decode_single(WireFormat.JSON, res_ver.stdout)
    assert ver_payload["ok"] is True and ver_payload["data"]["version"] != ""

    # Unknown field on capabilities all/topic still fails with OMF-E1001 + dynamic document field hints.
    for cmd_args in [
        [
            "capabilities",
            "all",
            "--dir",
            str(fake_trio),
            "--no-cache",
            "--output-format",
            "json",
            "--where",
            "nonexistent_field == 'aac'",
        ],
        [
            "capabilities",
            "topic",
            "basic",
            "--dir",
            str(fake_trio),
            "--no-cache",
            "--output-format",
            "json",
            "--where",
            "nonexistent_field == 'aac'",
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
