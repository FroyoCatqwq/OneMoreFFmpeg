"""Unit & property tests for Python 3.15 v1.4 Data Contract v2 helpers."""

from __future__ import annotations

import cbor2
import msgspec
import orjson
import pytest
from contract_v2 import (
    CapabilityView,
    CapabilityViewFactory,
    DetailLevel,
    Envelope,
    FrameType,
    HardwareClass,
    WireFormat,
    analyze_stream_frames,
    decode_envelope,
    decode_stream,
    true_random_rng,
)


@pytest.mark.parametrize("fmt", [WireFormat.JSON, WireFormat.CBOR])
def test_envelope_roundtrip_preserves_hardware_class(fmt: WireFormat) -> None:
    items = [
        CapabilityView(name="h264_nvenc", kind="encoder", hwaccel=True, hardware=HardwareClass.HARDWARE),
        CapabilityView(name="libx265", kind="encoder", hwaccel=False, hardware=HardwareClass.SOFTWARE),
        CapabilityView(name="mp4", kind="formats", hwaccel=None, hardware=HardwareClass.NONE),
    ]
    env = Envelope[list[CapabilityView]](
        schema="omf.capabilities/v2",
        ok=True,
        command="capabilities",
        detail=DetailLevel.STANDARD,
        data=items,
    )
    raw = (
        msgspec.json.encode(env)
        if fmt is WireFormat.JSON
        else cbor2.dumps(msgspec.to_builtins(env), canonical=True)
    )
    decoded = decode_envelope(raw, fmt, list[CapabilityView])

    assert decoded.schema == "omf.capabilities/v2"
    assert decoded.ok is True
    assert decoded.data is not None
    assert decoded.data[0].hwaccel is True
    assert decoded.data[0].hardware is HardwareClass.HARDWARE
    assert decoded.data[1].hwaccel is False
    assert decoded.data[1].hardware is HardwareClass.SOFTWARE
    assert decoded.data[2].hwaccel is None
    assert decoded.data[2].hardware is HardwareClass.NONE


@pytest.mark.parametrize("fmt", [WireFormat.NDJSON, WireFormat.CBOR_SEQ])
def test_stream_decode_and_polars_analysis(fmt: WireFormat) -> None:
    rng = true_random_rng()
    batch_size = int(rng.integers(3, 12))
    generated = CapabilityViewFactory.batch(batch_size)

    raw_frames: list[dict[str, object]] = [
        {"type": FrameType.META, "seq": 1, "schema": "omf.capabilities/v2", "command": "capabilities"},
        *[
            {"type": FrameType.ITEM, "seq": idx + 2, "item": msgspec.to_builtins(item)}
            for idx, item in enumerate(generated)
        ],
        {"type": FrameType.END, "seq": batch_size + 2, "count": batch_size, "exit_code": 0},
    ]

    match fmt:
        case WireFormat.NDJSON:
            payload = b"\n".join(orjson.dumps(frame) for frame in raw_frames) + b"\n"
        case WireFormat.CBOR_SEQ:
            payload = b"".join(cbor2.dumps(frame, canonical=True) for frame in raw_frames)
        case _:
            raise AssertionError(f"unexpected format {fmt}")

    frames = decode_stream(payload, fmt)
    df = analyze_stream_frames(frames)

    assert df.height == batch_size + 2
    assert df["seq"].is_sorted()
    assert df.filter(df["type"] == "item").height == batch_size
    assert df.filter(df["type"] == "end")["exit_code"].item() == 0
