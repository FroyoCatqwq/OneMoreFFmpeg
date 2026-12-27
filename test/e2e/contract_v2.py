"""Python 3.15 helpers for OneMoreFFmpeg v1.4 Data Contract v2 E2E testing.

Uses modern Python 3.15 idioms (PEP 695 type aliases & generic functions,
StrEnum, structural pattern matching, msgspec, cbor2, orjson, polars,
and OS-entropy CSPRNG via secrets + numpy).
"""

from __future__ import annotations

import io
import secrets
from enum import StrEnum
from typing import Any

import cbor2
import msgspec
import numpy as np
import orjson
import polars as pl
from polyfactory.factories.msgspec_factory import MsgspecFactory

type JSONDict = dict[str, Any]
type WireBytes = bytes


class DetailLevel(StrEnum):
    COMPACT = "compact"
    STANDARD = "standard"
    FULL = "full"


class WireFormat(StrEnum):
    JSON = "json"
    NDJSON = "ndjson"
    CBOR = "cbor"
    CBOR_SEQ = "cbor-seq"


class HardwareClass(StrEnum):
    HARDWARE = "hardware"
    SOFTWARE = "software"
    NONE = "none"


class ProbeState(StrEnum):
    SUPPORTED = "supported"
    UNSUPPORTED = "unsupported"
    UNKNOWN = "unknown"
    UNTESTED = "untested"


class FrameType(StrEnum):
    META = "meta"
    ITEM = "item"
    END = "end"
    ERROR = "error"


class ErrorPayload(msgspec.Struct, frozen=True, omit_defaults=True):
    code: str
    message: str
    details: dict[str, Any] | None = None
    cause: str | None = None


class CapabilityView(msgspec.Struct, frozen=True, omit_defaults=True):
    name: str
    kind: str
    hwaccel: bool | None = None
    media_type: str | None = None
    hardware: HardwareClass | None = None
    description: str | None = None
    explained: str | None = None
    attributes: dict[str, Any] | None = None
    flags: str | None = None
    raw_line: str | None = None


class Envelope[T](msgspec.Struct, frozen=True, omit_defaults=True):
    schema: str
    ok: bool
    command: str
    detail: DetailLevel | None = None
    data: T | None = None
    error: ErrorPayload | None = None
    cursor: str | None = None


class StreamFrame(msgspec.Struct, frozen=True, omit_defaults=True):
    type: FrameType
    seq: int
    schema: str | None = None
    command: str | None = None
    detail: DetailLevel | None = None
    item: Any = None
    count: int | None = None
    cursor: str | None = None
    exit_code: int | None = None
    error: ErrorPayload | None = None


class CapabilityViewFactory(MsgspecFactory[CapabilityView]):
    """Polyfactory generator for randomized CapabilityView contract fixtures."""


def true_random_rng() -> np.random.Generator:
    """Return a NumPy Generator seeded from 128 bits of OS CSPRNG entropy."""
    return np.random.default_rng(secrets.randbits(128))


def decode_envelope[T](raw: WireBytes, fmt: WireFormat, data_type: type[T]) -> Envelope[T]:
    """Decode a single JSON or CBOR v2 envelope into a typed Envelope[T]."""
    match fmt:
        case WireFormat.JSON:
            return msgspec.json.decode(raw, type=Envelope[data_type])
        case WireFormat.CBOR:
            obj = cbor2.loads(raw)
            return msgspec.convert(obj, type=Envelope[data_type])
        case _:
            raise ValueError(f"decode_envelope requires json or cbor, got {fmt}")


def decode_stream(raw: WireBytes, fmt: WireFormat) -> list[StreamFrame]:
    """Decode an NDJSON or RFC 8742 CBOR Sequence stream into StreamFrames."""
    frames: list[StreamFrame] = []
    match fmt:
        case WireFormat.NDJSON:
            for line in raw.splitlines():
                stripped = line.strip()
                if not stripped:
                    continue
                # Validate strict JSON with orjson, then type-validate via msgspec.
                _ = orjson.loads(stripped)
                frames.append(msgspec.json.decode(stripped, type=StreamFrame))
        case WireFormat.CBOR_SEQ:
            buf = io.BytesIO(raw)
            while buf.tell() < len(raw):
                obj = cbor2.load(buf)
                frames.append(msgspec.convert(obj, type=StreamFrame))
        case _:
            raise ValueError(f"decode_stream requires ndjson or cbor-seq, got {fmt}")
    return frames


def analyze_stream_frames(frames: list[StreamFrame]) -> pl.DataFrame:
    """Summarize decoded v2 stream frames into a Polars DataFrame for assertions."""
    rows = [
        {
            "seq": f.seq,
            "type": str(f.type),
            "has_item": f.item is not None,
            "exit_code": f.exit_code,
        }
        for f in frames
    ]
    return pl.DataFrame(
        rows,
        schema={
            "seq": pl.UInt64,
            "type": pl.String,
            "has_item": pl.Boolean,
            "exit_code": pl.Int64,
        },
    )
