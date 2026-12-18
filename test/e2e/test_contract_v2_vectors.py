"""Cross-language v2 contract golden-vector & extended-projector E2E tests (Python 3.15+)."""

from __future__ import annotations

from pathlib import Path
from typing import Any

import cbor2
import msgspec
import orjson
import pytest

from contract_v2 import DetailLevel, WireFormat
from v2_helpers import decode_single, decode_stream, new_rng, run_raw

REPO_ROOT = Path(__file__).resolve().parents[2]
VECTORS_PATH = REPO_ROOT / "internal" / "core" / "contractv2" / "testdata" / "vectors_v2.json"
ENVELOPE_SCHEMA_PATH = REPO_ROOT / "internal" / "core" / "contractv2" / "schema" / "envelope_v2.schema.json"
STREAM_SCHEMA_PATH = REPO_ROOT / "internal" / "core" / "contractv2" / "schema" / "stream_frame_v2.schema.json"
CDDL_PATH = REPO_ROOT / "internal" / "core" / "contractv2" / "cddl" / "contract_v2.cddl"


class ErrorPayloadV2(msgspec.Struct, forbid_unknown_fields=False):
    code: str
    message: str
    cause: str | None = None


class EnvelopeV2(msgspec.Struct, forbid_unknown_fields=False):
    schema: str
    ok: bool
    command: str
    detail: str | None = None
    data: Any = None
    error: ErrorPayloadV2 | None = None
    cursor: str | None = None


class StreamFrameV2(msgspec.Struct, forbid_unknown_fields=False):
    type: str
    seq: int
    schema: str | None = None
    command: str | None = None
    detail: str | None = None
    item: Any = None
    count: int | None = None
    cursor: str | None = None
    exit_code: int | None = None
    error: ErrorPayloadV2 | None = None


def test_v2_schema_and_cddl_artifacts_exist_and_parse() -> None:
    env_schema = orjson.loads(ENVELOPE_SCHEMA_PATH.read_bytes())
    stream_schema = orjson.loads(STREAM_SCHEMA_PATH.read_bytes())
    cddl_text = CDDL_PATH.read_text(encoding="utf-8")

    assert env_schema["$schema"] == "https://json-schema.org/draft/2020-12/schema"
    assert stream_schema["$schema"] == "https://json-schema.org/draft/2020-12/schema"
    assert "envelope-v2" in cddl_text
    assert "stream-frame-v2" in cddl_text


def test_v2_golden_vectors_cross_language_cbor_and_msgspec() -> None:
    vectors = orjson.loads(VECTORS_PATH.read_bytes())

    for entry in vectors["envelopes"]:
        payload = entry["payload"]
        parsed = msgspec.convert(payload, EnvelopeV2)
        assert parsed.schema.startswith("omf.") and parsed.schema.endswith("/v2")
        if parsed.ok:
            assert parsed.data is not None
        else:
            assert parsed.error is not None and parsed.error.code.startswith("OMF-E")

        encoded = cbor2.dumps(payload, canonical=True)
        decoded = cbor2.loads(encoded)
        assert decoded == payload

    for entry in vectors["stream_frames"]:
        payload = entry["payload"]
        parsed = msgspec.convert(payload, StreamFrameV2)
        assert parsed.type in {"meta", "item", "end", "error"}
        assert parsed.seq >= 1

        encoded = cbor2.dumps(payload, canonical=True)
        decoded = cbor2.loads(encoded)
        assert decoded == payload


@pytest.mark.parametrize(
    ("cmd_args", "expected_schema"),
    [
        (["provider", "list"], "omf.provider/v2"),
        (["env", "status"], "omf.env/v2"),
        (["journal", "list"], "omf.journal/v2"),
    ],
)
def test_v2_extended_projectors_strip_inner_schema_and_support_detail_levels(
    binary: Path,
    cli,
    cmd_args: list[str],
    expected_schema: str,
) -> None:
    _, rng = new_rng()
    detail = DetailLevel(str(rng.choice([DetailLevel.COMPACT, DetailLevel.STANDARD, DetailLevel.FULL])))
    fmt = WireFormat(str(rng.choice([WireFormat.JSON, WireFormat.CBOR])))

    res = run_raw(binary, [*cmd_args, "--output-format", fmt, "--detail", detail], env=cli.env())
    assert res.returncode == 0, res.stderr.decode("utf-8", errors="replace")

    obj = decode_single(fmt, res.stdout)
    env = msgspec.convert(obj, EnvelopeV2)
    assert env.ok is True
    assert env.schema == expected_schema
    assert env.detail == detail
    assert isinstance(env.data, dict)
    assert "schema" not in env.data


def test_v2_provider_list_streaming_ndjson_and_cbor_seq(
    binary: Path,
    cli,
) -> None:
    for fmt in (WireFormat.NDJSON, WireFormat.CBOR_SEQ):
        res = run_raw(
            binary,
            ["provider", "list", "--output-format", fmt, "--detail", DetailLevel.STANDARD],
            env=cli.env(),
        )
        assert res.returncode == 0, res.stderr.decode("utf-8", errors="replace")
        frames = decode_stream(fmt, res.stdout)
        assert len(frames) >= 3
        meta = msgspec.convert(frames[0], StreamFrameV2)
        end = msgspec.convert(frames[-1], StreamFrameV2)
        assert meta.type == "meta" and meta.schema == "omf.provider/v2"
        assert end.type == "end" and end.exit_code == 0
        for item_raw in frames[1:-1]:
            item = msgspec.convert(item_raw, StreamFrameV2)
            assert item.type == "item"
            assert isinstance(item.item, dict) and "id" in item.item
