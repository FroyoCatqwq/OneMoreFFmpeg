"""Real-binary Python 3.15 E2E tests for OneMoreFFmpeg v1.4.0-pre1 Data Contract v2."""

from __future__ import annotations

import io
import os
import subprocess
from pathlib import Path

import cbor2
import orjson
import polars as pl
import pytest

from contract_v2 import DetailLevel, WireFormat


def _resolve_binary() -> Path:
    env_bin = os.environ.get("OMF_BINARY")
    if env_bin:
        p = Path(env_bin)
        if p.is_file():
            return p
    repo_root = Path(__file__).resolve().parents[2]
    candidates = [
        repo_root / "one-more-ffmpeg.exe",
        repo_root / "one-more-ffmpeg",
        repo_root / "bin" / "one-more-ffmpeg.exe",
        repo_root / "bin" / "one-more-ffmpeg",
    ]
    for candidate in candidates:
        if candidate.is_file():
            return candidate
    pytest.skip("compiled one-more-ffmpeg binary not found; set OMF_BINARY to run E2E")


def _run_omf(binary: Path, *args: str) -> subprocess.CompletedProcess[bytes]:
    return subprocess.run(
        [str(binary), *args],
        capture_output=True,
        check=False,
        timeout=30,
    )


def _decode_cbor_seq(raw: bytes) -> list[dict]:
    buf = io.BytesIO(raw)
    frames: list[dict] = []
    while buf.tell() < len(raw):
        frames.append(cbor2.load(buf))
    return frames


@pytest.mark.parametrize("detail", [DetailLevel.COMPACT, DetailLevel.STANDARD, DetailLevel.FULL])
def test_version_v2_json_and_cbor_consistency(detail: DetailLevel) -> None:
    binary = _resolve_binary()
    res_json = _run_omf(binary, "version", "--output-format", "json", "--detail", detail.value)
    assert res_json.returncode == 0, res_json.stderr.decode("utf-8", errors="replace")
    assert res_json.stderr == b""

    res_cbor = _run_omf(binary, "version", "--output-format", "cbor", "--detail", detail.value)
    assert res_cbor.returncode == 0, res_cbor.stderr.decode("utf-8", errors="replace")

    json_obj = orjson.loads(res_json.stdout)
    cbor_obj = cbor2.loads(res_cbor.stdout)

    assert json_obj == cbor_obj
    assert json_obj["schema"] == "omf.version/v2"
    assert json_obj["ok"] is True
    assert json_obj["command"] == "version"
    assert json_obj["detail"] == detail.value
    assert "schema" not in json_obj["data"]


def test_version_v2_detail_monotonicity_and_atomic_file_output(tmp_path: Path) -> None:
    binary = _resolve_binary()
    sizes: dict[str, int] = {}
    for level in ("compact", "standard", "full"):
        out_file = tmp_path / f"version_{level}.cbor"
        res = _run_omf(
            binary,
            "version",
            "--output-format",
            "cbor",
            "--detail",
            level,
            "--output",
            str(out_file),
        )
        assert res.returncode == 0, res.stderr.decode("utf-8", errors="replace")
        assert res.stdout == b""
        raw = out_file.read_bytes()
        decoded = cbor2.loads(raw)
        assert decoded["schema"] == "omf.version/v2"
        sizes[level] = len(raw)

    assert sizes["compact"] < sizes["standard"] <= sizes["full"]


@pytest.mark.parametrize("fmt", [WireFormat.NDJSON, WireFormat.CBOR_SEQ])
def test_hardware_v2_streaming_and_polars_summary(fmt: WireFormat) -> None:
    binary = _resolve_binary()
    res = _run_omf(
        binary,
        "hardware",
        "--no-runtime-probe",
        "--output-format",
        fmt.value,
        "--detail",
        "compact",
    )
    assert res.returncode == 0, res.stderr.decode("utf-8", errors="replace")

    match fmt:
        case WireFormat.NDJSON:
            frames = [orjson.loads(line) for line in res.stdout.splitlines() if line.strip()]
        case WireFormat.CBOR_SEQ:
            frames = _decode_cbor_seq(res.stdout)
        case _:
            pytest.fail(f"unexpected format {fmt}")

    assert len(frames) >= 2
    assert frames[0]["type"] == "meta"
    assert frames[0]["schema"] == "omf.hardware/v2"
    assert frames[-1]["type"] == "end"
    assert frames[-1]["exit_code"] == 0

    seqs = [f["seq"] for f in frames]
    assert seqs == list(range(1, len(frames) + 1))

    item_frames = [f["item"] for f in frames if f["type"] == "item"]
    assert frames[-1].get("count", 0) == len(item_frames)
    if item_frames:
        df = pl.DataFrame(item_frames)
        assert {"name", "vendor", "kind"}.issubset(set(df.columns))


def test_v2_invalid_detail_emits_structured_error_envelope() -> None:
    binary = _resolve_binary()
    res = _run_omf(binary, "version", "--output-format", "json", "--detail", "bogus")
    assert res.returncode != 0
    err_obj = orjson.loads(res.stdout)
    assert err_obj["schema"] == "omf.error/v2"
    assert err_obj["ok"] is False
    assert err_obj["error"]["code"] == "OMF-E1001"
