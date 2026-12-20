"""Module-aligned smoke, audit regression, and v1.4 NDJSON contract tests."""
from __future__ import annotations

import json
from pathlib import Path

import pytest
from helpers import assert_error, assert_result

# --- Smoke matrix (fast verification across every core module) ---


@pytest.mark.smoke
@pytest.mark.e2e
def test_smoke_cli_help_and_version(cli):
    res_help = cli.run("--help")
    assert res_help.returncode == 0
    assert "one-more-ffmpeg" in res_help.stdout

    data = assert_result(cli.run("version", "--output-format", "json", "--detail", "full"), "version", "onemoreffmpeg.version/v1")
    assert data["version"]


@pytest.mark.smoke
@pytest.mark.e2e
def test_smoke_provider_offline_and_doctor(cli):
    plist = assert_result(cli.run("provider", "list", "--output-format", "json", "--detail", "full"), "provider.list", "onemoreffmpeg.provider-list/v1")
    assert any(p["id"] == "official" for p in plist["providers"])

    doc = assert_result(cli.run("doctor", "--output-format", "json", "--detail", "full"), "doctor", "onemoreffmpeg.doctor/v1")
    assert "checks" in doc


@pytest.mark.smoke
@pytest.mark.e2e
def test_smoke_hardware_host_inventory(cli):
    hw = assert_result(cli.run("hardware", "--output-format", "json", "--detail", "full"), "hardware", "onemoreffmpeg.hardware/v1")
    assert hw["host"]["os"]
    assert hw["cpu"]["logical_cores"] >= 1
    assert hw["memory"]["total_mib"] > 0


@pytest.mark.smoke
@pytest.mark.e2e
def test_smoke_capabilities_small_probe(cli, fake_trio: Path):
    env = cli.env(
        OMF_FAKE_STDOUT_FORMATS=(
            "File formats:\n D. = Demuxing supported\n .E = Muxing supported\n --\n"
            "  E matroska        Matroska\n"
            " DE mp4             MP4 (MPEG-4 Part 14)\n"
        )
    )
    caps = assert_result(
        cli.run("capabilities", "formats", "--dir", str(fake_trio), "--match", "mkv", "--output-format", "json", "--detail", "full", env=env),
        "capabilities",
        "onemoreffmpeg.capability-list/v1",
    )
    assert any(e["name"] == "matroska" for e in caps["items"])


@pytest.mark.smoke
@pytest.mark.e2e
def test_smoke_preflight_targeted_software_encoder(cli, fake_trio: Path):
    env = cli.env(
        OMF_FAKE_STDOUT_ENCODERS=(
            "Encoders:\n V..... = Video\n ------\n"
            " VFS..D libx264              libx264 H.264 / AVC (codec h264)\n"
        )
    )
    pf = assert_result(
        cli.run("preflight", "--dir", str(fake_trio), "--codec", "libx264", "--output-format", "json", "--detail", "full", env=env),
        "preflight",
        "onemoreffmpeg.preflight/v1",
    )
    assert pf["summary"]["total"] == 1
    assert pf["summary"]["supported"] == 1


@pytest.mark.smoke
@pytest.mark.e2e
@pytest.mark.parametrize("shell_name", ["bash", "zsh", "fish", "powershell", "pwsh"])
def test_smoke_shell_completion_generation(cli, shell_name: str):
    res = cli.run("completion", shell_name)
    assert res.returncode == 0, res.stderr
    assert "one-more-ffmpeg" in res.stdout


# --- Audit P1 regression: malformed --flags expressions strictly rejected ---


@pytest.mark.regression
@pytest.mark.e2e
@pytest.mark.parametrize("bad_flags", ["Video,,Timeline", ",Video", "Video,"])
def test_audit_p1_flags_filter_rejects_empty_tokens(cli, fake_trio: Path, bad_flags: str):
    env = cli.env(
        OMF_FAKE_STDOUT_FILTERS=(
            "Filters:\n  T.. = Timeline support\n --\n"
            " T.. scale            V->V       Scale video.\n"
        )
    )
    res = cli.run("capabilities", "filters", "--dir", str(fake_trio), "--flags", bad_flags, "--output-format", "json", "--detail", "full", env=env)
    assert_error(res, "OMF-E7001", 2)


