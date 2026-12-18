"""Shared helpers and dynamic OS-entropy generators for Contract v2 E2E suites."""

from __future__ import annotations

import io
import secrets
import subprocess
from pathlib import Path

import cbor2
import numpy as np
import orjson

from contract_v2 import WireFormat

type WirePayload = dict[str, object]

ALL_CAPABILITY_KINDS: tuple[str, ...] = (
    "encoders",
    "decoders",
    "codecs",
    "filters",
    "formats",
    "muxers",
    "demuxers",
    "devices",
    "hwaccels",
    "protocols",
    "bsfs",
    "pix-fmts",
    "layouts",
    "sample-fmts",
    "buildconf",
)

ALL_COMPLETION_SUBCOMMANDS: tuple[str, ...] = (
    "bash",
    "zsh",
    "fish",
    "pwsh",
    "powershell",
    "detect",
    "install",
    "update",
    "uninstall",
)


def new_rng() -> tuple[int, np.random.Generator]:
    seed = secrets.randbits(64)
    return seed, np.random.default_rng(seed)


def run_raw(
    binary: Path,
    args: list[str],
    *,
    env: dict[str, str],
    timeout: int = 30,
) -> subprocess.CompletedProcess[bytes]:
    return subprocess.run(
        [str(binary), *args],
        capture_output=True,
        check=False,
        env=env,
        timeout=timeout,
    )


def decode_single(fmt: WireFormat, raw: bytes) -> WirePayload:
    match fmt:
        case WireFormat.JSON:
            return orjson.loads(raw)
        case WireFormat.CBOR:
            return cbor2.loads(raw)
        case _:
            raise AssertionError(f"expected single format, got {fmt}")


def decode_stream(fmt: WireFormat, raw: bytes) -> list[WirePayload]:
    match fmt:
        case WireFormat.NDJSON:
            return [orjson.loads(line) for line in raw.splitlines() if line.strip()]
        case WireFormat.CBOR_SEQ:
            buf = io.BytesIO(raw)
            frames: list[WirePayload] = []
            while buf.tell() < len(raw):
                frames.append(cbor2.load(buf))
            return frames
        case _:
            raise AssertionError(f"expected stream format, got {fmt}")


def assert_valid_v2_envelope(obj: WirePayload, *, expect_ok: bool | None = None) -> None:
    assert isinstance(obj.get("schema"), str) and str(obj["schema"]).startswith("omf.")
    assert str(obj["schema"]).endswith("/v2")
    assert isinstance(obj.get("ok"), bool)
    assert isinstance(obj.get("command"), str) and obj["command"]
    if expect_ok is True:
        assert obj["ok"] is True
        assert "data" in obj
    elif expect_ok is False:
        assert obj["ok"] is False
        assert obj["schema"] == "omf.error/v2"
        err = obj.get("error")
        assert isinstance(err, dict)
        assert isinstance(err.get("code"), str) and err["code"].startswith("OMF-E")
        assert isinstance(err.get("message"), str) and err["message"]


def assert_valid_v2_stream(frames: list[WirePayload], *, expect_schema: str | None = None) -> list[WirePayload]:
    assert len(frames) >= 2
    assert frames[0]["type"] == "meta"
    if expect_schema:
        assert frames[0]["schema"] == expect_schema
    assert frames[-1]["type"] == "end"
    assert frames[-1]["exit_code"] == 0
    seqs = [f["seq"] for f in frames]
    assert seqs == list(range(1, len(frames) + 1))
    items = [f["item"] for f in frames if f["type"] == "item"]
    assert frames[-1].get("count", 0) == len(items)
    return items


def random_ffmpeg_command(rng: np.random.Generator, *, valid: bool) -> str:
    """Dynamically synthesize a randomized FFmpeg CLI expression for check-args."""
    video_codecs = ("libx264", "libx265", "h264_nvenc")
    audio_codecs = ("aac", "libopus")
    presets = ("ultrafast", "veryfast", "fast", "medium", "slow")
    pix_fmts = ("yuv420p", "yuv420p10le", "nv12")
    bitrates = ("96k", "128k", "192k", "256k", "320k")
    containers = ("mp4", "matroska", "mov")

    in_name = f"in_{secrets.token_hex(3)}.mp4"
    fmt = str(rng.choice(containers))
    out_ext = "mkv" if fmt == "matroska" else fmt
    out_name = f"out_{secrets.token_hex(3)}.{out_ext}"

    parts = [
        "ffmpeg",
        "-y",
        "-i",
        in_name,
        "-c:v",
        str(rng.choice(video_codecs)),
        "-crf",
        str(int(rng.integers(16, 30))),
        "-preset",
        str(rng.choice(presets)),
        "-pix_fmt",
        str(rng.choice(pix_fmts)),
        "-c:a",
        str(rng.choice(audio_codecs)),
        "-b:a",
        str(rng.choice(bitrates)),
        "-f",
        fmt,
    ]
    if not valid:
        parts.extend([f"-nonexistent_flag_{secrets.token_hex(3)}", str(rng.integers(1, 999))])
    parts.append(out_name)
    return " ".join(parts)
