"""Real-binary Python 3.15 E2E tests for core read-only commands under Contract v2."""

from __future__ import annotations

from pathlib import Path

import polars as pl
import pytest
from contract_v2 import DetailLevel, WireFormat
from v2_helpers import (
    assert_valid_v2_envelope,
    assert_valid_v2_stream,
    decode_single,
    decode_stream,
    new_rng,
    run_raw,
)


@pytest.mark.parametrize("detail", [DetailLevel.COMPACT, DetailLevel.STANDARD, DetailLevel.FULL])
def test_version_v2_json_and_cbor_consistency(binary: Path, cli, detail: DetailLevel) -> None:
    env = cli.env()
    res_json = run_raw(binary, ["version", "--output-format", "json", "--detail", detail.value], env=env)
    assert res_json.returncode == 0, res_json.stderr.decode("utf-8", errors="replace")
    assert res_json.stderr == b""

    res_cbor = run_raw(binary, ["version", "--output-format", "cbor", "--detail", detail.value], env=env)
    assert res_cbor.returncode == 0, res_cbor.stderr.decode("utf-8", errors="replace")

    json_obj = decode_single(WireFormat.JSON, res_json.stdout)
    cbor_obj = decode_single(WireFormat.CBOR, res_cbor.stdout)

    assert json_obj == cbor_obj
    assert_valid_v2_envelope(json_obj, expect_ok=True)
    assert json_obj["schema"] == "omf.version/v2"
    assert json_obj["detail"] == detail.value
    assert "schema" not in json_obj["data"]


def test_version_v2_detail_monotonicity_and_atomic_file_output(binary: Path, cli, tmp_path: Path) -> None:
    env = cli.env()
    sizes: dict[str, int] = {}
    for level in ("compact", "standard", "full"):
        out_file = tmp_path / f"version_{level}.cbor"
        res = run_raw(
            binary,
            ["version", "--output-format", "cbor", "--detail", level, "--output-file", str(out_file)],
            env=env,
        )
        assert res.returncode == 0, res.stderr.decode("utf-8", errors="replace")
        assert res.stdout == b""
        raw = out_file.read_bytes()
        decoded = decode_single(WireFormat.CBOR, raw)
        assert_valid_v2_envelope(decoded, expect_ok=True)
        sizes[level] = len(raw)
    assert sizes["compact"] < sizes["standard"] <= sizes["full"]


@pytest.mark.parametrize("fmt", [WireFormat.JSON, WireFormat.CBOR, WireFormat.NDJSON, WireFormat.CBOR_SEQ])
def test_detect_validate_doctor_hardware_preflight_v2(
    binary: Path, cli, fake_trio: Path, fmt: WireFormat
) -> None:
    seed, rng = new_rng()
    detail = str(rng.choice(["compact", "standard", "full"]))
    env = cli.env()

    cases: list[tuple[list[str], str]] = [
        (["detect", "--dir", str(fake_trio)], "omf.detect/v2"),
        (["validate", "--dir", str(fake_trio)], "omf.validate/v2"),
        (["doctor"], "omf.doctor/v2"),
        (["hardware", "--no-runtime-probe"], "omf.hardware/v2"),
        (["preflight", "--dir", str(fake_trio), "--codec", "libx264"], "omf.preflight/v2"),
    ]
    for base_args, expected_schema in cases:
        args = [*base_args, "--output-format", fmt.value, "--detail", detail]
        res = run_raw(binary, args, env=env)
        assert res.returncode == 0, f"seed={seed} args={args} stderr={res.stderr.decode('utf-8', 'replace')}"
        if fmt in (WireFormat.JSON, WireFormat.CBOR):
            obj = decode_single(fmt, res.stdout)
            assert_valid_v2_envelope(obj, expect_ok=True)
            assert obj["schema"] == expected_schema
        else:
            frames = decode_stream(fmt, res.stdout)
            items = assert_valid_v2_stream(frames, expect_schema=expected_schema)
            if expected_schema == "omf.hardware/v2" and items:
                df = pl.DataFrame(items)
                assert {"name", "vendor", "kind"}.issubset(set(df.columns))