# --- v1.4 NDJSON streaming protocol contract tests ---


def _parse_and_validate_ndjson(raw: str) -> list[dict]:
    records: list[dict] = []
    seen_meta = False
    seen_end = False
    last_seq = 0
    for idx, line in enumerate(raw.splitlines(), start=1):
        stripped = line.strip()
        if not stripped:
            continue
        if seen_end:
            raise ValueError(f"line {idx}: unexpected record after end")
        rec = json.loads(stripped)
        rtype = rec.get("type")
        if rtype == "meta":
            schema = rec.get("schema") or ""
            valid_schema = schema == "onemoreffmpeg.stream/v1" or (
                isinstance(schema, str) and schema.startswith("omf.") and schema.endswith("/v2")
            )
            if idx != 1 or not valid_schema or not rec.get("command"):
                raise ValueError(f"line {idx}: invalid meta record")
            if isinstance(rec.get("seq"), int):
                last_seq = rec["seq"]
            seen_meta = True
        elif rtype == "item":
            if not seen_meta:
                raise ValueError(f"line {idx}: item before meta")
            seq = rec.get("seq", 0)
            if not isinstance(seq, int) or seq <= last_seq:
                raise ValueError(f"line {idx}: non-monotonic seq {seq}")
            last_seq = seq
        elif rtype in ("warning", "summary", "error"):
            if not seen_meta:
                raise ValueError(f"line {idx}: {rtype} before meta")
        elif rtype == "end":
            if not seen_meta or "exit_code" not in rec:
                raise ValueError(f"line {idx}: incomplete end record")
            seen_end = True
        else:
            raise ValueError(f"line {idx}: unknown record type {rtype!r}")
        records.append(rec)
    if not seen_meta:
        raise ValueError("missing meta record")
    if not seen_end:
        raise ValueError("incomplete stream: missing end record")
    return records


@pytest.mark.ndjson
@pytest.mark.regression
def test_ndjson_protocol_records_order_and_end_semantics():
    valid_stream = "\n".join(
        [
            json.dumps({"type": "meta", "schema": "onemoreffmpeg.stream/v1", "command": "preflight"}),
            json.dumps({"type": "item", "seq": 1, "data": {"name": "libx264", "status": "supported"}}),
            json.dumps({"type": "item", "seq": 2, "data": {"name": "av1_amf", "status": "declared_but_failed"}}),
            json.dumps({"type": "summary", "data": {"total": 2, "supported": 1, "failed": 1}}),
            json.dumps({"type": "end", "ok": True, "exit_code": 0}),
        ]
    )
    records = _parse_and_validate_ndjson(valid_stream)
    assert len(records) == 5
    assert records[-1]["type"] == "end"

    # Simulated broken pipe / process abort without terminal end record must be detected.
    truncated_stream = "\n".join(valid_stream.splitlines()[:2])
    with pytest.raises(ValueError, match="missing end record"):
        _parse_and_validate_ndjson(truncated_stream)


@pytest.mark.ndjson
@pytest.mark.e2e
def test_ndjson_cli_streaming_v2(cli, fake_trio: Path):
    env = cli.env(
        OMF_FAKE_STDOUT_FORMATS=(
            "File formats:\n D. = Demuxing supported\n .E = Muxing supported\n --\n"
            "  E matroska        Matroska\n"
            " DE mp4             MP4 (MPEG-4 Part 14)\n"
        )
    )
    res = cli.run("capabilities", "formats", "--dir", str(fake_trio), "--output-format", "ndjson", env=env)
    assert res.returncode == 0
    records = _parse_and_validate_ndjson(res.stdout)
    assert records[0]["schema"] == "omf.capabilities/v2"
    assert records[-1]["type"] == "end"
    assert records[-1]["exit_code"] == 0
    assert records[-1]["count"] == len(records) - 2
